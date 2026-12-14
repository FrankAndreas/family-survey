// Package apierr answers errors in the API's contract shape (backend/app/errors.py detail): {"detail": "<code>"},
// or {"detail": {"code": "<code>", <params>}} when the text needs values.
package apierr

import (
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// Error is an error answer. Returned from a Huma handler it is written as it is (huma.StatusError), with Headers
// (huma.HeadersError).
type Error struct {
	Status  int         `json:"-"`
	Detail  any         `json:"detail"`
	Headers http.Header `json:"-"`
}

func (e *Error) Error() string {
	if code, ok := e.Detail.(string); ok {
		return code
	}
	return e.Detail.(map[string]any)["code"].(string)
}

func (e *Error) GetStatus() int          { return e.Status }
func (e *Error) GetHeaders() http.Header { return e.Headers }

// New is the error `code` with HTTP status `status`; params (may be nil) are the values the text needs.
func New(status int, code string, params map[string]any) error {
	if len(params) == 0 {
		return &Error{Status: status, Detail: code}
	}
	detail := map[string]any{"code": code}
	for k, v := range params {
		detail[k] = v
	}
	return &Error{Status: status, Detail: detail}
}

// Write answers err where no handler returns it (a middleware): an *Error as it is, anything else as Huma's 500
// (without the error's text: the caller logs it).
func Write(api huma.API, ctx huma.Context, err error) {
	var e *Error
	if !errors.As(err, &e) {
		_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "unexpected error occurred")
		return
	}
	for name, values := range e.Headers {
		for _, v := range values {
			ctx.AppendHeader(name, v)
		}
	}
	ctx.SetHeader("Content-Type", "application/json")
	ctx.SetStatus(e.Status)
	_ = api.Marshal(ctx.BodyWriter(), "application/json", e)
}
