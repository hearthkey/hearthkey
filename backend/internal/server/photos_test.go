package server

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/config"
	"github.com/hearthkey/hearthkey/backend/internal/crypto"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
	"github.com/hearthkey/hearthkey/backend/internal/kms"
	"github.com/hearthkey/hearthkey/backend/internal/metrics"
	"github.com/hearthkey/hearthkey/backend/internal/photos"
	"github.com/hearthkey/hearthkey/backend/internal/store"
	"github.com/hearthkey/hearthkey/backend/internal/testdb"
)

// upload sends raw bytes with a content type of its own, which no other
// route in this API accepts.
func (s *dbServer) upload(method, path, token, contentType string, body []byte, headers map[string]string, out any) *http.Response {
	s.t.Helper()
	req, err := http.NewRequest(method, s.URL+path, bytes.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && len(raw) > 0 {
		if err := decodePhotoBody(out, raw); err != nil {
			s.t.Fatalf("%s %s: decode %q: %v", method, path, raw, err)
		}
	}
	return res
}

// decodePhotoBody puts the response body where the caller wants it: raw
// bytes for an image, JSON for everything else.
func decodePhotoBody(out any, raw []byte) error {
	if p, ok := out.(*[]byte); ok {
		*p = raw
		return nil
	}
	return json.Unmarshal(raw, out)
}

// newPhotoServer is newDBServer with server options of the test's choosing,
// which is how the metrics recorder gets in.
func newPhotoServer(t *testing.T, opts Options) *dbServer {
	t.Helper()
	pool := testdb.Open(t)
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	root, err := crypto.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	ring, err := kms.Load(context.Background(), store.New(pool), root, log)
	if err != nil {
		t.Fatal(err)
	}
	opts.AuthTuning = fastAuth()
	ts := httptest.NewServer(New(config.Config{}, pool, ring, log, opts))
	t.Cleanup(ts.Close)
	return &dbServer{Server: ts, pool: pool, t: t, logs: logs}
}

// auditLines picks the audit events about photos out of the server log.
func auditLines(log string) []string {
	var lines []string
	for _, line := range strings.Split(log, "\n") {
		if strings.Contains(line, "msg=audit") && strings.Contains(line, "action=account.photo") {
			lines = append(lines, line)
		}
	}
	return lines
}

// solidPNG is a PNG of one colour, the smallest real image a test can send.
func solidPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// gpsJPEG is a JPEG with an APP1 EXIF segment carrying a GPS directory, the
// way one off a phone arrives.
func gpsJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for y := range 240 {
		for x := range 320 {
			img.Set(x, y, color.RGBA{R: 0x30, G: 0x90, B: 0xc0, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	payload := append([]byte("Exif\x00\x00"),
		'M', 'M', 0x00, 0x2a, 0x00, 0x00, 0x00, 0x08,
		0x00, 0x01,
		0x88, 0x25, 0x00, 0x04, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x1a,
		0x00, 0x00, 0x00, 0x00,
		0x00, 0x01,
		0x00, 0x01, 0x00, 0x02, 0x00, 0x00, 0x00, 0x02, 'N', 0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
	)
	out := append([]byte{}, raw[:2]...)
	//nolint:gosec // the fixture's segment is a few dozen bytes long
	out = append(out, 0xff, 0xe1, byte((len(payload)+2)>>8), byte((len(payload)+2)&0xff))
	out = append(out, payload...)
	return append(out, raw[2:]...)
}

// hugePNGHeader is a PNG header alone declaring an enormous image: a hundred
// bytes claiming to be gigabytes.
func hugePNGHeader(side uint32) []byte {
	ihdr := make([]byte, 0, 13)
	ihdr = binary.BigEndian.AppendUint32(ihdr, side)
	ihdr = binary.BigEndian.AppendUint32(ihdr, side)
	ihdr = append(ihdr, 8, 6, 0, 0, 0)
	out := []byte("\x89PNG\r\n\x1a\n")
	out = binary.BigEndian.AppendUint32(out, uint32(len(ihdr))) //nolint:gosec // a 13-byte header
	out = append(out, "IHDR"...)
	out = append(out, ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(append([]byte("IHDR"), ihdr...)))
}

// The whole round trip: upload, the versioned URL on every user shape, the
// served bytes, a replacement, and removal.
func TestAccountPhoto(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	sess := s.setup()
	admin, adminID := sess.Token, sess.User.ID
	if sess.User.PhotoURL != nil {
		t.Fatalf("a new account has a photo: %v", *sess.User.PhotoURL)
	}

	var res api.PhotoResponse
	got := s.upload(http.MethodPut, "/api/v1/account/photo", admin, "image/jpeg", gpsJPEG(t), nil, &res)
	if got.StatusCode != http.StatusOK {
		t.Fatalf("upload: %d", got.StatusCode)
	}
	if want := "/api/v1/users/" + adminID + "/photo?v="; !strings.HasPrefix(res.PhotoURL, want) || len(res.PhotoURL) != len(want)+8 {
		t.Fatalf("photoUrl %q", res.PhotoURL)
	}

	// Every shape that names a person carries the same URL.
	var me api.MeResponse
	s.call(http.MethodGet, "/api/v1/auth/me", admin, nil, &me)
	if me.PhotoURL == nil || *me.PhotoURL != res.PhotoURL {
		t.Errorf("me: %v", me.PhotoURL)
	}
	var user api.AdminUserResponse
	s.call(http.MethodGet, "/api/v1/users/"+adminID, admin, nil, &user)
	if user.PhotoURL == nil || *user.PhotoURL != res.PhotoURL {
		t.Errorf("admin shape: %v", user.PhotoURL)
	}
	var list api.UserListResponse
	s.call(http.MethodGet, "/api/v1/users", admin, nil, &list)
	if len(list.Users) != 1 || list.Users[0].PhotoURL == nil || *list.Users[0].PhotoURL != res.PhotoURL {
		t.Errorf("listing: %+v", list.Users)
	}
	var dir api.DirectoryListResponse
	s.call(http.MethodGet, "/api/v1/directory/users?query=admin@example.com", admin, nil, &dir)
	if len(dir.Users) != 1 || dir.Users[0].PhotoURL == nil || *dir.Users[0].PhotoURL != res.PhotoURL {
		t.Errorf("directory: %+v", dir.Users)
	}

	// The served bytes are a 256 by 256 JPEG this server encoded, with
	// nothing of the phone's metadata left in them.
	var served []byte
	got = s.upload(http.MethodGet, res.PhotoURL, admin, "", nil, nil, &served)
	if got.StatusCode != http.StatusOK {
		t.Fatalf("serve: %d", got.StatusCode)
	}
	for header, want := range map[string]string{
		"Content-Type":           "image/jpeg",
		"X-Content-Type-Options": "nosniff",
		"Content-Disposition":    "inline",
		"Cache-Control":          photoCacheControl,
		"Pragma":                 "",
	} {
		if have := got.Header.Get(header); have != want {
			t.Errorf("%s: %q, want %q", header, have, want)
		}
	}
	img, format, err := image.Decode(bytes.NewReader(served))
	if err != nil || format != "jpeg" {
		t.Fatalf("served bytes: %v %q", err, format)
	}
	if b := img.Bounds(); b.Dx() != photos.Size || b.Dy() != photos.Size {
		t.Errorf("served %dx%d", b.Dx(), b.Dy())
	}
	if bytes.Contains(served, []byte{0xff, 0xe1}) || bytes.Contains(served, []byte("Exif")) {
		t.Error("the EXIF segment reached the browser")
	}

	// A different photo is a different URL, so the immutable cache is safe.
	var second api.PhotoResponse
	s.upload(http.MethodPut, "/api/v1/account/photo", admin, "image/png", solidPNG(t, 400, 200, color.RGBA{G: 0xc0, A: 0xff}), nil, &second)
	if second.PhotoURL == res.PhotoURL {
		t.Fatalf("the URL did not change: %q", second.PhotoURL)
	}
	if got := s.upload(http.MethodGet, second.PhotoURL, admin, "", nil, nil, nil); got.StatusCode != http.StatusOK {
		t.Fatalf("serve the replacement: %d", got.StatusCode)
	}

	// Both changes are in the audit log, naming the person by id and never
	// by address.
	events := auditLines(s.logs.String())
	if n := strings.Count(strings.Join(events, "\n"), "action=account.photo_updated"); n != 2 {
		t.Errorf("%d photo_updated events in %v", n, events)
	}
	for _, line := range events {
		if strings.Contains(line, "admin@example.com") {
			t.Errorf("an audit event named the address: %s", line)
		}
		if strings.Contains(line, "target_id="+adminID) {
			continue
		}
		t.Errorf("event does not name the person by id: %s", line)
	}

	// Removing it takes the URL off every shape and the bytes off the route.
	if got := s.call(http.MethodDelete, "/api/v1/account/photo", admin, nil, nil); got.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", got.StatusCode)
	}
	var bad httpx.ErrorResponse
	got = s.upload(http.MethodGet, second.PhotoURL, admin, "", nil, nil, &bad)
	errorCode(t, got, &bad, http.StatusNotFound, "photo_not_found")
	s.call(http.MethodGet, "/api/v1/users/"+adminID, admin, nil, &user)
	if user.PhotoURL != nil {
		t.Errorf("photoUrl after removal: %v", *user.PhotoURL)
	}
	if !strings.Contains(s.logs.String(), "action=account.photo_removed") {
		t.Error("no photo_removed event")
	}
	// Removing one that is not there is the state the caller asked for.
	if got := s.call(http.MethodDelete, "/api/v1/account/photo", admin, nil, nil); got.StatusCode != http.StatusNoContent {
		t.Fatalf("delete again: %d", got.StatusCode)
	}
	// An unknown person's photo says as little as a missing one.
	got = s.upload(http.MethodGet, "/api/v1/users/"+uuid.NewString()+"/photo", admin, "", nil, nil, &bad)
	errorCode(t, got, &bad, http.StatusNotFound, "photo_not_found")
	got = s.upload(http.MethodGet, "/api/v1/users/not-a-uuid/photo", admin, "", nil, nil, &bad)
	errorCode(t, got, &bad, http.StatusNotFound, "user_not_found")
}

// What the upload refuses, and with which code. The type is decided by the
// bytes: a header saying image/png buys nothing.
func TestPhotoUploadRefusals(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token

	for name, tc := range map[string]struct {
		contentType string
		body        []byte
		status      int
		code        string
	}{
		"svg":              {"image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 400, "photo_type_unsupported"},
		"gif":              {"image/gif", append([]byte("GIF89a"), bytes.Repeat([]byte{0}, 64)...), 400, "photo_type_unsupported"},
		"html named a png": {"image/png", []byte("<!DOCTYPE html><html><body>hello</body></html>"), 400, "photo_type_unsupported"},
		"empty":            {"image/png", nil, 400, "photo_type_unsupported"},
		"json":             {"application/json", []byte(`{"photo": "please"}`), 400, "photo_type_unsupported"},
		"truncated jpeg":   {"image/jpeg", append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{0x41}, 128)...), 400, "photo_unreadable"},
		"forged header":    {"image/png", hugePNGHeader(60000), 400, "photo_dimensions_too_large"},
		"too large":        {"image/jpeg", oversized(), 413, "photo_too_large"},
	} {
		var bad httpx.ErrorResponse
		res := s.upload(http.MethodPut, "/api/v1/account/photo", admin, tc.contentType, tc.body, nil, &bad)
		if res.StatusCode != tc.status || bad.Error.Code != tc.code {
			t.Errorf("%s: %d %q, want %d %q", name, res.StatusCode, bad.Error.Code, tc.status, tc.code)
		}
	}
	// Nothing was stored by any of that.
	var me api.MeResponse
	s.call(http.MethodGet, "/api/v1/auth/me", admin, nil, &me)
	if me.PhotoURL != nil {
		t.Fatalf("a refused upload was stored: %v", *me.PhotoURL)
	}
}

// oversized is a JPEG-looking body one byte over the cap. The body is cut
// off by MaxBytesReader, so the bytes after the first few never matter.
func oversized() []byte {
	body := make([]byte, photos.MaxUploadBytes+1)
	body[0], body[1], body[2] = 0xff, 0xd8, 0xff
	return body
}

// Who may do what: anyone signed in may fetch a photo, only its owner may
// set it, and only an administrator may remove someone else's.
func TestPhotoRouteAccess(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup()
	memberID, memberToken := s.member(admin.Token)

	var res api.PhotoResponse
	s.upload(http.MethodPut, "/api/v1/account/photo", memberToken, "image/png", solidPNG(t, 64, 64, color.RGBA{B: 0xff, A: 0xff}), nil, &res)
	if res.PhotoURL == "" {
		t.Fatal("the member could not set their own photo")
	}

	// An identity has no account, so it cannot upload; it may still see a
	// photo, because one is drawn beside a name wherever a name appears.
	var created api.IdentityCreatedResponse
	s.call(http.MethodPost, "/api/v1/identities", admin.Token,
		api.IdentityRequest{Name: "jellyfin"}, &created)
	var login api.IdentityLoginResponse
	s.call(http.MethodPost, "/api/v1/auth/identity/login", "",
		api.IdentityLoginRequest{ClientID: created.ClientID, ClientSecret: created.ClientSecret}, &login)
	if got := s.upload(http.MethodGet, res.PhotoURL, login.AccessToken, "", nil, nil, nil); got.StatusCode != http.StatusOK {
		t.Errorf("identity fetching a photo: %d", got.StatusCode)
	}
	var bad httpx.ErrorResponse
	got := s.upload(http.MethodPut, "/api/v1/account/photo", login.AccessToken, "image/png", solidPNG(t, 8, 8, color.RGBA{A: 0xff}), nil, &bad)
	errorCode(t, got, &bad, http.StatusForbidden, "user_session_required")

	// Nobody sees a photo without a token at all.
	got = s.upload(http.MethodGet, res.PhotoURL, "", "", nil, nil, &bad)
	errorCode(t, got, &bad, http.StatusUnauthorized, "unauthorized")

	// A member may not remove someone else's photo; an administrator may,
	// which is the whole of moderation.
	got = s.call(http.MethodDelete, "/api/v1/users/"+admin.User.ID+"/photo", memberToken, nil, &bad)
	errorCode(t, got, &bad, http.StatusForbidden, "permission_denied")
	if got := s.call(http.MethodDelete, "/api/v1/users/"+memberID+"/photo", admin.Token, nil, nil); got.StatusCode != http.StatusNoContent {
		t.Fatalf("admin removing a member's photo: %d", got.StatusCode)
	}
	got = s.upload(http.MethodGet, res.PhotoURL, admin.Token, "", nil, nil, &bad)
	errorCode(t, got, &bad, http.StatusNotFound, "photo_not_found")
	got = s.call(http.MethodDelete, "/api/v1/users/"+uuid.NewString()+"/photo", admin.Token, nil, &bad)
	errorCode(t, got, &bad, http.StatusNotFound, "user_not_found")
}

// A write authenticated by the session cookie has to come from this site,
// exactly as every other write does; the upload is not outside that check
// because it is outside the content-type one.
func TestPhotoUploadThroughCookie(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	var sess api.SessionResponse
	res := s.do(http.MethodPost, "/api/v1/setup", nil,
		map[string]any{"email": "admin@example.com", "password": "password1", "firstName": "Ada", "lastName": "Lovelace", "cookie": true}, &sess)
	c := sessionCookieFrom(t, res)
	body := solidPNG(t, 120, 80, color.RGBA{R: 0xff, A: 0xff})
	cookie := map[string]string{"Cookie": c.Name + "=" + c.Value}

	cross := map[string]string{"Cookie": cookie["Cookie"], "Sec-Fetch-Site": "cross-site"}
	var bad httpx.ErrorResponse
	got := s.upload(http.MethodPut, "/api/v1/account/photo", "", "image/png", body, cross, &bad)
	errorCode(t, got, &bad, http.StatusForbidden, "cross_site_request")

	same := map[string]string{"Cookie": cookie["Cookie"], "Sec-Fetch-Site": "same-origin"}
	var ok api.PhotoResponse
	if got := s.upload(http.MethodPut, "/api/v1/account/photo", "", "image/png", body, same, &ok); got.StatusCode != http.StatusOK {
		t.Fatalf("same-origin upload: %d", got.StatusCode)
	}
	if got := s.upload(http.MethodGet, ok.PhotoURL, "", "", nil, cookie, nil); got.StatusCode != http.StatusOK {
		t.Fatalf("serve through the cookie: %d", got.StatusCode)
	}
}

// Deleting a person anonymises their row; their photo goes with everything
// else that identifies them.
func TestDeletingAUserRemovesTheirPhoto(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	memberID, memberToken := s.member(admin)

	var res api.PhotoResponse
	s.upload(http.MethodPut, "/api/v1/account/photo", memberToken, "image/png", solidPNG(t, 300, 300, color.RGBA{R: 0x40, G: 0x40, A: 0xff}), nil, &res)
	if got := s.upload(http.MethodGet, res.PhotoURL, admin, "", nil, nil, nil); got.StatusCode != http.StatusOK {
		t.Fatalf("before the delete: %d", got.StatusCode)
	}

	if got := s.call(http.MethodDelete, "/api/v1/users/"+memberID+"?confirm=dana@example.com", admin, nil, nil); got.StatusCode != http.StatusNoContent {
		t.Fatalf("delete user: %d", got.StatusCode)
	}
	var bad httpx.ErrorResponse
	got := s.upload(http.MethodGet, res.PhotoURL, admin, "", nil, nil, &bad)
	errorCode(t, got, &bad, http.StatusNotFound, "photo_not_found")
	var user api.AdminUserResponse
	s.call(http.MethodGet, "/api/v1/users/"+memberID, admin, nil, &user)
	if user.PhotoURL != nil {
		t.Errorf("photoUrl after the delete: %v", *user.PhotoURL)
	}
}

// The photo is the one API response that may be cached. This walks the route
// table, calls every route on it and checks the header on each answer, so a
// route added later cannot quietly become the second exception.
func TestPhotoIsTheOnlyCacheableAPIResponse(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	sess := s.setup()
	admin, adminID := sess.Token, sess.User.ID

	const photoRoute = "/api/v1/users/{id}/photo"
	fill := strings.NewReplacer(
		"{id}", adminID,
		"{project}", "homelab",
		"{env}", "dev",
		"{token}", "hki_nosuchtoken",
		"*", "app/KEY",
	)

	type endpoint struct{ method, route string }
	var walked []endpoint
	err := chi.Walk(s.handler(), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if strings.HasPrefix(route, "/api/") {
			walked = append(walked, endpoint{method, route})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(walked) < 40 {
		t.Fatalf("the walk found only %d API routes", len(walked))
	}
	// The cacheable one goes first, while the session is certainly still
	// live: several of the routes below revoke it, which is their job.
	slices.SortStableFunc(walked, func(a, b endpoint) int {
		return boolToInt(b.method == http.MethodGet && b.route == photoRoute) -
			boolToInt(a.method == http.MethodGet && a.route == photoRoute)
	})

	for _, e := range walked {
		if e.method == http.MethodGet && e.route == photoRoute {
			// The one route with something to cache needs something to serve.
			var res api.PhotoResponse
			s.upload(http.MethodPut, "/api/v1/account/photo", admin, "image/png",
				solidPNG(t, 32, 32, color.RGBA{G: 0x80, A: 0xff}), nil, &res)
			got := s.upload(e.method, fill.Replace(e.route), admin, "", nil, nil, nil)
			if got.StatusCode != http.StatusOK || got.Header.Get("Cache-Control") != photoCacheControl || got.Header.Get("Pragma") != "" {
				t.Errorf("%s %s: %d %q %q, want the immutable answer",
					e.method, e.route, got.StatusCode, got.Header.Get("Cache-Control"), got.Header.Get("Pragma"))
			}
			continue
		}
		got := s.upload(e.method, fill.Replace(e.route), admin, "", nil, nil, nil)
		cache, pragma := got.Header.Get("Cache-Control"), got.Header.Get("Pragma")
		if cache != "no-store" || pragma != "no-cache" {
			t.Errorf("%s %s: Cache-Control %q Pragma %q (status %d)", e.method, e.route, cache, pragma, got.StatusCode)
		}
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// handler is the router under test, for walking its route table.
func (s *dbServer) handler() chi.Routes {
	s.t.Helper()
	routes, ok := s.Config.Handler.(chi.Routes)
	if !ok {
		s.t.Fatalf("the server handler is a %T, not a chi router", s.Config.Handler)
	}
	return routes
}

// Uploads are counted by outcome, and the label is a fixed set of codes
// rather than anything about the person.
func TestPhotoUploadsAreCounted(t *testing.T) {
	t.Parallel()
	m, err := metrics.New(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	s := newPhotoServer(t, Options{Metrics: m})
	admin := s.setup().Token

	s.upload(http.MethodPut, "/api/v1/account/photo", admin, "image/png", solidPNG(t, 64, 64, color.RGBA{B: 0x80, A: 0xff}), nil, nil)
	s.upload(http.MethodPut, "/api/v1/account/photo", admin, "image/gif", []byte("GIF89a"), nil, nil)

	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rec.Body.String()
	for _, want := range []string{
		`hearthkey_photo_uploads_total{outcome="stored"} 1`,
		`hearthkey_photo_uploads_total{outcome="photo_type_unsupported"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("%q missing from the scrape:\n%s", want, body)
		}
	}
}
