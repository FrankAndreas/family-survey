package api_test

import (
	"os"
	"testing"

	"github.com/frankandreas/family-survey/backend-go/internal/pictures"
)

// TestMain starts libvips once, as the server does, for the uploads of the tests.
func TestMain(m *testing.M) {
	if err := pictures.Start(); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}
