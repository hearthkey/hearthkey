package httpx

import (
	"errors"
	"net/http/httptest"
	"testing"
)

func parse(t *testing.T, query string) (Page, error) {
	t.Helper()
	return ParsePage(httptest.NewRequest("GET", "/api/v1/projects?"+query, nil))
}

func TestParsePage(t *testing.T) {
	p, err := parse(t, "")
	if err != nil || p.Limit != DefaultLimit || p.After != "" || p.Rows() != DefaultLimit+1 {
		t.Fatalf("defaults: %+v %v", p, err)
	}
	if p, err := parse(t, "limit=7"); err != nil || p.Limit != 7 {
		t.Fatalf("limit=7: %+v %v", p, err)
	}
	if p, err := parse(t, "limit=1000"); err != nil || p.Limit != MaxLimit {
		t.Fatalf("limit=1000: %+v %v", p, err)
	}
	for _, bad := range []string{"limit=0", "limit=-1", "limit=1001", "limit=x", "limit=1.5", "limit="} {
		if _, err := parse(t, bad); !errors.Is(err, ErrLimitInvalid) && bad != "limit=" {
			t.Errorf("%s: %v, want limit_invalid", bad, err)
		}
	}
	// An empty limit is not a limit at all, so it takes the default.
	if p, err := parse(t, "limit="); err != nil || p.Limit != DefaultLimit {
		t.Fatalf("empty limit: %+v %v", p, err)
	}
	if _, err := parse(t, "cursor=not!base64"); !errors.Is(err, ErrCursorInvalid) {
		t.Fatalf("bad cursor: %v", err)
	}
}

func TestNextCursorRoundTrip(t *testing.T) {
	rows := []string{"a", "b", "c", "d"}
	p := Page{Limit: 3}
	page, cursor := NextCursor(rows, p, func(s string) string { return s })
	if len(page) != 3 || cursor == "" {
		t.Fatalf("first page %v cursor %q", page, cursor)
	}
	// The cursor is opaque to the client and decodes to the last key served.
	next, err := parse(t, "cursor="+cursor)
	if err != nil || next.After != "c" {
		t.Fatalf("round trip: %+v %v", next, err)
	}
	// A short page is the last one.
	page, cursor = NextCursor(rows[:2], p, func(s string) string { return s })
	if len(page) != 2 || cursor != "" {
		t.Fatalf("last page %v cursor %q", page, cursor)
	}
	// Exactly a page full is also the last one: the query asks for Rows().
	page, cursor = NextCursor(rows[:3], p, func(s string) string { return s })
	if len(page) != 3 || cursor != "" {
		t.Fatalf("exact page %v cursor %q", page, cursor)
	}
}

// PageOf keeps the total whatever the page, and Info renders it beside the
// cursor, null on the last page.
func TestPageOfKeepsTheTotal(t *testing.T) {
	key := func(s string) string { return s }
	l := PageOf([]string{"a", "b", "c"}, 7, Page{Limit: 2}, key)
	if len(l.Rows) != 2 || l.Next == "" || l.Total != 7 {
		t.Fatalf("first page: %+v", l)
	}
	if info := l.Info(); info.NextCursor == nil || info.TotalCount != 7 {
		t.Fatalf("info: %+v", info)
	}
	last := ListingOf(PageOf([]string{"g"}, 7, Page{Limit: 2}, key), []int{1})
	if last.Rows[0] != 1 || last.Next != "" || last.Info().NextCursor != nil || last.Info().TotalCount != 7 {
		t.Fatalf("last page: %+v", last)
	}
}
