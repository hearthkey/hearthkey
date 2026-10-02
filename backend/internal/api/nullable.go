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

// IsZero is what omitzero asks: a field a request leaves alone is left out
// when a client in Go writes one, so it is not read back as a null.
func (n Nullable[T]) IsZero() bool { return !n.Set }

// MarshalJSON writes the value, or null: what a client in Go sends.
func (n Nullable[T]) MarshalJSON() ([]byte, error) { return json.Marshal(n.Value) }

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

// OptionalNullable is a response field that is a value, null, or absent
// altogether: instanceRole on /auth/me, which a user always carries (null
// when they hold none) and an identity never does. Present false leaves it
// out of the object (omitzero); otherwise it is the value or null.
type OptionalNullable[T any] struct {
	Present bool
	Value   *T
}

// IsZero is what omitzero asks: an absent field is left out.
func (o OptionalNullable[T]) IsZero() bool { return !o.Present }

// MarshalJSON writes the value, or null.
func (o OptionalNullable[T]) MarshalJSON() ([]byte, error) { return json.Marshal(o.Value) }

// UnmarshalJSON reads a field the object names: the value, or null.
func (o *OptionalNullable[T]) UnmarshalJSON(b []byte) error {
	o.Present = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}
