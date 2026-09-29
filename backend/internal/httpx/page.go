package httpx

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// Paging bounds. A list route returns DefaultLimit rows unless the caller
// asks for more, and never more than MaxLimit in one response.
const (
	DefaultLimit = 100
	MaxLimit     = 1000
)

var (
	// ErrLimitInvalid is returned for a limit that is not a whole number
	// between 1 and MaxLimit.
	ErrLimitInvalid = apierr.New("limit_invalid", fmt.Sprintf("limit must be a whole number between 1 and %d", MaxLimit)).
			With(map[string]any{"max": MaxLimit})
	// ErrCursorInvalid is returned for a cursor the server did not issue.
	ErrCursorInvalid = apierr.New("cursor_invalid", "the cursor is not one this server issued")
)

// StartCursor is the cursor that means "from the start": the prevCursor of
// the second page, whose previous page is the first. ParsePage reads it as no
// cursor at all, so every listing serves it its first page. It is not
// base64 (five characters decode to nothing), so no sort key can collide
// with it.
const StartCursor = "start"

// Page is a resolved ?limit= and ?cursor= pair. After is the sort key the
// next page starts strictly after, empty on the first page; a store query
// asks for Limit+1 rows so Next can tell whether another page exists.
type Page struct {
	Limit int
	After string
}

// Rows is how many rows the query should ask for: one more than the page, so
// the presence of an extra row is the answer to "is there a next page".
func (p Page) Rows() int { return p.Limit + 1 }

// ParsePage reads limit and cursor from the query string. A missing limit is
// DefaultLimit; anything unparseable, below 1 or above MaxLimit is
// limit_invalid, and a cursor this server did not issue is cursor_invalid.
func ParsePage(r *http.Request) (Page, error) {
	p := Page{Limit: DefaultLimit}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > MaxLimit {
			return Page{}, ErrLimitInvalid
		}
		p.Limit = n
	}
	if raw := r.URL.Query().Get("cursor"); raw != "" && raw != StartCursor {
		after, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return Page{}, ErrCursorInvalid
		}
		p.After = string(after)
	}
	return p, nil
}

// Cursor renders a next-page cursor for a response: the opaque string, or
// null when the page served was the last one.
func Cursor(next string) *string {
	if next == "" {
		return nil
	}
	return &next
}

// NextCursor trims rows to the page size and returns the cursor for the page
// after it, empty when rows is the last page. key names the sort key of a
// row, which is what the next query continues strictly after; it must be the
// column the query ordered by, or the paging will skip or repeat rows.
func NextCursor[T any](rows []T, p Page, key func(T) string) ([]T, string) {
	if len(rows) <= p.Limit {
		return rows, ""
	}
	rows = rows[:p.Limit]
	return rows, base64.RawURLEncoding.EncodeToString([]byte(key(rows[len(rows)-1])))
}

// PrevCursor is the cursor for the page before one that starts offset rows
// into its listing: none on the first page (offset 0), StartCursor when the
// previous page is the first (offset at most p.Limit), and otherwise the sort
// key of before, the row that page follows, which is the one p.Limit+1 rows
// back from the cursor. A before of nil past the first page, which only a
// listing that shrank between two queries answers, falls back to the start.
func PrevCursor[T any](offset int, before *T, p Page, key func(T) string) string {
	switch {
	case offset <= 0:
		return ""
	case offset <= p.Limit || before == nil:
		return StartCursor
	}
	return base64.RawURLEncoding.EncodeToString([]byte(key(*before)))
}

// Listing is one page of a list route as a service hands it to a handler: the
// rows, the cursor for the page after them ("" on the last page), Total, how
// many rows the listing holds across every page with the same filters and
// the same narrowing by what the caller may read, whatever the page was,
// Offset, how many of those come before this page's first row, and Prev, the
// cursor for the page before it ("" on the first page).
type Listing[T any] struct {
	Rows   []T
	Next   string
	Total  int
	Offset int
	Prev   string
}

// PageOf is NextCursor and PrevCursor for a store query that also counted the
// listing and found where the cursor sits in it: it trims rows fetched with
// Page.Rows() to the page and keeps total and offset beside them. before is
// the row the previous page follows, as PrevCursor takes it.
func PageOf[T any](rows []T, total, offset int, before *T, p Page, key func(T) string) Listing[T] {
	rows, next := NextCursor(rows, p, key)
	return Listing[T]{Rows: rows, Next: next, Total: total, Offset: offset, Prev: PrevCursor(offset, before, p, key)}
}

// Info is the part of the response every list route shares.
func (l Listing[T]) Info() PageInfo {
	return PageInfo{NextCursor: Cursor(l.Next), PrevCursor: Cursor(l.Prev), TotalCount: l.Total, Offset: l.Offset}
}

// ListingOf carries a listing's cursors, total and offset over to rows of
// another type, for a service that decorates the rows the store returned.
func ListingOf[T, U any](l Listing[U], rows []T) Listing[T] {
	return Listing[T]{Rows: rows, Next: l.Next, Total: l.Total, Offset: l.Offset, Prev: l.Prev}
}

// PageInfo is embedded in every list response beside its rows:
// {"<plural>": [...], "nextCursor": "…" | null, "prevCursor": "…" | null,
// "totalCount": n, "offset": n}. offset is how many rows of the same listing
// come before this page's first one, so a client shows the page as rows
// offset+1 to offset+len(rows) of totalCount.
type PageInfo struct {
	NextCursor *string `json:"nextCursor"`
	PrevCursor *string `json:"prevCursor"`
	TotalCount int     `json:"totalCount"`
	Offset     int     `json:"offset"`
}
