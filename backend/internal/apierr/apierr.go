// Package apierr defines the coded errors the API answers with. It knows
// nothing about HTTP: the status stays with the handler, so domain packages
// can name a failure without depending on net/http.
package apierr

import (
	"maps"
	"slices"
)

// Error is a failure a client may act on, and the only error type whose text
// leaves the server. Code names the exact failure and is stable forever;
// the message is a fixed English sentence for developers and logs with no
// user data in it; Params carries the scalars a translated sentence needs.
type Error struct {
	Code   string
	Params map[string]any
	text   string
}

// registry holds every code defined with New, so a duplicate is caught at
// init and the documented table can be checked against it.
var registry = map[string]*Error{}

// New defines a code and its message, and returns the sentinel for it. It
// panics on a duplicate code, so it belongs in a package-level variable and
// nowhere else.
func New(code, text string) *Error {
	if _, dup := registry[code]; dup {
		panic("apierr: duplicate code " + code)
	}
	e := &Error{Code: code, text: text}
	registry[code] = e
	return e
}

// With returns a copy of e carrying params. The receiver is unchanged, so a
// sentinel stays comparable and errors.Is still matches copies of it.
func (e *Error) With(params map[string]any) *Error {
	c := *e
	c.Params = maps.Clone(params)
	return &c
}

func (e *Error) Error() string { return e.text }

// Is reports whether target names the same failure, which makes a copy from
// With match the sentinel it was made from.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// Codes returns every registered code in sorted order. Only the packages
// linked into the binary have registered theirs.
func Codes() []string {
	return slices.Sorted(maps.Keys(registry))
}
