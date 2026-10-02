package api

import "encoding/json"

// Nullable is a request field that a partial update reads three ways: absent
// (Set is false, leave it alone), null (Set and a nil Value, which resets it)
// and a value. A pointer alone cannot tell the first two apart, and for a
// setting whose null means "the default" or "none" the difference is the
// request.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON is called only for a field the body names, null included.
func (n *Nullable[T]) UnmarshalJSON(b []byte) error {
	n.Set = true
	if string(b) == "null" {
		n.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}
