package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/qr"
	"github.com/jackc/pgx/v5"

	"github.com/magellanica-app/magellanica-photos/backend/internal/auth"
	"github.com/magellanica-app/magellanica-photos/backend/internal/ingest"
	"github.com/magellanica-app/magellanica-photos/backend/internal/storage"
	"github.com/magellanica-app/magellanica-photos/backend/internal/store"
)

const (
	maxDevices        = 20
	maxDeviceNameLen  = 64
	maxPlatformLen    = 32
	pairingLifetime   = 5 * time.Minute
	pairingKey        = "pairing"
	deviceTouchPeriod = time.Minute
	maxCheckHashes    = 500
	// deviceIdleLimit is how long a phone may go without calling the server before its token stops
	// working. Every call starts the time again, so a phone that backs up never meets it.
	deviceIdleDays  = 90
	deviceIdleLimit = deviceIdleDays * 24 * time.Hour
	maxFileNameLen  = 255
)

type deviceKey struct{}

// fromDevice tells whether a paired phone sent the request. A phone reads only what its
// owner added: other users' photos and albums are for the browser, where the request comes
// with a session.
func fromDevice(r *http.Request) bool {
	paired, _ := r.Context().Value(deviceKey{}).(bool)
	return paired
}

// deviceOrSession serves a route that a paired phone may call as well as a signed-in browser. A
// request that carries a Bearer token is judged by it alone, so a wrong token is never saved by
// a cookie. Every other route stays cookie-only through authenticated: a stolen phone can add
// photos, arrange its owner's ones and move them to the trash, which keeps them, but cannot
// change the account, share anything or delete for good.
func (s *server) deviceOrSession(next http.HandlerFunc) http.HandlerFunc {
	session := s.authenticated(next)
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if header == "" {
			session(w, r)
			return
		}
		token, ok := strings.CutPrefix(header, "Bearer ")
		if !ok || token == "" {
			writeError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		row, err := s.Queries.GetDeviceUser(r.Context(), auth.HashSessionToken(token))
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "not logged in")
			return
		}
		if err != nil {
			internalError(w, r, err)
			return
		}
		if deviceExpired(row.LastUsedAt, row.DeviceCreatedAt) {
			// Not touched: a call that is refused does not keep the token alive.
			writeError(w, http.StatusUnauthorized, fmt.Sprintf("this phone has not connected for %d days: connect it again", deviceIdleDays))
			return
		}
		if row.LastUsedAt == nil || time.Since(*row.LastUsedAt) > deviceTouchPeriod {
			if err := s.Queries.TouchAppPassword(r.Context(), row.DeviceID); err != nil {
				slog.Warn("record device use", "error", err)
			}
		}
		ctx := context.WithValue(r.Context(), userKey{}, row.User)
		next(w, r.WithContext(context.WithValue(ctx, deviceKey{}, true)))
	}
}

type deviceJSON struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Platform   string     `json:"platform"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	// ExpiresAt is when the token stops working if the phone stays idle; Expired says it has.
	ExpiresAt time.Time `json:"expiresAt"`
	Expired   bool      `json:"expired"`
}

func toDeviceJSON(p store.AppPassword, now time.Time) deviceJSON {
	expires := deviceExpiry(p.LastUsedAt, p.CreatedAt)
	return deviceJSON{ID: p.ID, Name: p.Name, Platform: p.Platform, CreatedAt: p.CreatedAt, LastUsedAt: p.LastUsedAt,
		ExpiresAt: expires, Expired: !now.Before(expires)}
}

// deviceExpiry is when a phone's token stops working if the phone does not call the server before.
func deviceExpiry(lastUsed *time.Time, created time.Time) time.Time {
	since := created
	if lastUsed != nil {
		since = *lastUsed
	}
	return since.Add(deviceIdleLimit)
}

func deviceExpired(lastUsed *time.Time, created time.Time) bool {
	return !time.Now().Before(deviceExpiry(lastUsed, created))
}

func (s *server) listDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.Queries.ListDevices(r.Context(), currentUser(r).ID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	out := make([]deviceJSON, len(devices))
	now := time.Now()
	for i, d := range devices {
		out[i] = toDeviceJSON(d, now)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	deleted, err := s.Queries.DeleteDevice(r.Context(), store.DeleteDeviceParams{ID: id, UserID: currentUser(r).ID})
	if err != nil {
		internalError(w, r, err)
		return
	}
	if deleted == 0 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// origin returns https://host of an address a page was opened at, or false for anything else:
// phones send photos over HTTPS alone.
func origin(address string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || u.User != nil || u.Scheme != "https" {
		return "", false
	}
	return u.Scheme + "://" + u.Host, true
}

// startPairing makes the code a phone scans. When the pairing was started over the application's
// own HTTPS, the QR also holds the certificate's fingerprint, so that the phone trusts a
// self-signed one without asking. Behind a proxy the application cannot know which certificate the
// phone will see. The address the page was opened at goes into the
// QR first, as it is the one the user reached the server by, and PUBLIC_URL after it when it
// differs, so a phone paired at home still has an address away from home.
func (s *server) startPairing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Address string `json:"address"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	var addresses []string
	if a, ok := origin(req.Address); ok {
		addresses = append(addresses, a)
	}
	if a, ok := origin(s.PublicURL); ok && !containsString(addresses, a) {
		addresses = append(addresses, a)
	}
	if len(addresses) == 0 {
		writeError(w, http.StatusBadRequest, "open this page over https, or set PUBLIC_URL to an https address")
		return
	}
	code, hash, err := auth.NewPairingCode()
	if err != nil {
		internalError(w, r, err)
		return
	}
	expires := time.Now().Add(pairingLifetime)
	if err := s.Queries.SavePairingCode(r.Context(), store.SavePairingCodeParams{UserID: currentUser(r).ID, CodeHash: hash, ExpiresAt: expires}); err != nil {
		internalError(w, r, err)
		return
	}
	query := url.Values{"c": {code}, "u": addresses}
	if r.TLS != nil && s.Fingerprint != nil {
		query.Set("f", s.Fingerprint())
	}
	uri := "magellanica://pair?" + query.Encode()
	image, err := qrDataURIOf(uri)
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Code      string    `json:"code"`
		ExpiresAt time.Time `json:"expiresAt"`
		Addresses []string  `json:"addresses"`
		URI       string    `json:"uri"`
		QR        string    `json:"qr"`
	}{code, expires, addresses, uri, image})
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func qrDataURIOf(text string) (string, error) {
	code, err := qr.Encode(text, qr.M, qr.Auto)
	if err != nil {
		return "", err
	}
	// Four pixels a module with a quiet zone, whatever the length of the text.
	size := code.Bounds().Dx() * 4
	scaled, err := barcode.Scale(code, size, size)
	if err != nil {
		return "", err
	}
	return pngDataURI(scaled)
}

// pairDevice trades a code for a token. It has no session: the phone has none yet. Wrong codes
// are counted under one key for the whole server, as the address of a client is not reliable
// behind a proxy, so guessing is slowed down however many addresses guess.
func (s *server) pairDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		Platform string `json:"platform"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	platform := strings.TrimSpace(req.Platform)
	if name == "" || utf8.RuneCountInString(name) > maxDeviceNameLen || strings.ContainsFunc(name, unicode.IsControl) ||
		utf8.RuneCountInString(platform) > maxPlatformLen || strings.ContainsFunc(platform, unicode.IsControl) {
		writeError(w, http.StatusBadRequest, "a device name is 1 to 64 characters, without control characters")
		return
	}
	if ok, wait := s.pairTries.Allow(pairingKey); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeError(w, http.StatusTooManyRequests, "too many attempts, try again later")
		return
	}
	hash, valid := auth.HashPairingCode(req.Code)
	var taken store.TakePairingCodeRow
	var err error
	if valid {
		taken, err = s.Queries.TakePairingCode(r.Context(), hash)
	}
	if !valid || errors.Is(err, pgx.ErrNoRows) || err == nil && time.Now().After(taken.ExpiresAt) {
		s.pairTries.Fail(pairingKey)
		writeError(w, http.StatusUnauthorized, "the code is wrong or has expired")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	user, err := s.Queries.GetUser(r.Context(), taken.UserID)
	if err != nil {
		internalError(w, r, err)
		return
	}
	if user.Disabled {
		writeError(w, http.StatusUnauthorized, "the code is wrong or has expired")
		return
	}
	cutoff := time.Now().Add(-deviceIdleLimit)
	count, err := s.Queries.CountDevices(r.Context(), store.CountDevicesParams{UserID: user.ID, Cutoff: &cutoff})
	if err != nil {
		internalError(w, r, err)
		return
	}
	if count >= maxDevices {
		writeError(w, http.StatusConflict, "a user can have at most 20 paired phones")
		return
	}
	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		internalError(w, r, err)
		return
	}
	device, err := s.Queries.CreateDevice(r.Context(), store.CreateDeviceParams{UserID: user.ID, Name: name, TokenHash: tokenHash, Platform: platform})
	if err != nil {
		internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Token    string `json:"token"`
		DeviceID int64  `json:"deviceId"`
		Login    string `json:"login"`
	}{token, device.ID, user.Login})
	s.note(r, user.ID, "device_pair", device.ID, name)
}

// checkPhotos tells a client which of its files the library already has, by the key an upload
// is looked up with. A file in the trash or deleted for good is not wanted again: Receive leaves
// both as they are, so the client skips them too.
func (s *server) checkPhotos(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hashes []string `json:"hashes"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if len(req.Hashes) == 0 || len(req.Hashes) > maxCheckHashes {
		writeError(w, http.StatusBadRequest, "send 1 to 500 hashes")
		return
	}
	hashes := make([][]byte, len(req.Hashes))
	for i, text := range req.Hashes {
		raw, err := hex.DecodeString(text)
		if err != nil || len(raw) != sha256.Size {
			writeError(w, http.StatusBadRequest, "a hash is 64 hexadecimal characters")
			return
		}
		hashes[i] = raw
	}
	ownerID := currentUser(r).ID
	rows, err := s.Queries.ListPhotoStatesByHash(r.Context(), store.ListPhotoStatesByHashParams{OwnerID: ownerID, Hashes: hashes})
	if err != nil {
		internalError(w, r, err)
		return
	}
	states := make(map[string]string, len(rows))
	for _, row := range rows {
		state := "present"
		if row.PurgedAt != nil {
			state = "purged"
		} else {
			present, err := s.Layout.HasOriginal(ownerID, row.Sha256, row.Mime, row.SourcePath, row.Size)
			if errors.Is(err, storage.ErrNoLibrary) {
				internalError(w, r, err)
				return
			}
			switch {
			case err != nil || !present || row.SourcePath == nil && row.DamagedAt != nil || row.SourcePath != nil && ingest.Overwritten(row.Problem, row.Detail):
				state = "missing"
			case row.DeletedAt != nil:
				state = "trashed"
			}
		}
		states[hex.EncodeToString(row.Sha256)] = state
	}
	type result struct {
		Sha256 string `json:"sha256"`
		Status string `json:"status"`
	}
	out := make([]result, len(req.Hashes))
	for i, text := range req.Hashes {
		key := hex.EncodeToString(hashes[i])
		status, ok := states[key]
		if !ok {
			status = "missing"
		}
		out[i] = result{text, status}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

func validFileName(name string) bool {
	return name != "" && utf8.RuneCountInString(name) <= maxFileNameLen && !strings.ContainsFunc(name, unicode.IsControl)
}

// receiveFile takes a file as the whole request body, which a background session on a phone can
// send straight from disk, with no multipart envelope around it. It works as a WebDAV upload
// does: a photo the owner deleted stays deleted.
func (s *server) receiveFile(w http.ResponseWriter, r *http.Request) {
	if s.demoLibraryFull(w, r) {
		return
	}
	user := currentUser(r)
	var event store.RecordActivityParams
	event.Action = "upload"
	event.AccountID = &user.ID
	rec := &responseRecorder{ResponseWriter: w}
	w = rec
	defer s.recordActivity(r, rec, &event)
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if !validFileName(name) {
		writeError(w, http.StatusBadRequest, "name is the file name, 1 to 255 characters")
		return
	}
	takenAt, ok := sentDate(r.URL.Query().Get("takenAt"))
	if !ok {
		writeError(w, http.StatusBadRequest, badSentDate)
		return
	}
	var albumID int64
	if value := r.URL.Query().Get("album"); value != "" {
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		if _, ok := s.memberAlbum(w, r, id, true); !ok {
			return
		}
		albumID = id
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	res, err := s.Ingest.Receive(r.Context(), user.ID, r.Body, name, takenAt)
	if res.MIME != "" {
		event.MediaType, event.SizeBytes = &res.MIME, &res.Size
	}
	if err != nil {
		uploadError(w, r, err)
		return
	}
	s.answerReceived(w, r, res, albumID, &event)
}

const badSentDate = "takenAt is a date and time, such as 2026-05-01T10:30:00Z"

// sentDate reads the time a phone says a file was taken; nil when it sends none.
// A time that cannot be right is dropped rather than refused, so that a phone
// with a wrong clock or a broken file date still gets its photo stored.
func sentDate(value string) (*time.Time, bool) {
	if value == "" {
		return nil, true
	}
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, false
	}
	if at.Year() < 1800 || at.After(time.Now().Add(48*time.Hour)) {
		return nil, true
	}
	return &at, true
}

// answerReceived tells a phone what became of a file it sent, and adds the photo to the album.
func (s *server) answerReceived(w http.ResponseWriter, r *http.Request, res ingest.Result, albumID int64, event *store.RecordActivityParams) {
	if res.InTrash || res.Purged {
		state := "trashed"
		if res.Purged {
			state = "purged"
		}
		event.Outcome = state
		writeJSON(w, http.StatusOK, map[string]any{"photo": nil, "duplicate": true, "status": state})
		return
	}
	event.Outcome = "accepted"
	if res.Duplicate {
		event.Outcome = "duplicate"
	}
	event.MediaID = &res.Photo.ID
	if albumID != 0 {
		err := s.Queries.AddPhotosToAlbum(r.Context(), store.AddPhotosToAlbumParams{AlbumID: albumID, UserID: currentUser(r).ID, Ids: []int64{res.Photo.ID}})
		if err != nil {
			internalError(w, r, err)
			return
		}
	}
	showLocation, err := s.showLocation(r.Context())
	if err != nil {
		internalError(w, r, err)
		return
	}
	status := http.StatusCreated
	if res.Duplicate {
		status = http.StatusOK
	}
	writeJSON(w, status, map[string]any{"photo": s.withPlace(r, toPhotoJSON(res.Photo, showLocation)), "duplicate": res.Duplicate, "status": "present"})
}

// leaveDevice is a phone taking itself off the server: it deletes the token that sent the request,
// which is the only thing it can name, and so cannot touch another phone. The cookie does not reach
// it, and a token that has expired still can, as a phone about to be removed may have been idle.
func (s *server) leaveDevice(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		writeError(w, http.StatusUnauthorized, "not logged in")
		return
	}
	left, err := s.Queries.DeleteOwnDevice(r.Context(), auth.HashSessionToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		// Already gone: revoked in the profile, or never paired.
		writeError(w, http.StatusUnauthorized, "not logged in")
		return
	}
	if err != nil {
		internalError(w, r, err)
		return
	}
	s.note(r, left.UserID, "device_remove", left.ID, "")
	w.WriteHeader(http.StatusNoContent)
}
