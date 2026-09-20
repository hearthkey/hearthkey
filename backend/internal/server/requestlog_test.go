package server

import (
	"net/http"
	"strings"
	"testing"
)

// The request log names the caller on every authenticated request and the
// key on secret routes, so a read is attributable, not only a write.
func TestRequestLogCarriesActorAndKey(t *testing.T) {
	s := newDBServer(t)
	sess := s.setup()
	s.project(sess.Token, "homelab")
	actor := "actor_type=user actor_id=" + sess.User.ID

	requestLine := func(method, path string) string {
		t.Helper()
		for _, line := range strings.Split(s.logs.String(), "\n") {
			if strings.Contains(line, "msg=request") && strings.Contains(line, "method="+method+" ") && strings.Contains(line, "path="+path+" ") {
				return line
			}
		}
		t.Fatalf("no request line for %s %s in:\n%s", method, path, s.logs.String())
		return ""
	}

	s.logs.Reset()
	res := s.call(http.MethodPut, dev+"/secrets/jellyfin/DB_PASSWORD", sess.Token, map[string]string{"value": "hunter2"}, nil)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("put %d", res.StatusCode)
	}
	if line := requestLine("PUT", dev+"/secrets/jellyfin/DB_PASSWORD"); !strings.Contains(line, actor) || !strings.Contains(line, "key=jellyfin/DB_PASSWORD") {
		t.Fatalf("write line lacks actor or key: %s", line)
	}
	if strings.Contains(s.logs.String(), "hunter2") {
		t.Fatal("a secret value reached the log")
	}

	res = s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", sess.Token, nil, nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("get %d", res.StatusCode)
	}
	if line := requestLine("GET", dev+"/secrets/jellyfin/DB_PASSWORD"); !strings.Contains(line, actor) || !strings.Contains(line, "key=jellyfin/DB_PASSWORD") {
		t.Fatalf("read line lacks actor or key: %s", line)
	}
	// The versions sub-resource logs the key, not the path suffix.
	s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD/versions", sess.Token, nil, nil)
	if line := requestLine("GET", dev+"/secrets/jellyfin/DB_PASSWORD/versions"); !strings.Contains(line, "key=jellyfin/DB_PASSWORD ") && !strings.HasSuffix(line, "key=jellyfin/DB_PASSWORD") {
		t.Fatalf("versions line: %s", line)
	}
	// A list has an actor but no key; an unauthenticated request has neither.
	s.call(http.MethodGet, dev+"/secrets", sess.Token, nil, nil)
	if line := requestLine("GET", dev+"/secrets"); !strings.Contains(line, actor) || strings.Contains(line, "key=") {
		t.Fatalf("list line: %s", line)
	}
	s.call(http.MethodGet, dev+"/secrets/jellyfin/DB_PASSWORD", "", nil, nil)
	lines := strings.Split(s.logs.String(), "\n")
	last := lines[len(lines)-2]
	if !strings.Contains(last, "status=401") || strings.Contains(last, "actor_") || strings.Contains(last, "key=") {
		t.Fatalf("unauthenticated line: %s", last)
	}
}
