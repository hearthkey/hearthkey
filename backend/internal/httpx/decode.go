package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

// MaxBodyBytes bounds a JSON request body. Secret values are at most 64 KiB,
// so one megabyte leaves room for any request this API accepts.
const MaxBodyBytes = 1 << 20

// The ways a request body can be unusable. Each is a 400 the caller reports
// with Fail; the JSON library's own text is wrapped so it can be logged but
// is never returned.
var (
	ErrBodyTooLarge        = apierr.New("body_too_large", "request body exceeds the size limit").With(map[string]any{"max": MaxBodyBytes})
	ErrBodyEmpty           = apierr.New("body_empty", "request body is empty")
	ErrBodyMalformed       = apierr.New("body_malformed", "request body is not valid JSON")
	ErrBodyNotSingleObject = apierr.New("body_not_single_object", "request body must be a single JSON object")
)

// Decode reads one JSON object from the request into v. Unknown fields are
// ignored so clients can send a superset. Any failure is a client error the
// caller should report with Fail at 400.
func Decode(r *http.Request, v any) error {
	body := http.MaxBytesReader(nil, r.Body, MaxBodyBytes)
	dec := json.NewDecoder(body)
	if err := dec.Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		var coded *apierr.Error
		switch {
		case errors.As(err, &maxErr):
			return ErrBodyTooLarge
		case errors.Is(err, io.EOF):
			return ErrBodyEmpty
		// A field that parses itself says what is wrong with it far better
		// than "the body is not valid JSON" can: a permissions document
		// names the rule at fault and why. Its own code is returned as it
		// stands rather than wrapped, so the client reads the real reason.
		case errors.As(err, &coded):
			return coded
		}
		return fmt.Errorf("%w: %v", ErrBodyMalformed, err)
	}
	if dec.More() {
		return ErrBodyNotSingleObject
	}
	return nil
}
