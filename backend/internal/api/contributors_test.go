package api

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type albumPhotos struct {
	s     sharingEnv
	album int64
	own   int64 // anna's photo, the album's first.
	added int64 // boris's photo, once he adds it.
}

// setupContributors shares anna's album with boris, who may add, and vera, who
// may only look.
func setupContributors(t *testing.T) albumPhotos {
	t.Helper()
	s := setupSharing(t)
	own := s.anna.addPhoto("landscape.jpg")
	added := s.boris.addPhoto("rotated.jpg")
	markReady(t, s.e, own)
	markReady(t, s.e, added)
	album := s.anna.newAlbum(t, "Trip", own)
	shareAlbum(t, s.anna, album, map[string]any{"add": []int64{s.borisID, s.veraID}, "allowAdding": []int64{s.borisID}})
	return albumPhotos{s, album, own, added}
}

func (a albumPhotos) path(rest string) string { return "/api/v1/albums/" + itoa(a.album) + rest }

func (a albumPhotos) info(t *testing.T, b *browser) albumJSON {
	t.Helper()
	res := b.get(a.path(""))
	wantStatus(t, res, http.StatusOK)
	return decode[albumJSON](t, res)
}

// wantAlbum checks the photos b finds in the album, in any order, and the count.
func (a albumPhotos) wantAlbum(t *testing.T, b *browser, want ...int64) {
	t.Helper()
	got := b.photoIDs("/api/v1/photos?album=" + itoa(a.album))
	slices.Sort(got)
	slices.Sort(want)
	wantIDs(t, got, want...)
	if count := a.info(t, b).PhotoCount; count != int64(len(want)) {
		t.Errorf("photoCount = %d, want %d", count, len(want))
	}
}

func TestAlbumContributors(t *testing.T) {
	a := setupContributors(t)
	s := a.s

	// Only a user with the right adds, and only their own photos.
	wantStatus(t, s.vera.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNotFound)
	wantStatus(t, s.root.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNotFound)
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos"), ids(a.own)), http.StatusNoContent)
	wantStatus(t, s.anna.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNoContent)
	a.wantAlbum(t, s.anna, a.own)
	s.vera.shareFiles(t, a.added, http.StatusNotFound)
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNoContent)

	// Everyone who sees the album sees the added photo and its files.
	for _, b := range []*browser{s.anna, s.boris, s.vera, s.root} {
		a.wantAlbum(t, b, a.own, a.added)
		b.shareFiles(t, a.added, http.StatusOK)
	}

	for name, want := range map[string]struct {
		b      *browser
		canAdd bool
	}{"owner": {s.anna, true}, "contributor": {s.boris, true}, "viewer": {s.vera, false}, "administrator": {s.root, false}} {
		got := a.info(t, want.b)
		if got.CanAdd != want.canAdd || !got.Collaborative || got.PublicLink {
			t.Errorf("%s: album = %+v", name, got)
		}
	}

	// Only the owner of the album takes out another user's photo, which stays in
	// its owner's library.
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos/remove"), ids(a.own)), http.StatusNoContent)
	wantStatus(t, s.vera.json(http.MethodPost, a.path("/photos/remove"), ids(a.added)), http.StatusNotFound)
	wantStatus(t, s.root.json(http.MethodPost, a.path("/photos/remove"), ids(a.added)), http.StatusNotFound)
	a.wantAlbum(t, s.anna, a.own, a.added)
	wantStatus(t, s.anna.json(http.MethodPost, a.path("/photos/remove"), ids(a.added)), http.StatusNoContent)
	a.wantAlbum(t, s.anna, a.own)
	wantStatus(t, s.boris.get("/api/v1/photos/"+itoa(a.added)), http.StatusOK)
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNoContent)

	// The owner chooses it as the cover; the contributor chooses none.
	wantStatus(t, s.boris.json(http.MethodPut, a.path("/cover"), map[string]any{"photoId": a.added}), http.StatusNotFound)
	res := s.anna.json(http.MethodPut, a.path("/cover"), map[string]any{"photoId": a.added})
	wantStatus(t, res, http.StatusOK)
	if got := decode[albumJSON](t, res); !got.CoverChosen || *got.CoverPhotoID != a.added {
		t.Errorf("album = %+v", got)
	}

	// Losing the right keeps the photos, and their owner can still remove them.
	shareAlbum(t, s.anna, a.album, map[string]any{"forbidAdding": []int64{s.borisID}})
	a.wantAlbum(t, s.vera, a.own, a.added)
	if a.info(t, s.boris).CanAdd {
		t.Error("boris can still add")
	}
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNotFound)
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos/remove"), ids(a.added)), http.StatusNoContent)
	a.wantAlbum(t, s.anna, a.own)
	if got := a.info(t, s.anna); got.Collaborative {
		t.Errorf("album = %+v, want it no longer collaborative", got)
	}
}

func TestContributorLosesAccess(t *testing.T) {
	a := setupContributors(t)
	s := a.s
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNoContent)
	wantStatus(t, s.anna.json(http.MethodPut, a.path("/cover"), map[string]any{"photoId": a.added}), http.StatusOK)
	link := newLink(t, s.anna, a.album, map[string]any{})
	visitor := s.e.browser()
	public := func(want int, status int) {
		t.Helper()
		if got := decode[[]publicPhotoJSON](t, visitor.get(publicURL(link, "/photos"))); len(got) != want {
			t.Errorf("the link shows %d photos, want %d", len(got), want)
		}
		wantStatus(t, visitor.get(publicURL(link, "/photos/"+itoa(a.added)+"/previews/grid")), status)
	}
	public(2, http.StatusOK)
	for name, want := range map[string]struct {
		b    *browser
		link bool
	}{"owner": {s.anna, true}, "contributor": {s.boris, true}, "viewer": {s.vera, false}} {
		if got := a.info(t, want.b).PublicLink; got != want.link {
			t.Errorf("%s: publicLink = %v", name, got)
		}
	}

	// Without access the photos leave the album for everyone.
	shareAlbum(t, s.anna, a.album, map[string]any{"remove": []int64{s.borisID}})
	a.wantAlbum(t, s.anna, a.own)
	a.wantAlbum(t, s.vera, a.own)
	s.anna.shareFiles(t, a.added, http.StatusNotFound)
	s.vera.shareFiles(t, a.added, http.StatusNotFound)
	public(1, http.StatusNotFound)
	if got := a.info(t, s.anna); got.CoverChosen || *got.CoverPhotoID != a.own || got.Collaborative {
		t.Errorf("album = %+v", got)
	}
	wantStatus(t, s.anna.json(http.MethodPut, a.path("/cover"), map[string]any{"photoId": a.added}), http.StatusNotFound)

	// They return with the access, without the right.
	shareAlbum(t, s.anna, a.album, map[string]any{"add": []int64{s.borisID}})
	a.wantAlbum(t, s.vera, a.own, a.added)
	public(2, http.StatusOK)
	if a.info(t, s.boris).CanAdd {
		t.Error("sharing again gave the right back")
	}

	// An album visible to all is access too.
	shareAlbum(t, s.anna, a.album, map[string]any{"visibility": "all", "remove": []int64{s.borisID}})
	a.wantAlbum(t, s.vera, a.own, a.added)
}

func TestDisabledContributor(t *testing.T) {
	a := setupContributors(t)
	s := a.s
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNoContent)
	wantStatus(t, s.root.json(http.MethodPatch, "/api/v1/users/"+itoa(s.borisID), map[string]bool{"disabled": true}), http.StatusOK)
	a.wantAlbum(t, s.vera, a.own, a.added)
	s.vera.shareFiles(t, a.added, http.StatusOK)
}

// The right to add belongs to a share by login of an album.
func TestRightToAdd(t *testing.T) {
	a := setupContributors(t)
	s := a.s
	res := s.anna.get(a.path("/sharing"))
	wantStatus(t, res, http.StatusOK)
	for _, u := range decode[sharingJSON](t, res).Users {
		if u.CanAdd != (u.ID == s.borisID) {
			t.Errorf("%s: canAdd = %v", u.Login, u.CanAdd)
		}
	}
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/sharing"), map[string]any{"allowAdding": []int64{s.veraID}}), http.StatusNotFound)
	wantStatus(t, s.anna.json(http.MethodPost, "/api/v1/photos/sharing", map[string]any{"ids": []int64{a.own}, "allowAdding": []int64{s.veraID}}), http.StatusBadRequest)

	// Visible to all gives no right, and neither does allowing a user without a share.
	shareAlbum(t, s.anna, a.album, map[string]any{"visibility": "all", "remove": []int64{s.veraID}, "allowAdding": []int64{s.veraID}})
	if a.info(t, s.vera).CanAdd {
		t.Error("vera can add without a share")
	}
}

func TestMembersCanAdd(t *testing.T) {
	a := setupContributors(t)
	s := a.s
	canAdd := func(b *browser) bool { t.Helper(); return a.info(t, b).CanAdd }

	// Vera only looks until everyone who sees the album may add to it.
	if canAdd(s.vera) {
		t.Fatal("vera can add before the setting")
	}
	shareAlbum(t, s.anna, a.album, map[string]any{"membersCanAdd": true})
	hers := s.vera.addPhoto("landscape.png")
	markReady(t, s.e, hers)
	wantStatus(t, s.vera.json(http.MethodPost, a.path("/photos"), ids(hers)), http.StatusNoContent)
	a.wantAlbum(t, s.anna, a.own, hers)
	wantStatus(t, s.vera.json(http.MethodPost, "/api/v1/me/webdav-albums", map[string]any{"path": "Camera", "albumId": a.album}), http.StatusCreated)
	shareAlbum(t, s.anna, a.album, map[string]any{"membersCanAdd": false})
	if canAdd(s.vera) || !canAdd(s.boris) {
		t.Error("with the setting off the list does not decide again")
	}

	// The setting gives nothing to someone who does not see the album.
	shareAlbum(t, s.anna, a.album, map[string]any{"membersCanAdd": true, "remove": []int64{s.veraID}})
	wantStatus(t, s.vera.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNotFound)
	shareAlbum(t, s.anna, a.album, map[string]any{"visibility": "all"})
	if !canAdd(s.vera) {
		t.Error("vera cannot add to an album visible to all with the setting on")
	}

	wantStatus(t, s.boris.json(http.MethodPost, a.path("/sharing"), map[string]any{"membersCanAdd": false}), http.StatusNotFound)
	wantStatus(t, s.anna.json(http.MethodPost, "/api/v1/photos/sharing", map[string]any{"ids": []int64{a.own}, "membersCanAdd": true}), http.StatusBadRequest)
}

func TestPhotoAlbums(t *testing.T) {
	a := setupContributors(t)
	s := a.s
	second := s.anna.newAlbum(t, "Best", a.own)
	s.anna.newAlbum(t, "Empty")
	albumsOf := func(b *browser, photo int64) []int64 {
		t.Helper()
		res := b.get("/api/v1/photos/" + itoa(photo) + "/albums")
		wantStatus(t, res, http.StatusOK)
		var found []int64
		for _, album := range decode[[]albumRefJSON](t, res) {
			found = append(found, album.ID)
		}
		return found
	}

	wantIDs(t, albumsOf(s.anna, a.own), second, a.album) // By name.
	wantIDs(t, albumsOf(s.boris, a.added))
	wantStatus(t, s.boris.json(http.MethodPost, a.path("/photos"), ids(a.added)), http.StatusNoContent)
	wantIDs(t, albumsOf(s.boris, a.added), a.album)

	// Boris sees anna's photo but not which albums hold it, and vera cannot see a photo outside albums.
	wantIDs(t, albumsOf(s.boris, a.own))
	hidden := s.anna.addPhoto("landscape.png")
	markReady(t, s.e, hidden)
	wantStatus(t, s.vera.get("/api/v1/photos/"+itoa(hidden)+"/albums"), http.StatusNotFound)

	// An album no longer shared with boris is not told to him.
	shareAlbum(t, s.anna, a.album, map[string]any{"remove": []int64{s.borisID}})
	wantIDs(t, albumsOf(s.boris, a.added))
}

func TestUploadIntoAnothersAlbum(t *testing.T) {
	a := setupContributors(t)
	s := a.s
	wantStatus(t, s.vera.uploadTo("/api/v1/photos?album="+itoa(a.album), "landscape.png", fixture(t, "landscape.png")), http.StatusNotFound)
	res := s.boris.uploadTo("/api/v1/photos?album="+itoa(a.album), "landscape.png", fixture(t, "landscape.png"))
	wantStatus(t, res, http.StatusCreated)
	id := decode[uploadResult](t, res).Photo.ID
	markReady(t, s.e, id)
	a.wantAlbum(t, s.anna, a.own, id)
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "media", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
