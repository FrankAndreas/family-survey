package api

// Who is logged in, and the surveys' people (port of backend/app/users_api.py). They come from the family hub:
// login, name, role and language are managed there; the surveys only read them.

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/auth"
	"github.com/frankandreas/family-survey/backend-go/internal/config"
	"github.com/frankandreas/family-survey/backend-go/internal/db/q"
	"github.com/frankandreas/family-survey/backend-go/internal/hub"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

// PictureLimits are the picture surveys' limits: the page checks with these, never its own copy.
type PictureLimits struct {
	MaxQuestion    int `json:"max_question"`
	MaxLabel       int `json:"max_label"`
	MaxCategory    int `json:"max_category"`
	MaxPairs       int `json:"max_pairs"`
	MaxUploadBytes int `json:"max_upload_bytes"`
}

type ConfigOut struct {
	HubPublicURL    string        `json:"hub_public_url"`
	LogoutURL       string        `json:"logout_url"`
	DefaultLanguage string        `json:"default_language" enum:"de,en"`
	PictureLimits   PictureLimits `json:"picture_limits"`
}

type MeOut struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role" enum:"PARENT,CHILD"`
	// The language the person sees: their own choice in the hub, or the default language
	Language string `json:"language" enum:"de,en"`
	// The person's look from the family hub (family-hub-theme); the page shows the default for one it doesn't know
	Theme string `json:"theme"`
	// The person's colour from the hub (#rrggbb), null: none chosen
	Color *string `json:"color" nullable:"true"`
	// Through the Cloudflare tunnel; the page can hide things for it
	Outside bool `json:"outside"`
}

// PersonOut is what anyone may know of a person: never e-mail, role, theme or language (those are only in MeOut,
// for oneself).
type PersonOut struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// The person's colour from the hub (#rrggbb), null: none chosen
	Color *string `json:"color" nullable:"true"`
}

func color(u q.User) *string {
	if !u.Color.Valid {
		return nil
	}
	return &u.Color.String
}

func (s *server) registerUsers() {
	loggedIn := huma.Middlewares{s.Auth.Middleware(s.api)}

	huma.Register(s.api, huma.Operation{
		OperationID: "public_config", Method: http.MethodGet, Path: "/api/config", Tags: []string{"users"},
		Summary: "Public Config",
		Description: `What the pages need before anyone is logged in (e.g. "no access"): where the hub is (to log in), ` +
			`where logging out goes (at home the hub's logout page, which ends the login for every app; from outside ` +
			`Cloudflare Access's) and the language for browsers that speak neither German nor English.`,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body ConfigOut }, error) {
		publicURL := s.Hub.PublicURL()
		logout := publicURL + "/logout"
		if auth.IsOutside(request(ctx)) {
			logout = "/cdn-cgi/access/logout"
		}
		return &struct{ Body ConfigOut }{ConfigOut{
			HubPublicURL:    publicURL,
			LogoutURL:       logout,
			DefaultLanguage: config.DefaultLanguage(),
			PictureLimits: PictureLimits{
				MaxQuestion: limits.MaxQuestion, MaxLabel: limits.MaxLabel, MaxCategory: limits.MaxCategory,
				MaxPairs: limits.MaxPairs, MaxUploadBytes: limits.MaxUploadBytes,
			},
		}}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "me", Method: http.MethodGet, Path: "/api/me", Tags: []string{"users"}, Summary: "Me",
		Middlewares: loggedIn,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body MeOut }, error) {
		viewer := auth.ViewerFrom(ctx)
		out := MeOut{
			ID: viewer.ID, Name: viewer.Name, Role: viewer.Role, Language: viewer.Language.String,
			Theme: viewer.Theme.String, Color: color(viewer.User), Outside: viewer.Outside,
		}
		if out.Language == "" {
			out.Language = config.DefaultLanguage()
		}
		if out.Theme == "" {
			out.Theme = "aurora"
		}
		return &struct{ Body MeOut }{out}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list_users", Method: http.MethodGet, Path: "/api/users", Tags: []string{"users"},
		Summary: "List Users",
		Description: "The people the hub lists for the surveys, for the person picker: the hub's current state, not " +
			"the one of up to a minute ago.",
		Middlewares: loggedIn,
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body []PersonOut }, error) {
		if login, _ := auth.RequestLogin(request(ctx)); login != nil {
			if _, err := s.Auth.People.Refresh(ctx, *login, true); errors.Is(err, hub.ErrUnavailable) {
				return nil, apierr.New(http.StatusServiceUnavailable, "hub_unavailable", nil)
			} else if err != nil {
				return nil, err
			}
		}
		active, err := q.New(s.DB).ActiveUsers(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]PersonOut, 0, len(active))
		for _, u := range active {
			out = append(out, PersonOut{ID: u.ID, Name: u.Name, Color: color(u)})
		}
		return &struct{ Body []PersonOut }{out}, nil
	})
}
