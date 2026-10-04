// Package photos turns an uploaded image into the only thing this server
// stores for a profile photo: a 256 by 256 JPEG on a white ground.
//
// Re-encoding is the security control, not a nicety. It drops every metadata
// segment the uploader chose, including the GPS position phones embed; it
// guarantees that what is served later is bytes this server produced rather
// than bytes an attacker picked; and it bounds what one person can put in the
// database. The type is decided by sniffing the first bytes, never from the
// request header, and image.DecodeConfig runs before any full decode so that
// a small file cannot expand into gigabytes. Decoding is the standard library
// plus golang.org/x/image/webp, both pure Go, so the static build is
// unaffected.
//
// Encode and the functions under it are pure: bytes in, bytes out, no HTTP
// and no database. Service, in the same package, is what the handlers call.
package photos

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"

	// PNG and JPEG decoders, registered for image.Decode and DecodeConfig.
	_ "image/png"

	xdraw "golang.org/x/image/draw"
	// The WebP decoder, registered the same way.
	_ "golang.org/x/image/webp"

	"github.com/hearthkey/hearthkey/backend/internal/apierr"
	"github.com/hearthkey/hearthkey/backend/internal/model"
)

const (
	// Size is the side of the stored square, in pixels.
	Size = 256
	// Quality is the JPEG quality the stored image is written at.
	Quality = 85
	// MaxUploadBytes caps the request body. A photo of a person at this size
	// is tens of kilobytes; five megabytes is what a phone camera produces.
	MaxUploadBytes = 5 << 20
	// MaxDimension is the largest side an upload may declare. Anything over
	// it is refused from the header alone, before a decoder allocates a
	// pixel buffer, which is what keeps a compressed bomb cheap to refuse.
	MaxDimension = 8192
	// ContentType is what is stored and served, whatever was uploaded.
	ContentType = "image/jpeg"
)

var (
	// ErrTooLarge answers an upload over MaxUploadBytes. It is the one photo
	// code the handler raises rather than this package, because the body is
	// cut off by http.MaxBytesReader before it ever gets here; the limit
	// itself is a photo rule, so it and its code live together.
	ErrTooLarge = apierr.New("photo_too_large", fmt.Sprintf("a photo must be at most %d bytes", MaxUploadBytes)).
			With(map[string]any{"max": MaxUploadBytes})
	// ErrTypeUnsupported answers anything that is not a JPEG, a PNG or a
	// WebP by its first bytes. SVG (a document that can carry script) and
	// GIF are refused here with everything else.
	ErrTypeUnsupported = apierr.New("photo_type_unsupported", "a photo must be a JPEG, PNG or WebP image")
	// ErrDimensionsTooLarge answers an image declaring more than
	// MaxDimension pixels on a side.
	ErrDimensionsTooLarge = apierr.New("photo_dimensions_too_large", fmt.Sprintf("a photo must be at most %d pixels on a side", MaxDimension)).
				With(map[string]any{"max": MaxDimension})
	// ErrUnreadable answers bytes that look like one of the three formats
	// but do not decode as one.
	ErrUnreadable = apierr.New("photo_unreadable", "the image could not be decoded")
)

// sniffed is the media type of a run of bytes, or "" when it is none of the
// three this server accepts. Only the magic numbers are consulted: the
// Content-Type header a client sent says nothing about what it sent.
func sniffed(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

// Encode is the whole pipeline: sniff, refuse an outsized declaration from
// the header alone, decode, crop square from the centre, scale to Size,
// flatten onto white and write a JPEG. Only the result is ever stored.
func Encode(raw []byte) (model.UserPhoto, error) {
	if len(raw) > MaxUploadBytes {
		return model.UserPhoto{}, ErrTooLarge
	}
	if sniffed(raw) == "" {
		return model.UserPhoto{}, ErrTypeUnsupported
	}
	// The header first, and nothing else: DecodeConfig reads the dimensions
	// without allocating the image, so an 8,192 by 8,192 declaration in a
	// two-hundred-byte file costs two hundred bytes to refuse.
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	switch {
	case err != nil:
		return model.UserPhoto{}, ErrUnreadable
	case format != "jpeg" && format != "png" && format != "webp":
		// Unreachable while the magic numbers and the registered decoders
		// agree; kept so that registering another decoder cannot widen what
		// is accepted by accident.
		return model.UserPhoto{}, ErrTypeUnsupported
	case cfg.Width <= 0 || cfg.Height <= 0:
		return model.UserPhoto{}, ErrUnreadable
	case cfg.Width > MaxDimension || cfg.Height > MaxDimension:
		return model.UserPhoto{}, ErrDimensionsTooLarge
	}

	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return model.UserPhoto{}, ErrUnreadable
	}
	out, err := square(src)
	if err != nil {
		return model.UserPhoto{}, err
	}
	sum := sha256.Sum256(out)
	return model.UserPhoto{ContentType: ContentType, Bytes: out, SHA256: sum[:]}, nil
}

// square crops the largest centred square of src, scales it to Size by Size
// over a white ground, so that transparency is flattened rather than turned
// black by the JPEG encoder, and returns the encoded JPEG.
func square(src image.Image) ([]byte, error) {
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	crop := image.Rect(0, 0, side, side).
		Add(image.Pt(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2))

	dst := image.NewRGBA(image.Rect(0, 0, Size, Size))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, xdraw.Over, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: Quality}); err != nil {
		return nil, fmt.Errorf("encode jpeg: %w", err)
	}
	return buf.Bytes(), nil
}
