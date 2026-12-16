package pictures

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/frankandreas/family-hub/go/pictures"

	"github.com/frankandreas/family-survey/backend/internal/apierr"
	"github.com/frankandreas/family-survey/backend/internal/limits"
)

// options are what an upload may be, and how it is stored. WebP keeps transparency.
var options = pictures.Options{
	Formats:   []pictures.Format{pictures.JPEG, pictures.PNG, pictures.WebP, pictures.GIF, pictures.HEIC},
	MaxPixels: 89478485, // Pillow's Image.MAX_IMAGE_PIXELS, its guard against decompression bombs
	Edge:      limits.PictureEdge, ThumbEdge: limits.ThumbEdge,
	Output:  pictures.OutputWebP,
	Quality: 82, ThumbQuality: 82,
}

// Start readies the picture processing (the server and the tests call it before the first picture).
func Start() error { return pictures.Start() }

// Processed is the picture as stored.
type Processed struct {
	Content, Thumb []byte
	Width, Height  int
	// SHA256 is the hash of Content (hex): the same picture added again is found by it
	SHA256 string
}

// Process is the picture as stored: upright by its orientation, at most limits.PictureEdge on the long side, WebP
// without metadata, with a thumbnail. Animated pictures keep their first frame. Too many bytes: 413. Not a picture of
// the formats asked for, a truncated one, or one far too large in pixels to open safely: unreadable (422).
func Process(ctx context.Context, data []byte) (Processed, error) {
	if len(data) > limits.MaxUploadBytes {
		return Processed{}, apierr.New(http.StatusRequestEntityTooLarge, "picture_too_big", map[string]any{"max": limits.MaxUploadBytes})
	}
	p, err := pictures.Process(ctx, data, options)
	if errors.Is(err, pictures.ErrUnreadable) {
		return Processed{}, apierr.New(http.StatusUnprocessableEntity, "picture_unreadable", nil)
	}
	if err != nil {
		return Processed{}, err
	}
	sum := sha256.Sum256(p.Content)
	return Processed{
		Content: p.Content, Thumb: p.Thumb, Width: p.Width, Height: p.Height, SHA256: hex.EncodeToString(sum[:]),
	}, nil
}
