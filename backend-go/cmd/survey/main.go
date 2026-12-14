// Command survey is the family survey backend: serve (default; --port for another port than 8000, as uvicorn's),
// healthcheck, openapi.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/frankandreas/family-survey/backend-go/internal/api"
	"github.com/frankandreas/family-survey/backend-go/internal/db"
	"github.com/frankandreas/family-survey/backend-go/internal/hub"
	"github.com/frankandreas/family-survey/backend-go/internal/pictures"
)

func main() {
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(os.Args[2:])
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

func serve(args []string) error {
	addr, err := serveAddr(args)
	if err != nil {
		return err
	}
	if err := pictures.Start(); err != nil {
		return err
	}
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

// serveAddr reads serve's options: the port, 8000 unless --port says otherwise (the browser tests run it on another).
func serveAddr(args []string) (string, error) {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	port := flags.Int("port", 8000, "the port to listen on")
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if flags.NArg() > 0 {
		return "", fmt.Errorf("serve takes no arguments, only --port")
	}
	if *port < 1 || *port > 65535 {
		return "", fmt.Errorf("--port %d is no port", *port)
	}
	return fmt.Sprintf(":%d", *port), nil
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

// openapi prints the API's OpenAPI document, with every type of the API.
func openapi() error {
	doc, err := api.Document()
	if err != nil {
		return err
	}
	_, err = fmt.Println(string(doc))
	return err
}
