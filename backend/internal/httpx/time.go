package httpx

import (
	"fmt"
	"time"
)

// TimeLayout is the wire format for every timestamp the API emits: RFC 3339
// in UTC with exactly three fractional digits, so clients never have to
// handle variable precision.
const TimeLayout = "2006-01-02T15:04:05.000Z07:00"

// Time marshals as TimeLayout. Response types use it instead of time.Time.
type Time time.Time

// NewTime converts a time.Time.
func NewTime(t time.Time) Time { return Time(t.UTC()) }

// NewTimePtr converts an optional time.Time.
func NewTimePtr(t *time.Time) *Time {
	if t == nil {
		return nil
	}
	v := NewTime(*t)
	return &v
}

// Time returns the underlying time.Time.
func (t Time) Time() time.Time { return time.Time(t) }

// MarshalJSON formats with TimeLayout.
func (t Time) MarshalJSON() ([]byte, error) {
	return []byte(`"` + time.Time(t).UTC().Format(TimeLayout) + `"`), nil
}

// UnmarshalJSON accepts any RFC 3339 string.
func (t *Time) UnmarshalJSON(b []byte) error {
	if len(b) < 2 || b[0] != '"' || b[len(b)-1] != '"' {
		return fmt.Errorf("httpx: timestamp must be a JSON string")
	}
	parsed, err := time.Parse(time.RFC3339Nano, string(b[1:len(b)-1]))
	if err != nil {
		return err
	}
	*t = Time(parsed)
	return nil
}
