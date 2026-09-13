package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/apierr"
)

var errTest = apierr.New("httpx_test_failure", "a failure for the test")

func TestFailWritesCodeMessageAndParams(t *testing.T) {
	w := httptest.NewRecorder()
	Fail(w, http.StatusBadRequest, fmt.Errorf("context: %w", errTest.With(map[string]any{"max": 7})))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d", w.Code)
	}
	var body ErrorResponse
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "httpx_test_failure" || body.Error.Message != "a failure for the test" || body.Error.Params["max"] != float64(7) {
		t.Fatalf("body %+v", body.Error)
	}
}

// An uncoded error is a bug in the server, not something the client did, and
// its text must not reach the client.
func TestFailHidesAnUncodedError(t *testing.T) {
	w := httptest.NewRecorder()
	Fail(w, http.StatusBadRequest, errors.New("a database password leaked into an error"))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", w.Code)
	}
	raw := w.Body.String()
	if strings.Contains(raw, "database password") || !strings.Contains(raw, `"internal_error"`) {
		t.Fatalf("body %s", raw)
	}
	if strings.Contains(raw, "params") {
		t.Fatalf("empty params were written: %s", raw)
	}
}

func TestDecodeFailures(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       error
	}{
		{"empty", "", ErrBodyEmpty},
		{"malformed", `{"a":`, ErrBodyMalformed},
		{"two objects", `{} {}`, ErrBodyNotSingleObject},
		{"too large", `{"a":"` + strings.Repeat("x", MaxBodyBytes) + `"}`, ErrBodyTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var v map[string]any
			err := Decode(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body)), &v)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
			w := httptest.NewRecorder()
			Fail(w, http.StatusBadRequest, err)
			var body ErrorResponse
			if decErr := json.NewDecoder(w.Body).Decode(&body); decErr != nil {
				t.Fatal(decErr)
			}
			if w.Code != http.StatusBadRequest || body.Error.Message != tc.want.Error() {
				t.Fatalf("status %d body %+v", w.Code, body.Error)
			}
		})
	}
}

// The size limit travels in params so a client can say what it is.
func TestBodyTooLargeCarriesTheLimit(t *testing.T) {
	if ErrBodyTooLarge.Params["max"] != MaxBodyBytes {
		t.Fatalf("params %+v", ErrBodyTooLarge.Params)
	}
}
