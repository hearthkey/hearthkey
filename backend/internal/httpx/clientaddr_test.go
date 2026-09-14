package httpx

import (
	"net/http"
	"testing"
)

func TestParseTrustedProxies(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int
		ok   bool
	}{
		{"", 0, true},
		{"private", 8, true},
		{"PRIVATE", 8, true},
		{"10.0.0.0/8, 192.168.1.5", 2, true},
		{"2001:db8::/32,::1", 2, true},
		{"10.0.0.0/8,", 1, true},
		{"proxy.example", 0, false},
		{"10.0.0.0/33", 0, false},
		{",", 0, false},
	} {
		got, err := ParseTrustedProxies(tc.in)
		if (err == nil) != tc.ok || len(got) != tc.want {
			t.Errorf("ParseTrustedProxies(%q) = %v, %v; want %d ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

func TestClientAddr(t *testing.T) {
	private, _ := ParseTrustedProxies("private")
	one, _ := ParseTrustedProxies("10.0.0.9")
	for _, tc := range []struct {
		name    string
		peer    string
		fwd     []string
		trusted TrustedProxies
		want    string
	}{
		{"no proxies, header ignored", "203.0.113.5:4242", []string{"198.51.100.1"}, nil, "203.0.113.5"},
		{"untrusted peer", "203.0.113.5:4242", []string{"198.51.100.1"}, private, "203.0.113.5"},
		{"trusted peer, no header", "10.0.0.9:80", nil, private, "10.0.0.9"},
		{"trusted peer, one hop", "10.0.0.9:80", []string{"198.51.100.1"}, private, "198.51.100.1"},
		{"client-written entries are ignored", "10.0.0.9:80", []string{"1.1.1.1, 198.51.100.1"}, private, "198.51.100.1"},
		{"trusted hops are skipped", "10.0.0.9:80", []string{"198.51.100.1, 10.0.0.2"}, private, "198.51.100.1"},
		{"repeated headers", "10.0.0.9:80", []string{"1.1.1.1", "198.51.100.1"}, private, "198.51.100.1"},
		{"all hops trusted", "10.0.0.9:80", []string{"10.0.0.3, 10.0.0.2"}, private, "10.0.0.3"},
		{"garbage from a trusted proxy", "10.0.0.9:80", []string{"198.51.100.1, nonsense"}, private, "10.0.0.9"},
		{"port and brackets", "10.0.0.9:80", []string{"[2001:db8::7]:5000"}, private, "2001:db8::7"},
		{"mapped v4", "[::ffff:10.0.0.9]:80", []string{"::ffff:198.51.100.1"}, one, "198.51.100.1"},
		{"only the listed proxy", "10.0.0.8:80", []string{"198.51.100.1"}, one, "10.0.0.8"},
		{"unparseable peer", "pipe", []string{"198.51.100.1"}, private, "pipe"},
	} {
		r := &http.Request{RemoteAddr: tc.peer, Header: http.Header{}}
		for _, h := range tc.fwd {
			r.Header.Add("X-Forwarded-For", h)
		}
		if got := ClientAddr(r, tc.trusted); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
