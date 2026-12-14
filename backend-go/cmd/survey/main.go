// Command survey is the family survey backend: serve (default), healthcheck, openapi.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/frankandreas/family-survey/backend-go/internal/api"
	"github.com/frankandreas/family-survey/backend-go/internal/db"
	"github.com/frankandreas/family-survey/backend-go/internal/hub"
)

const addr = ":8000"

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve()
	case "healthcheck":
		err = healthcheck()
	case "openapi":
		err = openapi()
	default:
		err = fmt.Errorf("unknown command %q (serve, healthcheck, openapi)", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "survey:", err)
		os.Exit(1)
	}
}

func serve() error {
	// As the Python backend's database.py: unset means the default, an empty value is taken as it is
	url, ok := os.LookupEnv("DATABASE_URL")
	if !ok {
		url = "sqlite:///./data/survey.db"
	}
	conn, err := db.Open(url)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := db.Setup(conn); err != nil {
		return err
	}
	client := &hub.Client{}
	slog.Info("Family hub", "url", client.HubURL(), "logins", client.PublicURL(), "app_key", client.AppKey())
	srv := &http.Server{
		Addr:              addr,
		Handler:           api.New(api.Deps{DB: conn, Hub: client}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// healthcheck exits 0 when the running server answers /health (for the compose healthcheck).
func healthcheck() error {
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get("http://localhost:8000/health")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health answered %s", resp.Status)
	}
	return nil
}

// openapi prints the API's OpenAPI document (Huma serves it at /openapi.json).
func openapi() error {
	rec := httptest.NewRecorder()
	api.New(api.Deps{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if rec.Code != http.StatusOK {
		return fmt.Errorf("openapi.json answered %d", rec.Code)
	}
	_, err := os.Stdout.Write(rec.Body.Bytes())
	return err
}
