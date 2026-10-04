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

	"github.com/hearthkey/hearthkey/backend/internal/model"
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

// temporaryWindow folds the five temporary columns a grant is stored with into
// one window, nil for a grant that does not expire. The schema's CHECK keeps
// the four fields set on every temporary row, and every write clears them on
// one that is not, so the flag alone says whether there is a window.
func temporaryWindow(temporary bool, mode, rng *string, start, end *time.Time) *model.TemporaryWindow {
	if !temporary {
		return nil
	}
	w := &model.TemporaryWindow{Mode: deref(mode), Range: deref(rng)}
	if start != nil {
		w.Start = *start
	}
	if end != nil {
		w.End = *end
	}
	return w
}

// windowColumns is the other direction: the four columns a write stores for a
// window, all nil for none.
func windowColumns(w *model.TemporaryWindow) (mode, rng *string, start, end *time.Time) {
	if w == nil {
		return nil, nil, nil, nil
	}
	return &w.Mode, &w.Range, &w.Start, &w.End
}

// scanAs reads a row into the store's own flat shape R and hands back the
// domain type conv makes of it, for the tables whose columns are not the
// domain type's fields one for one: a grant's five temporary columns are one
// window.
func scanAs[R, T any](conv func(R) T) pgx.RowToFunc[T] {
	return func(row pgx.CollectableRow) (T, error) {
		r, err := pgx.RowToStructByName[R](row)
		if err != nil {
			var zero T
			return zero, err
		}
		return conv(r), nil
	}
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
