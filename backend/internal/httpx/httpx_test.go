package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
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

// selfParsing is a field that judges its own JSON and answers a coded error,
// as a permissions document does.
type selfParsing struct{ ok bool }

func (s *selfParsing) UnmarshalJSON(b []byte) error {
	if string(b) != `"fine"` {
		return errTest.With(map[string]any{"index": 2})
	}
	s.ok = true
	return nil
}

// A field that parses itself keeps its own code: wrapping it in
// body_malformed would throw away the only useful thing in the answer.
func TestDecodeKeepsAFieldsOwnCode(t *testing.T) {
	var v struct {
		Field selfParsing `json:"field"`
	}
	err := Decode(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"field": "nope"}`)), &v)
	var coded *apierr.Error
	if !errors.As(err, &coded) || coded.Code != "httpx_test_failure" || coded.Params["index"] != 2 {
		t.Fatalf("err %v", err)
	}
	if errors.Is(err, ErrBodyMalformed) {
		t.Fatalf("the field's error was wrapped: %v", err)
	}
	// A body that is not JSON at all is still body_malformed.
	if err := Decode(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"field":`)), &v); !errors.Is(err, ErrBodyMalformed) {
		t.Fatalf("malformed: %v", err)
	}
	if err := Decode(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"field": "fine"}`)), &v); err != nil || !v.Field.ok {
		t.Fatalf("good body: %v %+v", err, v)
	}
}

// The size limit travels in params so a client can say what it is.
func TestBodyTooLargeCarriesTheLimit(t *testing.T) {
	if ErrBodyTooLarge.Params["max"] != MaxBodyBytes {
		t.Fatalf("params %+v", ErrBodyTooLarge.Params)
	}
}
