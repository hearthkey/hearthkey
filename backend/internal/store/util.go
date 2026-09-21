package store

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// sortedKeys is the keys of a map in order, so that a row built from one comes
// out the same way every time.
func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

func itoa(n int) string { return strconv.Itoa(n) }

func join(parts []string, sep string) string { return strings.Join(parts, sep) }

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// timeCursorKey is the sort key of a listing ordered by when a row was made:
// the moment and the id, because rows made in the same instant are ordinary
// and the id is what makes the listing advance past them.
func timeCursorKey(at time.Time, id uuid.UUID) string {
	return at.UTC().Format(time.RFC3339Nano) + "\x1f" + id.String()
}

// splitTimeCursor reads a key made by timeCursorKey. Anything else resumes at
// the start of the listing rather than failing: a cursor is opaque and grants
// nothing of its own.
func splitTimeCursor(after string) (time.Time, uuid.UUID) {
	stamp, rest, _ := strings.Cut(after, "\x1f")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return time.Time{}, uuid.Nil
	}
	id, err := uuid.Parse(rest)
	if err != nil {
		return at, uuid.Nil
	}
	return at, id
}
