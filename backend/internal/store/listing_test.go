package store

import (
	"strings"
	"testing"
)

// rowsOf reads a page as its rows and total, for tests that ask for no more.
func rowsOf[T any](p Paged[T], err error) ([]T, int, error) { return p.Rows, p.Total, err }

func TestDescendingReversesEveryColumn(t *testing.T) {
	for order, want := range map[string]string{
		"s.key":                "s.key DESC",
		"p.slug, p.id":         "p.slug DESC, p.id DESC",
		"m.created_at,  m.id ": "m.created_at DESC, m.id DESC",
	} {
		if got := descending(order); got != want {
			t.Errorf("descending(%q) = %q, want %q", order, got, want)
		}
	}
}

// The offset is the listing's own count filtered by the complement of the
// cursor, and the row before the previous page is the page's query reversed:
// both are built from the one listing, so neither can drift from the rows.
func TestPositionAndBeforeShareTheListing(t *testing.T) {
	l := newListing("groups g").where("g.name <> " + "$1")
	l.args = append(l.args, "x")
	after := afterOne("g.slug", "m")
	q, args := l.positionSQL(after)
	if want := "SELECT count(*), count(*) FILTER (WHERE (g.slug > $2) IS NOT TRUE) FROM groups g WHERE g.name <> $1"; q != want {
		t.Fatalf("position:\n%s\nwant\n%s", q, want)
	}
	if len(args) != 2 || len(l.args) != 1 {
		t.Fatalf("the cursor bound into the listing itself: %v %v", args, l.args)
	}
	q, args = l.beforeSQL(columns("g.slug"), "g.slug", after, 3)
	if want := "SELECT g.slug FROM groups g WHERE g.name <> $1 AND (g.slug > $2) IS NOT TRUE ORDER BY g.slug DESC LIMIT 1 OFFSET 3"; q != want {
		t.Fatalf("before:\n%s\nwant\n%s", q, want)
	}
	if len(args) != 2 {
		t.Fatalf("before args: %v", args)
	}
	// With no cursor, the count's filter holds nothing and the reversed
	// query counts back from the end.
	if q, _ := l.positionSQL(nil); !strings.Contains(q, "FILTER (WHERE (TRUE) IS NOT TRUE)") {
		t.Fatalf("no cursor: %s", q)
	}
	if q, _ := l.beforeSQL(columns("g.slug"), "g.slug", nil, 0); !strings.HasSuffix(q, "WHERE g.name <> $1 AND TRUE ORDER BY g.slug DESC LIMIT 1 OFFSET 0") {
		t.Fatalf("from the end: %s", q)
	}
}

func TestPageAtAsksForOneMoreAndLooksBackOnePage(t *testing.T) {
	if q := PageAt("k", 5); q.After != "k" || q.Limit != 6 || q.Back != 5 {
		t.Fatalf("PageAt: %+v", q)
	}
}
