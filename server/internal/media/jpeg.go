package media

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// JPEG reads an image and gives it as a JPEG that fits in a square with
// side pixels a side. The image is turned as its EXIF data says and has no
// metadata. It is for a picture that goes to a program outside the server,
// which must not get where and when a photo was taken.
func (s *Store) JPEG(ctx context.Context, src []byte, side int) ([]byte, error) {
	if !s.CanConvertImages() {
		return nil, ErrNoImageTools
	}
	ext := imageExt(src[:min(len(src), 16)])
	if ext == "" {
		return nil, ErrNotImage
	}
	stage, err := os.MkdirTemp("", "mealie-image-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	upload := filepath.Join(stage, "upload"+ext)
	if _, err := writeFile(upload, bytes.NewReader(src)); err != nil {
		return nil, err
	}

	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	width, height, err := s.dimensions(ctx, upload)
	if err != nil {
		return nil, err
	}
	if width*height > MaxPixels {
		return nil, ErrTooManyPixels
	}
	out := filepath.Join(stage, "out.jpg")
	size := strconv.Itoa(side)
	if err := s.run(ctx, s.thumbnail, upload, "--size", size+"x"+size+">",
		"--export-profile", "srgb", "-o", out+"[Q=80,strip]"); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}
