package pictures

// Turning an upload into the stored picture with libvips (pictures.py process). govips starts libvips; the few calls
// here go to libvips directly, because govips can't ask a loader to refuse only truncated files (fail_on=truncated):
// its one switch refuses any warning, which Pillow ignores (a JPEG with a few stray bytes still opens there).

/*
#cgo pkg-config: vips
#include <malloc.h>
#include <stdlib.h>
#include <vips/vips.h>

// The header only: libvips decodes no pixels until they are asked for.
static VipsImage *sp_header(const void *buf, size_t len) {
	return vips_image_new_from_buffer(buf, len, "", NULL);
}

static const char *sp_string(VipsImage *im, const char *name) {
	const char *out = NULL;
	if (vips_image_get_typeof(im, name) == 0 || vips_image_get_string(im, name, &out))
		return "";
	return out;
}

static const char *sp_loader(VipsImage *im) { return sp_string(im, "vips-loader"); }
static const char *sp_heif_compression(VipsImage *im) { return sp_string(im, "heif-compression"); }

// Upright by the orientation, at most edge × edge, never larger; the first frame or page. Only a truncated file
// fails (Pillow's "image file is truncated"); warnings Pillow ignores are ignored here too.
static int sp_thumbnail(const void *buf, size_t len, int edge, VipsImage **out) {
	return vips_thumbnail_buffer((void *)buf, len, out, edge, "height", edge, "size", VIPS_SIZE_DOWN,
		"option_string", "fail_on=truncated", NULL);
}

static int sp_shrink(VipsImage *in, int edge, VipsImage **out) {
	return vips_thumbnail_image(in, out, edge, "height", edge, "size", VIPS_SIZE_DOWN, NULL);
}

// WebP without any of the original's metadata (location, camera, profile).
static int sp_webp(VipsImage *in, int quality, void **buf, size_t *len) {
	return vips_webpsave_buffer(in, buf, len, "Q", quality, "keep", VIPS_FOREIGN_KEEP_NONE, NULL);
}
*/
import "C"

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"sync"
	"unsafe"

	"github.com/davidbyttow/govips/v2/vips"

	"github.com/frankandreas/family-survey/backend-go/internal/apierr"
	"github.com/frankandreas/family-survey/backend-go/internal/limits"
)

const (
	// webpQuality is pictures.py's WEBP_QUALITY.
	webpQuality = 82
	// maxPixels is Pillow's Image.MAX_IMAGE_PIXELS, its guard against decompression bombs, which pictures.py keeps.
	maxPixels = 89478485
)

// loaders are what an upload may be (pictures.py FORMATS: JPEG, PNG, WEBP, GIF, HEIF), as libvips names their
// loaders. Anything else (a PDF, an SVG, a BMP, a web page) is unreadable, whatever else libvips could open.
var loaders = []string{"jpegload_buffer", "pngload_buffer", "webpload_buffer", "gifload_buffer", "heifload_buffer"}

var startOnce = sync.OnceValue(func() error {
	// Quiet: libvips' warnings would only repeat what the answer says, and nothing of a picture goes to the log
	vips.LoggingSettings(func(string, vips.LogLevel, string) {}, vips.LogLevelError)
	return vips.Startup(&vips.Config{ConcurrencyLevel: 1, MaxCacheFiles: 0, MaxCacheMem: 0, MaxCacheSize: 0})
})

// Start starts libvips once: one thread per operation and no operation cache, so memory stays low (the server and
// the tests call it before the first picture).
func Start() error { return startOnce() }

// Processed is the picture as stored.
type Processed struct {
	Content, Thumb []byte
	Width, Height  int
	// SHA256 is the hash of Content (hex): the same picture added again is found by it
	SHA256 string
}

func unreadable() error { return apierr.New(http.StatusUnprocessableEntity, "picture_unreadable", nil) }

// Process is the picture as stored: upright by its orientation, at most limits.PictureEdge on the long side, WebP
// without metadata, with a thumbnail. Animated pictures keep their first frame. Not a picture of the formats asked
// for, a truncated one, or one far too large in pixels to open safely: unreadable (422).
//
// One picture is processed at a time (the others wait their turn, or leave when their request is cancelled): its C
// copy and its decode are outside GOMEMLIMIT, and a full decode can take some hundred MB.
func Process(ctx context.Context, data []byte) (Processed, error) {
	if len(data) > limits.MaxUploadBytes {
		return Processed{}, apierr.New(http.StatusRequestEntityTooLarge, "picture_too_big", map[string]any{"max": limits.MaxUploadBytes})
	}
	if len(data) == 0 {
		return Processed{}, unreadable()
	}
	if err := ctx.Err(); err != nil {
		return Processed{}, err
	}
	select {
	case slot <- struct{}{}:
	case <-ctx.Done():
		return Processed{}, ctx.Err()
	}
	defer func() { <-slot }()
	// Deferred after the slot's release, so it runs first: still inside the slot, after process unref'd its images
	defer release()
	if whileProcessing != nil {
		whileProcessing()
	}
	return process(data)
}

// slot is held while a picture is processed.
var slot = make(chan struct{}, 1)

// whileProcessing: the tests' look inside the slot.
var whileProcessing func()

// release gives the C heap libvips freed back to the system after each picture: glibc keeps freed memory of a
// decode (some ten MB) in its arenas otherwise, counted in the process's memory until the next picture reuses it.
var release = func() { C.malloc_trim(0) }

func process(data []byte) (Processed, error) {
	// libvips reads the buffer while the images live: in C memory, not Go's
	buf := C.CBytes(data)
	defer C.free(buf)
	size := C.size_t(len(data))

	if err := checkHeader(buf, size); err != nil {
		return Processed{}, err
	}
	var shrunk *C.VipsImage
	if C.sp_thumbnail(buf, size, C.int(limits.PictureEdge), &shrunk) != 0 {
		vipsError()
		return Processed{}, unreadable()
	}
	defer C.g_object_unref(C.gpointer(shrunk))
	// Decoded once here, so a broken file fails as unreadable and the thumbnail is made from the stored picture
	img := C.vips_image_copy_memory(shrunk)
	if img == nil {
		vipsError()
		return Processed{}, unreadable()
	}
	defer C.g_object_unref(C.gpointer(img))

	content, err := webp(img)
	if err != nil {
		return Processed{}, err
	}
	var small *C.VipsImage
	if C.sp_shrink(img, C.int(limits.ThumbEdge), &small) != 0 {
		return Processed{}, vipsError()
	}
	defer C.g_object_unref(C.gpointer(small))
	thumb, err := webp(small)
	if err != nil {
		return Processed{}, err
	}
	sum := sha256.Sum256(content)
	return Processed{
		Content: content, Thumb: thumb, Width: int(img.Xsize), Height: int(img.Ysize), SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

// checkHeader refuses, from the header alone, a format not asked for and a picture of more pixels than Pillow opens.
func checkHeader(buf unsafe.Pointer, size C.size_t) error {
	header := C.sp_header(buf, size)
	if header == nil {
		vipsError()
		return unreadable()
	}
	defer C.g_object_unref(C.gpointer(header))
	loader := C.GoString(C.sp_loader(header))
	if !slices.Contains(loaders, loader) {
		return unreadable()
	}
	// libheif also opens AVIF, which pictures.py does not ask Pillow for
	if loader == "heifload_buffer" && C.GoString(C.sp_heif_compression(header)) != "hevc" {
		return unreadable()
	}
	if int64(header.Xsize)*int64(header.Ysize) > maxPixels {
		return unreadable()
	}
	return nil
}

func webp(img *C.VipsImage) ([]byte, error) {
	var out unsafe.Pointer
	var length C.size_t
	if C.sp_webp(img, C.int(webpQuality), &out, &length) != 0 {
		return nil, vipsError()
	}
	defer C.g_free(C.gpointer(out))
	return C.GoBytes(out, C.int(length)), nil
}

// vipsError takes libvips' error message off its buffer (where it would pile up) as an error.
func vipsError() error {
	msg := C.GoString(C.vips_error_buffer())
	C.vips_error_clear()
	return errors.New("libvips: " + msg)
}
