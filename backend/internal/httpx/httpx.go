// Package httpx has small helpers for JSON responses shared by all handlers.
package httpx

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
)

// ErrInternal is the answer to anything the server did not expect. The
// detail is logged by the caller, never returned.
var ErrInternal = apierr.New("internal_error", "internal server error")

// ErrorResponse is the envelope for every non-2xx JSON response.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

// ErrorBody carries a stable machine-readable code, a fixed English message
// and, where a translated message needs them, the scalars behind it.
type ErrorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Params  map[string]any `json:"params,omitempty"`
}

// JSON writes v as a JSON body with the given status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Fail writes the JSON error envelope for err at the given status. An
// uncoded error is a bug in the server rather than something the client did,
// so it becomes a 500 with the internal_error code and its detail never
// leaves the process; the caller logs it.
func Fail(w http.ResponseWriter, status int, err error) {
	var coded *apierr.Error
	if !errors.As(err, &coded) {
		coded, status = ErrInternal, http.StatusInternalServerError
	}
	JSON(w, status, ErrorResponse{Error: ErrorBody{Code: coded.Code, Message: coded.Error(), Params: coded.Params}})
}
