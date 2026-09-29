package model

import (
	"strconv"
	"strings"
	"time"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// A grant — a role assignment, a privilege, an instance privilege — can be
// temporary: it carries a flag, the mode, the range it was written as, and the
// window the server derived from that range. Only one mode exists, and the
// range is what a client sends; the window is never sent, so nobody can grant
// themselves a start time in the past or an end time in the far future by
// writing one.

// TemporaryModeRelative is the only temporary mode: the window runs from the
// moment the grant is made for the length the range names.
const TemporaryModeRelative = "relative"

// MaxTemporaryRange bounds a temporary grant. Beyond a year a grant is not
// temporary in any useful sense, and the bound keeps the arithmetic below from
// overflowing.
const MaxTemporaryRange = 365 * 24 * time.Hour

// ErrTemporaryRangeInvalid answers a range outside the grammar.
var ErrTemporaryRangeInvalid = apierr.New("temporary_range_invalid",
	"a temporary range is a whole number followed by s, m, h, d or w, such as 4h or 7d")

// temporaryUnits are the suffixes a range may use, the ones Infisical's
// documents are written with.
var temporaryUnits = map[byte]time.Duration{
	's': time.Second,
	'm': time.Minute,
	'h': time.Hour,
	'd': 24 * time.Hour,
	'w': 7 * 24 * time.Hour,
}

// ParseTemporaryRange reads how long a temporary grant lasts from the way it
// is written: a whole number of seconds, minutes, hours, days or weeks, such
// as "4h" or "7d". The result is positive and at most MaxTemporaryRange.
func ParseTemporaryRange(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if len(s) < 2 {
		return 0, ErrTemporaryRangeInvalid
	}
	unit, ok := temporaryUnits[s[len(s)-1]]
	if !ok {
		return 0, ErrTemporaryRangeInvalid
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n < 1 || time.Duration(n) > MaxTemporaryRange/unit {
		return 0, ErrTemporaryRangeInvalid
	}
	return time.Duration(n) * unit, nil
}

// TemporaryWindow is what a temporary grant carries: the mode, the range it
// was written as, and the window the server derived from it. It is the one
// shape of the five temporary fields everywhere a grant is read or written; a
// grant that does not expire has none, which is a nil *TemporaryWindow, and
// the flag the schema stores beside the fields is whether there is one.
type TemporaryWindow struct {
	Mode  string
	Range string
	Start time.Time
	End   time.Time
}

// Expired reports whether the window has closed at at: a grant with no window
// never expires, and one whose end is at or before at has. The moment is
// passed in rather than read here so that one request judges every grant
// against one clock, the service's.
func (w *TemporaryWindow) Expired(at time.Time) bool {
	return w != nil && !w.End.After(at)
}
