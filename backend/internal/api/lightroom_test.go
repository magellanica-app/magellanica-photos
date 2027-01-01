package api

import (
	"context"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const catalogPath = "/api/v1/lightroom/catalogs/7d444840-9dc0-11d1-b245-5ffdce74fad2"

func (e *env) lightroomToken(b *browser, name string) (phone, int64) {
	e.t.Helper()
	res := b.json(http.MethodPost, "/api/v1/me/lightroom-tokens", map[string]string{"name": name})
	wantStatus(e.t, res, http.StatusCreated)
	created := decode[struct {
		ID    int64  `json:"id"`
		Token string `json:"token"`
	}](e.t, res)
	return phone{e, created.Token}, created.ID
}

func (e *env) lightroomEdits(p phone, query string) lightroomEditsJSON {
	e.t.Helper()
	res := p.get("/api/v1/lightroom/edits?" + query)
	wantStatus(e.t, res, http.StatusOK)
	return decode[lightroomEditsJSON](e.t, res)
}

func TestLightroomEdits(t *testing.T) {
	e := setup(t)
	anna, ben := e.addUser("anna", "user").ID, e.addUser("ben", "user").ID
	a, b := e.loggedIn("anna"), e.loggedIn("ben")
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	first, second, bens := a.addPhoto("landscape.jpg"), a.addPhoto("rotated.jpg"), b.addPhoto("landscape.jpg")
	wantStatus(t, a.json(http.MethodPost, "/api/v1/me/lightroom-tokens", map[string]string{"name": "x"}), http.StatusConflict)
	e.inFolder(anna, first, second)
	exec(`INSERT INTO library_folders (path, owner_id) VALUES ('ben', $1)`, ben)
	exec(`INSERT INTO photo_files (folder_id, path, photo_id, size, mtime) SELECT f.id, 'b.jpg', $1, 1, now() FROM library_folders f WHERE f.path = 'ben'`, bens)
	plugin, _ := e.lightroomToken(a, "Mac")

	if got := e.lightroomEdits(plugin, "after=0"); got.Reset || got.More || got.Last != 0 || len(got.Photos) != 0 || len(got.Folders) != 1 || got.Folders[0].Path != "lightroom" {
		t.Errorf("before any edit: %+v", got)
	}
	sea, boat := newTag(t, a, "Sea"), newTag(t, a, "Boat")
	tagPhotos(t, a, sea, first, second)
	tagPhotos(t, b, newTag(t, b, "Mine"), bens)
	tagPhotos(t, a, boat, first)

	all := e.lightroomEdits(plugin, "after=0")
	if len(all.Photos) != 2 || !slices.Equal(all.Photos[0].Add, []string{"Boat", "Sea"}) || all.Photos[0].Path != itoa(first)+".jpg" ||
		all.Photos[0].Folder != all.Folders[0].ID || !slices.Equal(all.Photos[1].Add, []string{"Sea"}) {
		t.Errorf("all edits: %+v", all)
	}
	if got := e.lightroomEdits(plugin, fmt.Sprintf("after=%d", all.Last)); len(got.Photos) != 0 || got.Last != all.Last || got.Reset {
		t.Errorf("after the last edit: %+v", got)
	}

	// Page by page every edit comes once, and applied in order they end the same.
	var last int64
	added := map[int64][]string{}
	for pages := 0; ; pages++ {
		page := e.lightroomEdits(plugin, fmt.Sprintf("after=%d&limit=1", last))
		for _, p := range page.Photos {
			added[p.ID] = append(added[p.ID], p.Add...)
		}
		last = page.Last
		if !page.More {
			break
		}
		if pages > 10 {
			t.Fatal("the pages do not end")
		}
	}
	if last != all.Last || !slices.Equal(added[first], []string{"Sea", "Boat"}) || !slices.Equal(added[second], []string{"Sea"}) {
		t.Errorf("page by page: %v up to %d, want up to %d", added, last, all.Last)
	}

	// A photo that was not found is asked for again, by then with its new path.
	exec(`UPDATE photo_files SET path = 'moved/x.jpg' WHERE photo_id = $1`, second)
	if got := e.lightroomEdits(plugin, fmt.Sprintf("after=0&photos=%d,%d", second, bens)); len(got.Photos) != 1 || got.Photos[0].ID != second || got.Photos[0].Path != "moved/x.jpg" {
		t.Errorf("one photo again: %+v", got)
	}

	// Deletions, unless the file is away or changed since.
	wantStatus(t, a.json(http.MethodPost, "/api/v1/photos/trash", ids(first, second)), http.StatusNoContent)
	if got := e.lightroomEdits(plugin, fmt.Sprintf("after=%d", all.Last)); len(got.Photos) != 0 {
		t.Errorf("the trash is told: %+v", got)
	}
	wantStatus(t, a.json(http.MethodPost, "/api/v1/photos/trash/empty", nil), http.StatusNoContent)
	deleted := func(what string, want ...int64) {
		t.Helper()
		var got []int64
		for _, p := range e.lightroomEdits(plugin, "after=0").Photos {
			if !p.Deleted || len(p.Add) > 0 {
				t.Errorf("%s: %+v, want only deletions", what, p)
			}
			got = append(got, p.ID)
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: deleted %v, want %v", what, got, want)
		}
	}
	deleted("emptying the trash", first, second)
	exec(`UPDATE photo_files SET missing_since = now() WHERE photo_id = $1`, first)
	deleted("a file that is away", second)
	exec(`UPDATE photo_files SET missing_since = NULL, size = size + 1 WHERE photo_id = $1`, first)
	deleted("a file of another size", second)
	exec(`UPDATE photo_files SET size = size - 1, mtime = now() WHERE photo_id = $1`, first)
	deleted("a file changed since", second)

	// The account is the same in every answer, for every token, and differs between users and servers.
	otherToken, _ := e.lightroomToken(a, "PC")
	bensPlugin, _ := e.lightroomToken(b, "Mac")
	account := e.lightroomEdits(plugin, "after=0").Account
	if account == "" || e.lightroomEdits(otherToken, "after=0").Account != account || e.lightroomEdits(bensPlugin, "after=0").Account == account {
		t.Errorf("account = %q", account)
	}
	exec(`UPDATE server_identity SET id = gen_random_uuid()`)
	moved := e.lightroomEdits(plugin, "after=0").Account
	if moved == account {
		t.Error("another server names the same account")
	}

	// After a restore from a dump the numbers may be behind the catalog's.
	if got := e.lightroomEdits(plugin, "after=1000000"); got.Account != moved || !got.Reset || got.Last != 0 || len(got.Photos) != 0 {
		t.Errorf("a number from the future: %+v", got)
	}
	for _, query := range []string{"", "after=x", "after=-1", "after=0&limit=0", "after=0&limit=2001", "after=0&photos=1,x", "after=0&photos=1" + strings.Repeat(",1", 500)} {
		wantStatus(t, plugin.get("/api/v1/lightroom/edits?"+query), http.StatusBadRequest)
	}
}

func TestLightroomTokens(t *testing.T) {
	e := setup(t)
	anna, ben := e.addUser("anna", "admin").ID, e.addUser("ben", "user").ID
	a, b := e.loggedIn("anna"), e.loggedIn("ben")
	photo := a.addPhoto("landscape.jpg")
	e.inFolder(anna, photo)
	if _, err := e.pool.Exec(context.Background(), `INSERT INTO library_folders (path, owner_id) VALUES ('ben', $1)`, ben); err != nil {
		t.Fatal(err)
	}
	if me := decode[userJSON](t, a.get("/api/v1/me")); !me.Lightroom {
		t.Error("the owner of a library folder is not told so")
	}
	plugin, id := e.lightroomToken(a, "Mac")
	other, _ := e.lightroomToken(b, "PC")

	// The token opens no other route, even an administrator's, and others do not open these.
	source, err := os.ReadFile("api.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := regexp.MustCompile(`mux\.HandleFunc\("([A-Z]+) ([^"]+)", s\.(authenticated|admin|deviceOrSession)\(`).FindAllStringSubmatch(string(source), -1)
	if len(routes) < 100 {
		t.Fatalf("found only %d routes", len(routes))
	}
	parameter := regexp.MustCompile(`\{[^}]+\}`)
	for _, route := range routes {
		if res := plugin.do(route[1], parameter.ReplaceAllString(route[2], "1"), nil, ""); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s with a Lightroom token = %d, want 401", route[1], route[2], res.StatusCode)
		}
	}
	for name, client := range map[string]phone{"no token": {e, ""}, "a wrong token": {e, "x"}, "a phone": pairPhone(t, e, a, "Pixel")} {
		if res := client.get("/api/v1/lightroom/edits?after=0"); res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s = %d, want 401", name, res.StatusCode)
		}
	}
	wantStatus(t, a.get("/api/v1/lightroom/edits?after=0"), http.StatusUnauthorized)

	// What a catalog reports is shown to its user, and may go down.
	tagPhotos(t, a, newTag(t, a, "Sea"), photo)
	last := e.lightroomEdits(plugin, "after=0").Last
	report := func(p phone, body map[string]any, want int) {
		t.Helper()
		wantStatus(t, p.json(http.MethodPut, catalogPath, body), want)
	}
	list := func(b *browser) []lightroomTokenJSON {
		t.Helper()
		return decode[[]lightroomTokenJSON](t, b.get("/api/v1/me/lightroom-tokens"))
	}
	for _, step := range []struct{ last, waiting int64 }{{last, 0}, {0, 1}} {
		report(plugin, map[string]any{"name": "Main", "last": step.last}, http.StatusNoContent)
		got := list(a)
		if len(got) != 1 || got[0].Name != "Mac" || got[0].LastUsedAt == nil || len(got[0].Catalogs) != 1 ||
			got[0].Catalogs[0].Name != "Main" || got[0].Catalogs[0].Waiting != step.waiting {
			t.Errorf("tokens after reporting %d: %+v", step.last, got)
		}
	}
	report(plugin, map[string]any{"name": " ", "last": 0}, http.StatusBadRequest)
	report(plugin, map[string]any{"name": "Main", "last": -1}, http.StatusBadRequest)
	wantStatus(t, plugin.json(http.MethodPut, "/api/v1/lightroom/catalogs/x", map[string]any{"name": "Main", "last": 0}), http.StatusBadRequest)
	if got := list(b); len(got) != 1 || got[0].Name != "PC" || len(got[0].Catalogs) != 0 {
		t.Errorf("ben sees %+v", got)
	}

	// Without a library folder the settings stay while there is a token to revoke.
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM library_folders WHERE owner_id = $1`, anna); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/me/lightroom-tokens/" + itoa(id)
	if me := decode[userJSON](t, a.get("/api/v1/me")); !me.Lightroom {
		t.Error("the settings are hidden with a token left")
	}
	wantStatus(t, b.json(http.MethodDelete, path, nil), http.StatusNotFound)
	wantStatus(t, a.json(http.MethodDelete, path, nil), http.StatusNoContent)
	if me := decode[userJSON](t, a.get("/api/v1/me")); me.Lightroom {
		t.Error("the settings are shown with neither a folder nor a token")
	}
	wantStatus(t, plugin.get("/api/v1/lightroom/edits?after=0"), http.StatusUnauthorized)
	if n := count(t, e, `SELECT count(*) FROM activity.events WHERE action IN ('lightroom_connect', 'lightroom_disconnect')`); n != 3 {
		t.Errorf("%d events in the journal, want 3", n)
	}

	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET disabled = true WHERE id = $1`, ben); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, other.get("/api/v1/lightroom/edits?after=0"), http.StatusUnauthorized)
}

// The server's key comes with a new token only over the application's own HTTPS: behind a proxy the
// plugin sees another certificate.
func TestLightroomServerKey(t *testing.T) {
	e := setupWith(t, func(d *Deps) {
		d.KeyPin = func() string { return "sha256//ab12=" }
	})
	id := e.addUser("anna", "user").ID
	anna := e.loggedIn("anna")
	e.inFolder(id, anna.addPhoto("landscape.jpg"))
	base, err := url.Parse(e.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		tls  *tls.ConnectionState
		want string
	}{{nil, ""}, {&tls.ConnectionState{}, "sha256//ab12="}} {
		req := httptest.NewRequest(http.MethodPost, e.server.URL+"/api/v1/me/lightroom-tokens", strings.NewReader(`{"name":"Mac"}`))
		req.Header.Set("Content-Type", "application/json")
		req.TLS = c.tls
		for _, cookie := range anna.client.Jar.Cookies(base) {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		e.server.Config.Handler.ServeHTTP(rec, req)
		res := rec.Result()
		wantStatus(t, res, http.StatusCreated)
		got := decode[struct {
			ServerKey string `json:"serverKey"`
		}](t, res).ServerKey
		if got != c.want {
			t.Errorf("TLS %v: serverKey = %q, want %q", c.tls != nil, got, c.want)
		}
	}
}

// A catalog that starts from zero does not get back what was changed in Lightroom after another
// catalog took the edits, also once that one's token is revoked. What no catalog took is told as
// it was recorded.
func TestLightroomSupersededEdits(t *testing.T) {
	e := setup(t)
	anna := e.addUser("anna", "user").ID
	a := e.loggedIn("anna")
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(context.Background(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	photo, raw := a.addPhoto("landscape.jpg"), a.addPhoto("landscape.webp")
	e.inFolder(anna, photo, raw)
	exec(`INSERT INTO photo_links (hidden_id, shown_id, kind) VALUES ($1, $2, 'raw')`, raw, photo)
	plugin, token := e.lightroomToken(a, "Old")
	sea, boat, sun := newTag(t, a, "Sea"), newTag(t, a, "Boat"), newTag(t, a, "Sun")
	tagPhotos(t, a, sea, photo)
	tagPhotos(t, a, boat, photo)
	tagPhotos(t, a, sun, photo)
	wantStatus(t, a.json(http.MethodPost, "/api/v1/photos/tags", map[string]any{"ids": []int64{photo}, "remove": []int64{sun}}), http.StatusNoContent)
	wantStatus(t, a.json(http.MethodPatch, "/api/v1/photos/"+itoa(photo), map[string]string{"description": "Mine"}), http.StatusOK)

	// What a scan does, without the journal.
	scan := func(tag int64, on bool) {
		t.Helper()
		if on {
			exec(`INSERT INTO photo_tags (tag_id, photo_id) VALUES ($1, $2)`, tag, photo)
		} else {
			exec(`DELETE FROM photo_tags WHERE tag_id = $1 AND photo_id = $2`, tag, photo)
		}
	}
	// want checks the edits of both files, which are the same.
	want := func(what string, p phone, after int64, add, remove []string, description string) int64 {
		t.Helper()
		got := e.lightroomEdits(p, fmt.Sprintf("after=%d", after))
		if len(got.Photos) != 2 {
			t.Errorf("%s: %+v, want both files", what, got.Photos)
		}
		for _, p := range got.Photos {
			text := ""
			if p.Description != nil {
				text = p.Description.After
			}
			if !slices.Equal(p.Add, add) || !slices.Equal(p.Remove, remove) || text != description {
				t.Errorf("%s: %+v (%q), want %v, %v, %q", what, p, text, add, remove, description)
			}
		}
		return got.Last
	}

	// No catalog took them yet: a file that came late changes nothing in what is told.
	scan(sea, false)
	last := want("not taken", plugin, 0, []string{"Boat", "Sea"}, []string{}, "Mine")
	scan(sea, true)

	// A number that no edit has yet counts only as far as there are edits.
	report := func(last int64) {
		t.Helper()
		wantStatus(t, plugin.json(http.MethodPut, catalogPath, map[string]any{"name": "Main", "last": last}), http.StatusNoContent)
	}
	report(1 << 40)
	report(0)
	scan(sea, false)
	exec(`UPDATE photos SET description = 'From Lightroom' WHERE id = $1`, photo)
	wantStatus(t, a.json(http.MethodDelete, "/api/v1/me/lightroom-tokens/"+itoa(token), nil), http.StatusNoContent)
	plugin, _ = e.lightroomToken(a, "New")
	want("from zero after another catalog", plugin, 0, []string{"Boat"}, []string{}, "")

	// Taken off here after that, and back for a while from a file that came late: still told.
	wantStatus(t, a.json(http.MethodPost, "/api/v1/photos/tags", map[string]any{"ids": []int64{photo}, "remove": []int64{boat}}), http.StatusNoContent)
	scan(boat, true)
	last = want("taken off since", plugin, last, []string{}, []string{"Boat"}, "")
	// Once that is taken and Lightroom has the tag again, it is not taken off in another catalog.
	report(last)
	if got := e.lightroomEdits(plugin, "after=0"); len(got.Photos) != 0 || got.Last != last {
		t.Errorf("everything superseded: %+v", got)
	}
}
