// Package api builds the HTTP handler: the routes of the Python backend, served with Huma on net/http.
package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

// Deps is what the handlers need; later tasks add the database, the hub client and the clock.
type Deps struct{}

type healthOutput struct {
	Body struct {
		Status string `json:"status" example:"ok"`
	}
}

// New returns the API handler.
func New(deps Deps) http.Handler {
	mux := http.NewServeMux()
	config := huma.DefaultConfig("Family Survey API", "0.1.0")
	// No "$schema" property in response bodies: the Python API answers the plain JSON
	config.CreateHooks = nil
	api := humago.New(mux, config)

	huma.Register(api, huma.Operation{
		OperationID: "health",
		Method:      http.MethodGet,
		Path:        "/health",
	}, func(ctx context.Context, _ *struct{}) (*healthOutput, error) {
		out := &healthOutput{}
		out.Body.Status = "ok"
		return out, nil
	})

	return mux
}
