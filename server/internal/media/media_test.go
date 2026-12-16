package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// newStore returns a Store in a temporary folder. It skips the test when
// the libvips tools are not installed, unless MEALIE_REQUIRE_VIPS is set.
func newStore(t *testing.T) *Store {
	t.Helper()
	s := New(t.TempDir())
	if !s.CanConvertImages() {
		if os.Getenv("MEALIE_REQUIRE_VIPS") != "" {
			t.Fatal("vipsthumbnail and vipsheader are not installed")
		}
		t.Skip("vipsthumbnail and vipsheader are not installed")
	}
	return s
}

func picture(width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / width), G: uint8(y * 255 / height), B: 120, A: 255})
		}
	}
	return img
}

func jpegBytes(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, picture(width, height), &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withOrientation adds EXIF data to a JPEG that says how to turn it.
func withOrientation(jpg []byte, orientation uint16) []byte {
	tiff := []byte("II*\x00\x08\x00\x00\x00") // little endian, first IFD at 8
	tiff = binary.LittleEndian.AppendUint16(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, 0x0112) // tag: orientation
	tiff = binary.LittleEndian.AppendUint16(tiff, 3)      // type: short
	tiff = binary.LittleEndian.AppendUint32(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, orientation)
	tiff = binary.LittleEndian.AppendUint16(tiff, 0)
	tiff = binary.LittleEndian.AppendUint32(tiff, 0) // no next IFD
	payload := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1}
	app1 = binary.BigEndian.AppendUint16(app1, uint16(len(payload)+2))
	app1 = append(app1, payload...)
	out := append([]byte{}, jpg[:2]...) // SOI
	out = append(out, app1...)
	return append(out, jpg[2:]...)
}

func (s *Store) mustDimensions(t *testing.T, path string) [2]int {
	t.Helper()
	w, h, err := s.dimensions(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	return [2]int{w, h}
}

func TestSaveImageMakesEverySize(t *testing.T) {
	s := newStore(t)
	id := uuid.New()
	if err := s.SaveImage(context.Background(), id, bytes.NewReader(jpegBytes(t, 3000, 1500))); err != nil {
		t.Fatal(err)
	}
	want := map[Size][2]int{Original: {2048, 1024}, Medium: {1024, 512}, Small: {640, 320}}
	for size, dims := range want {
		path := s.ImagePath(id, size)
		head, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if imageExt(head) != ".webp" {
			t.Fatalf("%s is not WebP", size)
		}
		if got := s.mustDimensions(t, path); got != dims {
			t.Fatalf("%s: %v, want %v", size, got, dims)
		}
	}
	// Nothing but the three files stays in the folder.
	entries, err := os.ReadDir(s.imageDir(id))
	if err != nil || len(entries) != 3 {
		t.Fatalf("entries: %v %v", entries, err)
	}
}

func TestSaveImageDoesNotEnlarge(t *testing.T) {
	s := newStore(t)
	id := uuid.New()
	var buf bytes.Buffer
	if err := png.Encode(&buf, picture(300, 200)); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveImage(context.Background(), id, &buf); err != nil {
		t.Fatal(err)
	}
	for _, size := range Sizes {
		if got := s.mustDimensions(t, s.ImagePath(id, size)); got != [2]int{300, 200} {
			t.Fatalf("%s: %v", size, got)
		}
	}
}

func TestSaveImageTurnsAsExifSays(t *testing.T) {
	s := newStore(t)
	id := uuid.New()
	// Orientation 6: the camera was turned, so the picture is 200 wide and 400 high.
	if err := s.SaveImage(context.Background(), id, bytes.NewReader(withOrientation(jpegBytes(t, 400, 200), 6))); err != nil {
		t.Fatal(err)
	}
	if got := s.mustDimensions(t, s.ImagePath(id, Small)); got != [2]int{200, 400} {
		t.Fatalf("turned image: %v", got)
	}
}

func TestSaveImageRefusesOtherFiles(t *testing.T) {
	s := newStore(t)
	id := uuid.New()
	good := jpegBytes(t, 100, 100)
	if err := s.SaveImage(context.Background(), id, bytes.NewReader(good)); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(s.ImagePath(id, Original))

	cases := map[string][]byte{
		"empty":         {},
		"text":          []byte("not an image"),
		"svg":           []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`),
		"html":          []byte("<!DOCTYPE html><script>alert(1)</script>"),
		"cut-off jpeg":  good[:40],
		"jpeg header":   append([]byte("\xFF\xD8\xFF\xE0"), bytes.Repeat([]byte("x"), 200)...),
		"pdf":           []byte("%PDF-1.7\n"),
		"png signature": []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 64)),
	}
	for name, data := range cases {
		if err := s.SaveImage(context.Background(), id, bytes.NewReader(data)); !errors.Is(err, ErrNotImage) {
			t.Errorf("%s: %v, want ErrNotImage", name, err)
		}
	}
	// The image that was there stays, and no work folder is left.
	after, _ := os.ReadFile(s.ImagePath(id, Original))
	if !bytes.Equal(before, after) {
		t.Fatal("a refused upload changed the image")
	}
	if entries, _ := os.ReadDir(s.imageDir(id)); len(entries) != 3 {
		t.Fatalf("entries after refused uploads: %v", entries)
	}
}

func TestSaveImageWithoutTools(t *testing.T) {
	s := &Store{root: t.TempDir(), slots: make(chan struct{}, 1)}
	if err := s.SaveImage(context.Background(), uuid.New(), bytes.NewReader([]byte("x"))); !errors.Is(err, ErrNoImageTools) {
		t.Fatalf("err: %v", err)
	}
}

func TestDeleteImageAndRecipe(t *testing.T) {
	s := newStore(t)
	id := uuid.New()
	if err := s.SaveImage(context.Background(), id, bytes.NewReader(jpegBytes(t, 50, 50))); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteImage(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.ImagePath(id, Small)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("image still there: %v", err)
	}
	// Deleting again is not an error.
	if err := s.DeleteImage(id); err != nil {
		t.Fatal(err)
	}
	asset := uuid.New()
	if n, err := s.SaveAsset(id, asset, strings.NewReader("hello")); err != nil || n != 5 {
		t.Fatalf("asset: %d %v", n, err)
	}
	if err := s.DeleteRecipe(id); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.recipeDir(id)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("recipe folder still there: %v", err)
	}
}

func TestImageExt(t *testing.T) {
	cases := map[string]string{
		"\xFF\xD8\xFF\xE0\x00\x10JFIF":       ".jpg",
		"GIF89a\x01\x00\x01\x00":             ".gif",
		"RIFF\x24\x00\x00\x00WEBPVP8 ":       ".webp",
		"RIFF\x24\x00\x00\x00WAVEfmt ":       "",
		"II*\x00\x08\x00\x00\x00":            ".tif",
		"\x00\x00\x00\x1cftypheic\x00\x00":   ".heic",
		"\x00\x00\x00\x1cftypavif\x00\x00":   ".avif",
		"\x00\x00\x00\x1cftypisom\x00\x00":   "",
		"<?xml version=\"1.0\"?><svg></svg>": "",
		"BM\x00\x00":                         "",
	}
	for head, want := range cases {
		if got := imageExt([]byte(head)); got != want {
			t.Errorf("%q: %q, want %q", head, got, want)
		}
	}
}

func TestCleanFileName(t *testing.T) {
	cases := map[string]string{
		"card.pdf":                         "card.pdf",
		"../../etc/passwd":                 "passwd",
		`C:\Users\ben\My "file".md`:        "My file.md",
		"..":                               "file",
		"":                                 "file",
		" .hidden ":                        "hidden",
		"a\x00b\nc.txt":                    "abc.txt",
		strings.Repeat("é", 300) + ".jpeg": strings.Repeat("é", 195) + ".jpeg",
	}
	for in, want := range cases {
		if got := CleanFileName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestContentType(t *testing.T) {
	cases := map[string]string{
		"a.JPG": "image/jpeg", "a.pdf": "application/pdf", "a.svg": "application/octet-stream",
		"a.html": "application/octet-stream", "a": "application/octet-stream",
	}
	for name, want := range cases {
		if got := ContentType(name); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
	if !ShowsInline("photo.webp") || ShowsInline("card.pdf") || ShowsInline("x.svg") {
		t.Fatal("ShowsInline")
	}
}

func TestJPEG(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	// A large photo from a turned camera, with EXIF data.
	out, err := s.JPEG(ctx, withOrientation(jpegBytes(t, 3000, 1500), 6), 2048)
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || format != "jpeg" || cfg.Width != 1024 || cfg.Height != 2048 {
		t.Fatalf("%s %dx%d, %v", format, cfg.Width, cfg.Height, err)
	}
	if bytes.Contains(out, []byte("Exif")) {
		t.Fatal("the picture for the model has EXIF data")
	}
	// A small picture is not made larger.
	out, err = s.JPEG(ctx, jpegBytes(t, 300, 200), 2048)
	if err != nil {
		t.Fatal(err)
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(out)); err != nil || cfg.Width != 300 || cfg.Height != 200 {
		t.Fatalf("%dx%d, %v", cfg.Width, cfg.Height, err)
	}
	for name, data := range map[string][]byte{"empty": {}, "text": []byte("not an image"), "pdf": []byte("%PDF-1.7\n")} {
		if _, err := s.JPEG(ctx, data, 2048); !errors.Is(err, ErrNotImage) {
			t.Errorf("%s: %v, want ErrNotImage", name, err)
		}
	}
	none := &Store{root: t.TempDir(), slots: make(chan struct{}, 1)}
	if _, err := none.JPEG(ctx, jpegBytes(t, 10, 10), 2048); !errors.Is(err, ErrNoImageTools) {
		t.Fatalf("without tools: %v", err)
	}
}

func TestAvatar(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	dimensions := func(data []byte) [2]int {
		t.Helper()
		if imageExt(data) != ".webp" {
			t.Fatal("the picture is not WebP")
		}
		path := t.TempDir() + "/avatar.webp"
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return s.mustDimensions(t, path)
	}
	// A wide photo with EXIF data becomes a square without it.
	out, err := s.Avatar(ctx, bytes.NewReader(withOrientation(jpegBytes(t, 3000, 1500), 6)))
	if err != nil {
		t.Fatal(err)
	}
	if got := dimensions(out); got != [2]int{AvatarSide, AvatarSide} {
		t.Fatalf("a wide photo: %v", got)
	}
	if bytes.Contains(out, []byte("Exif")) {
		t.Fatal("the picture has EXIF data")
	}
	// A small picture has the same size as each other picture.
	out, err = s.Avatar(ctx, bytes.NewReader(jpegBytes(t, 40, 80)))
	if err != nil {
		t.Fatal(err)
	}
	if got := dimensions(out); got != [2]int{AvatarSide, AvatarSide} {
		t.Fatalf("a small picture: %v", got)
	}
	for name, data := range map[string][]byte{"empty": {}, "text": []byte("not an image"), "pdf": []byte("%PDF-1.7\n")} {
		if _, err := s.Avatar(ctx, bytes.NewReader(data)); !errors.Is(err, ErrNotImage) {
			t.Errorf("%s: %v, want ErrNotImage", name, err)
		}
	}
	none := &Store{root: t.TempDir(), slots: make(chan struct{}, 1)}
	if _, err := none.Avatar(ctx, bytes.NewReader(jpegBytes(t, 10, 10))); !errors.Is(err, ErrNoImageTools) {
		t.Fatalf("without tools: %v", err)
	}
}
