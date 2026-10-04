// Command hearthkey-dev-license is a stand-in for the licence service, for
// development only. It answers the check-in contract in the README's Licence
// section with a lease for whatever instance asks, carrying the organizations
// feature, signed with a key pair of its own that it generates on first run
// and keeps in a file. A server trusts that key only when it was built with
// the devlicense tag and HEARTHKEY_DEV_LICENSE_PUBLIC_KEY names it; any other
// build refuses every lease this signs.
//
//	hearthkey-dev-license -key .dev-license.key -addr 127.0.0.1:18090
//	hearthkey-dev-license -key .dev-license.key -public-key
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/hearthkey/hearthkey/backend/ee/license"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:18090", "address to listen on")
	keyFile := flag.String("key", ".dev-license.key", "file holding the signing key's seed; generated when missing")
	printPublic := flag.Bool("public-key", false, "print the public key in standard base64 and exit")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))

	key, err := loadOrGenerate(*keyFile)
	if err != nil {
		log.Error("signing key", "err", err)
		os.Exit(1)
	}
	public := base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
	if *printPublic {
		fmt.Println(public)
		return
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+license.CheckInPath, func(w http.ResponseWriter, r *http.Request) { checkIn(w, r, key, log) })
	log.Warn("development licence service: never point a production server here",
		"addr", *addr, "check_in", license.CheckInPath, "public_key", public)
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := srv.ListenAndServe(); err != nil {
		log.Error("listen", "err", err)
		os.Exit(1)
	}
}

// loadOrGenerate reads the key's seed from path, or makes a new key and
// writes its seed there, readable by its owner alone. The file is the only
// copy; it is never committed.
func loadOrGenerate(path string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // the path is the operator's own flag
	switch {
	case err == nil:
		seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf("%s does not hold a %d-byte seed in standard base64", path, ed25519.SeedSize)
		}
		return ed25519.NewKeyFromSeed(seed), nil
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	seed := base64.StdEncoding.EncodeToString(key.Seed()) + "\n"
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		return nil, err
	}
	return key, nil
}

// checkIn answers one check-in: any non-empty key is accepted for the
// instance that sent it, with a lease good for seven days on a subscription
// that runs a year. The key itself is never logged.
func checkIn(w http.ResponseWriter, r *http.Request, key ed25519.PrivateKey, log *slog.Logger) {
	var req license.CheckInRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || req.LicenseKey == "" {
		refuse(w, "license_invalid", "the check-in carried no licence key")
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	signed, err := license.Sign(license.Lease{
		LicenseID: "lic_dev", InstanceID: req.InstanceID, Features: []string{"organizations"},
		Limits:             json.RawMessage(`{}`),
		SubscriptionEndsAt: now.AddDate(1, 0, 0), ValidUntil: now.Add(7 * 24 * time.Hour), IssuedAt: now,
	}, key)
	if err != nil {
		log.Error("sign lease", "err", err)
		http.Error(w, "sign lease", http.StatusInternalServerError)
		return
	}
	log.Info("check-in", "instance", req.InstanceID, "server_version", req.ServerVersion,
		"organizations", req.Counts.Organizations, "active_people", req.Counts.ActivePeople, "identities", req.Counts.Identities)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(license.CheckInAnswer{Lease: signed})
}

func refuse(w http.ResponseWriter, code, message string) {
	var e license.ErrorAnswer
	e.Error.Code, e.Error.Message = code, message
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(e)
}
