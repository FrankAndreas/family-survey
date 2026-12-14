// Package api builds the HTTP handler: the routes of the Python backend, served with Huma on net/http.
package api

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/frankandreas/family-survey/backend-go/internal/auth"
	"github.com/frankandreas/family-survey/backend-go/internal/config"
	"github.com/frankandreas/family-survey/backend-go/internal/hub"
)

// Deps is what the handlers need; later tasks add the clock.
type Deps struct {
	DB  *sql.DB
	Hub *hub.Client
	// Auth resolves the logins and owns the people refresh (nil: a new one for DB and Hub).
	Auth *auth.Auth
}

type server struct {
	Deps
	api huma.API
}

type healthOutput struct {
	Body struct {
		Status string `json:"status" example:"ok"`
	}
}

type requestKey struct{}

// request is the HTTP request of a handler's context (every operation has it, see New).
func request(ctx context.Context) *http.Request { return ctx.Value(requestKey{}).(*http.Request) }

// New returns the API handler. With CORS_ORIGINS set (a comma-separated list) the browser tests' frontend, on a port
// of its own, may call it; in Docker nginx serves both and it is unset.
func New(deps Deps) http.Handler {
	if deps.Hub == nil {
		deps.Hub = &hub.Client{}
	}
	if deps.Auth == nil {
		deps.Auth = auth.New(deps.DB, deps.Hub, nil)
	}
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig("Family Survey API", "0.1.0")
	// No "$schema" property in response bodies: the Python API answers the plain JSON
	cfg.CreateHooks = nil
	s := &server{Deps: deps, api: humago.New(mux, cfg)}
	s.api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		r, _ := humago.Unwrap(ctx)
		next(huma.WithValue(ctx, requestKey{}, r))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "health",
		Method:      http.MethodGet,
		Path:        "/health",
	}, func(ctx context.Context, _ *struct{}) (*healthOutput, error) {
		out := &healthOutput{}
		out.Body.Status = "ok"
		return out, nil
	})
	s.registerUsers()

	if origins := config.Env("CORS_ORIGINS", ""); origins != "" {
		// Split as Python does: the entries are not stripped
		return cors(mux, strings.Split(origins, ","))
	}
	return mux
}
