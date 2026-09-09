package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// MaxBodyBytes bounds a JSON request body. Secret values are at most 64 KiB,
// so one megabyte leaves room for any request this API accepts.
const MaxBodyBytes = 1 << 20

// Decode reads one JSON object from the request into v. Unknown fields are
// ignored so clients can send a superset. Any failure is a client error the
// caller should report with BadRequest.
func Decode(r *http.Request, v any) error {
	body := http.MaxBytesReader(nil, r.Body, MaxBodyBytes)
	dec := json.NewDecoder(body)
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.As(err, &maxErr):
			return fmt.Errorf("request body exceeds %d bytes", MaxBodyBytes)
		case errors.Is(err, io.EOF):
			return errors.New("request body is empty")
		}
		return fmt.Errorf("malformed JSON: %w", err)
	}
	if dec.More() {
		return errors.New("request body must be a single JSON object")
	}
	return nil
}

// BadRequest writes a 400 with the invalid_request code.
func BadRequest(w http.ResponseWriter, err error) {
	Error(w, http.StatusBadRequest, "invalid_request", err.Error())
}
