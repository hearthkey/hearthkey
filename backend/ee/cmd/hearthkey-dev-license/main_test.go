package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/hearthkey/hearthkey-backend/ee/license"
)

// The key is made once, kept owner-only, and read back the same; a check-in
// gets a lease for the instance that asked, which verifies against it.
func TestStandInAnswersTheCheckInContract(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dev.key")
	key, err := loadOrGenerate(path)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", info, err)
	}
	again, err := loadOrGenerate(path)
	if err != nil || !again.Equal(key) {
		t.Fatalf("read back a different key: %v", err)
	}

	log := slog.New(slog.DiscardHandler)
	instance := uuid.New()
	ask := func(body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		w := httptest.NewRecorder()
		checkIn(w, httptest.NewRequest(http.MethodPost, license.CheckInPath, bytes.NewReader(b)), key, log)
		return w
	}
	w := ask(license.CheckInRequest{LicenseKey: "dev", InstanceID: instance, ServerVersion: "test"})
	var answer license.CheckInAnswer
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &answer) != nil {
		t.Fatalf("check-in: %d %s", w.Code, w.Body)
	}
	lease, err := license.Verify(answer.Lease, []ed25519.PublicKey{key.Public().(ed25519.PublicKey)}, instance)
	if err != nil || len(lease.Features) != 1 || lease.Features[0] != "organizations" {
		t.Fatalf("lease: %+v %v", lease, err)
	}

	w = ask(license.CheckInRequest{InstanceID: instance})
	var refused license.ErrorAnswer
	if w.Code != http.StatusBadRequest || json.Unmarshal(w.Body.Bytes(), &refused) != nil || refused.Error.Code != "license_invalid" {
		t.Fatalf("no key: %d %s", w.Code, w.Body)
	}
}
