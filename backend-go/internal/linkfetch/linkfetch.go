// Package linkfetch fetches the bytes behind a link for POST /api/pictures/from-link (port of
// backend/app/linkfetch.py): public addresses only. Not there yet: every link fails until it is.
package linkfetch

import (
	"context"
	"net/http"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
)

// Fetch is the bytes behind the link. Refused (400): link_failed for now.
func Fetch(ctx context.Context, url string) ([]byte, error) {
	return nil, apierr.New(http.StatusBadRequest, "link_failed", nil)
}
