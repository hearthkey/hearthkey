package photos

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"runtime"
	"testing"
)

// decoded is the stored photo read back as an image, which is what a browser
// would do with it.
func decoded(t *testing.T, raw []byte) image.Image {
	t.Helper()
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode stored photo: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("stored format %q, want jpeg", format)
	}
	return img
}

// near reports whether two colour channels are within tolerance of each
// other, which JPEG's lossiness makes necessary.
func near(got, want uint32, tolerance int) bool {
	d := int(got>>8) - int(want>>8)
	return d >= -tolerance && d <= tolerance
}

// sample checks that the pixel at x, y is about the colour wanted.
func sample(t *testing.T, img image.Image, x, y int, want color.RGBA, what string) {
	t.Helper()
	r, g, b, _ := img.At(x, y).RGBA()
	if !near(r, uint32(want.R)<<8, 12) || !near(g, uint32(want.G)<<8, 12) || !near(b, uint32(want.B)<<8, 12) {
		t.Errorf("%s at %d,%d: %v %v %v, want %v", what, x, y, r>>8, g>>8, b>>8, want)
	}
}

// pngOf encodes img, which is how the tests feed the PNG decoder.
func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// exifJPEG is a JPEG carrying an APP1 EXIF segment with a GPS directory in
// it, the way a photo straight off a phone does.
func exifJPEG(t *testing.T) []byte {
	t.Helper()
	src := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for y := range 200 {
		for x := range 300 {
			src.Set(x, y, color.RGBA{R: 0x20, G: 0xa0, B: 0x40, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()

	// "Exif\0\0", then a big-endian TIFF header whose first directory holds
	// a GPS pointer, whose directory holds GPSLatitudeRef "N".
	payload := []byte("Exif\x00\x00")
	payload = append(payload,
		'M', 'M', 0x00, 0x2a, 0x00, 0x00, 0x00, 0x08, // TIFF header, IFD0 at 8
		0x00, 0x01, // one entry
		0x88, 0x25, 0x00, 0x04, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x1a, // GPS IFD at 26
		0x00, 0x00, 0x00, 0x00, // no next directory
		0x00, 0x01, // the GPS directory: one entry
		0x00, 0x01, 0x00, 0x02, 0x00, 0x00, 0x00, 0x02, 'N', 0x00, 0x00, 0x00, // GPSLatitudeRef
		0x00, 0x00, 0x00, 0x00,
	)
	//nolint:gosec // the fixture's segment is a few dozen bytes long
	segment := []byte{0xff, 0xe1, byte((len(payload) + 2) >> 8), byte((len(payload) + 2) & 0xff)}

	out := append([]byte{}, raw[:2]...) // SOI
	out = append(out, segment...)
	out = append(out, payload...)
	return append(out, raw[2:]...)
}

// forgedPNG is a PNG header alone, declaring an image of the given size. The
// file is a hundred-odd bytes whatever it claims, which is the point: the
// dimensions must be refused from the header, before anything allocates a
// pixel for them.
func forgedPNG(width, height uint32) []byte {
	ihdr := make([]byte, 0, 13)
	ihdr = binary.BigEndian.AppendUint32(ihdr, width)
	ihdr = binary.BigEndian.AppendUint32(ihdr, height)
	ihdr = append(ihdr, 8, 6, 0, 0, 0) // 8-bit RGBA, no interlace

	out := []byte("\x89PNG\r\n\x1a\n")
	out = binary.BigEndian.AppendUint32(out, uint32(len(ihdr))) //nolint:gosec // a 13-byte header
	out = append(out, "IHDR"...)
	out = append(out, ihdr...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(append([]byte("IHDR"), ihdr...)))
}

// tinyWebP is a one-pixel lossless WebP, fully transparent: the smallest
// thing that proves the WebP decoder is wired in and that transparency is
// flattened rather than left to the JPEG encoder.
func tinyWebP() []byte {
	// 0x2f signature, 14 bits width-1, 14 bits height-1, alpha and version
	// bits, then five single-symbol prefix codes, after which the one pixel
	// costs no bits at all.
	chunk := []byte{0x2f, 0x00, 0x00, 0x00, 0x00, 0x88, 0x88, 0x08}
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(4+8+len(chunk))) //nolint:gosec // a 28-byte file
	buf.WriteString("WEBP")
	buf.WriteString("VP8L")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(chunk))) //nolint:gosec // an 8-byte chunk
	buf.Write(chunk)
	return buf.Bytes()
}

// The stored photo is always a 256 by 256 JPEG with nothing of the original
// file's metadata in it: re-encoding is what makes that true.
func TestEncodeDropsEXIF(t *testing.T) {
	raw := exifJPEG(t)
	if !bytes.Contains(raw, []byte("Exif\x00\x00")) || !bytes.Contains(raw, []byte{0xff, 0xe1}) {
		t.Fatal("the fixture carries no EXIF segment")
	}

	photo, err := Encode(raw)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if photo.ContentType != ContentType {
		t.Errorf("content type %q", photo.ContentType)
	}
	if sum := sha256.Sum256(photo.Bytes); !bytes.Equal(sum[:], photo.SHA256) {
		t.Error("the hash is not of the stored bytes")
	}
	if len(photo.Version()) != 8 {
		t.Errorf("version %q", photo.Version())
	}
	if bytes.Contains(photo.Bytes, []byte{0xff, 0xe1}) {
		t.Error("an APP1 segment survived re-encoding")
	}
	for _, marker := range [][]byte{[]byte("Exif"), {0x88, 0x25}} {
		if bytes.Contains(photo.Bytes, marker) {
			t.Errorf("EXIF bytes %x survived re-encoding", marker)
		}
	}
	if b := decoded(t, photo.Bytes).Bounds(); b.Dx() != Size || b.Dy() != Size {
		t.Errorf("stored %dx%d, want %d square", b.Dx(), b.Dy(), Size)
	}
}

// A header declaring more pixels than the limit is refused from the header
// alone: the file here is smaller than one row of what it claims to be.
func TestEncodeRefusesForgedDimensions(t *testing.T) {
	raw := forgedPNG(60000, 60000)
	if len(raw) > 128 {
		t.Fatalf("the fixture is %d bytes; it is meant to be tiny", len(raw))
	}

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := Encode(raw)
	runtime.ReadMemStats(&after)

	if !errors.Is(err, ErrDimensionsTooLarge) {
		t.Fatalf("err %v, want photo_dimensions_too_large", err)
	}
	// One row of 60,000 RGBA pixels is 240 KiB and the whole image 13 GiB;
	// refusing it must cost neither.
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
		t.Errorf("refusing the header allocated %d bytes", grew)
	}
	if _, err := Encode(forgedPNG(MaxDimension+1, 8)); !errors.Is(err, ErrDimensionsTooLarge) {
		t.Errorf("one pixel over the limit: %v", err)
	}
}

// Everything that is not one of the three formats is refused by its bytes,
// whatever it is called and whatever header it arrived with.
func TestEncodeRefusesOtherTypes(t *testing.T) {
	for name, raw := range map[string][]byte{
		"svg":         []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"gif":         append([]byte("GIF89a"), bytes.Repeat([]byte{0}, 32)...),
		"html":        []byte("<!DOCTYPE html>\n<html><body><script>alert(1)</script></body></html>"),
		"bmp":         append([]byte("BM"), bytes.Repeat([]byte{0}, 32)...),
		"empty":       {},
		"jpeg prefix": {0xff, 0xd8},
	} {
		if _, err := Encode(raw); !errors.Is(err, ErrTypeUnsupported) {
			t.Errorf("%s: %v, want photo_type_unsupported", name, err)
		}
	}

	// Bytes that start like a format but are not one are a different answer:
	// the type was supported, the image was not readable.
	for name, raw := range map[string][]byte{
		"jpeg":  append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{0x41}, 64)...),
		"png":   append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0x41}, 64)...),
		"webp":  append([]byte("RIFF\x10\x00\x00\x00WEBP"), bytes.Repeat([]byte{0x41}, 16)...),
		"ihdr":  forgedPNG(8, 8), // a header with no pixel data behind it
		"zeros": append([]byte{0xff, 0xd8, 0xff}, bytes.Repeat([]byte{0}, 256)...),
	} {
		if _, err := Encode(raw); !errors.Is(err, ErrUnreadable) {
			t.Errorf("%s: %v, want photo_unreadable", name, err)
		}
	}

	if _, err := Encode(bytes.Repeat([]byte{0x41}, MaxUploadBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Error("an oversized upload was not refused")
	}
}

// The crop is square, centred and scaled, and what was transparent comes out
// white rather than black.
func TestEncodeCropsCentreAndFlattens(t *testing.T) {
	// 400 by 200: the centred square is x 100 to 300. Blue sits outside it
	// and must not survive; inside, the left half is transparent and the
	// right half green.
	src := image.NewRGBA(image.Rect(0, 0, 400, 200))
	for y := range 200 {
		for x := range 400 {
			switch {
			case x < 100 || x >= 300:
				src.Set(x, y, color.RGBA{B: 0xff, A: 0xff})
			case x < 200:
				src.Set(x, y, color.RGBA{}) // transparent
			default:
				src.Set(x, y, color.RGBA{G: 0xff, A: 0xff})
			}
		}
	}

	photo, err := Encode(pngOf(t, src))
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	img := decoded(t, photo.Bytes)
	if b := img.Bounds(); b.Dx() != Size || b.Dy() != Size {
		t.Fatalf("stored %dx%d", b.Dx(), b.Dy())
	}
	sample(t, img, 64, 128, color.RGBA{R: 0xff, G: 0xff, B: 0xff}, "transparent half")
	sample(t, img, 192, 128, color.RGBA{G: 0xff}, "opaque half")
	sample(t, img, 8, 8, color.RGBA{R: 0xff, G: 0xff, B: 0xff}, "corner of the crop")
}

// WebP goes through the same pipeline as the other two, and its transparency
// is flattened the same way.
func TestEncodeWebP(t *testing.T) {
	photo, err := Encode(tinyWebP())
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	img := decoded(t, photo.Bytes)
	if b := img.Bounds(); b.Dx() != Size || b.Dy() != Size {
		t.Fatalf("stored %dx%d", b.Dx(), b.Dy())
	}
	sample(t, img, 128, 128, color.RGBA{R: 0xff, G: 0xff, B: 0xff}, "transparent pixel")
}

// A tall image is cropped the other way, and a one-pixel image still comes
// out the full size.
func TestEncodeShapes(t *testing.T) {
	for name, size := range map[string]image.Point{
		"tall":   {X: 40, Y: 900},
		"wide":   {X: 900, Y: 40},
		"square": {X: 300, Y: 300},
		"one":    {X: 1, Y: 1},
		"limit":  {X: MaxDimension, Y: 4},
	} {
		src := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
		for y := range size.Y {
			for x := range size.X {
				src.Set(x, y, color.RGBA{R: 0x80, G: 0x20, B: 0x20, A: 0xff})
			}
		}
		photo, err := Encode(pngOf(t, src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b := decoded(t, photo.Bytes).Bounds(); b.Dx() != Size || b.Dy() != Size {
			t.Errorf("%s: stored %dx%d", name, b.Dx(), b.Dy())
		}
	}
}
