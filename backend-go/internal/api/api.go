// Package api builds the HTTP handler: the routes of the Python backend, served with Huma on net/http.
package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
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
	// A plain object, as FastAPI documents it (no schema of its own)
	Body map[string]string
}

// loggedIn registers an operation behind the hub login (and the change header of a cookie login). Every /api route
// but /api/config goes through it: login_routes_test.go fails for one that doesn't.
func loggedIn[I, O any](s *server, op huma.Operation, handler func(context.Context, *I) (*O, error)) {
	op.Middlewares = append(op.Middlewares, s.Auth.Middleware(s.api))
	huma.Register(s.api, op, handler)
}

type requestKey struct{}

// request is the HTTP request of a handler's context (every operation has it, see New).
func request(ctx context.Context) *http.Request { return ctx.Value(requestKey{}).(*http.Request) }

// New returns the API handler. With CORS_ORIGINS set (a comma-separated list) the browser tests' frontend, on a port
// of its own, may call it; in Docker nginx serves both and it is unset.
func New(deps Deps) http.Handler {
	_, mux := newServer(deps)
	if origins := config.Env("CORS_ORIGINS", ""); origins != "" {
		// Split as Python does: the entries are not stripped
		return cors(mux, strings.Split(origins, ","))
	}
	return mux
}

// Document is the API's OpenAPI document, as JSON, with every type the API describes. Huma leaves out a type no
// route uses (served at /openapi.json too), and the routes of the later tasks are not all here yet: scripts/
// compare-api-types.sh needs them all, so each is referenced from an extension of the document.
func Document() ([]byte, error) {
	s, _ := newServer(Deps{})
	doc := s.api.OpenAPI()
	var refs []any
	for _, name := range slices.Sorted(maps.Keys(doc.Components.Schemas.Map())) {
		refs = append(refs, map[string]string{"$ref": "#/components/schemas/" + name})
	}
	doc.Extensions = map[string]any{"x-all-types": refs}
	return json.MarshalIndent(doc, "", "  ")
}

func newServer(deps Deps) (*server, *http.ServeMux) {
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
	registerSchemas(s.api.OpenAPI().Components.Schemas)
	s.api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		r, _ := humago.Unwrap(ctx)
		next(huma.WithValue(ctx, requestKey{}, r))
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "health",
		Method:      http.MethodGet,
		Path:        "/health",
	}, func(ctx context.Context, _ *struct{}) (*healthOutput, error) {
		return &healthOutput{Body: map[string]string{"status": "ok"}}, nil
	})
	s.registerUsers()
	s.registerSurveySchema()
	allowUnknownProperties(s.api.OpenAPI().Components.Schemas)
	return s, mux
}

// allowUnknownProperties makes the request bodies take properties they don't know and ignore them, as Pydantic does
// (Huma refuses them with "additionalProperties": false). Dropping the keyword, not setting it to true, keeps the
// document as FastAPI's: no "additionalProperties" on the types. Called when every route is registered.
func allowUnknownProperties(r huma.Registry) {
	for _, schema := range r.Map() {
		if allowed, ok := schema.AdditionalProperties.(bool); ok && !allowed {
			schema.AdditionalProperties = nil
		}
	}
}
