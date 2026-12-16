package media

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// AvatarSide is the width and the height of the picture of a user, in pixels.
const AvatarSide = 256

// Avatar reads an uploaded image and gives it as a square WebP file with
// AvatarSide pixels a side. It cuts the longer side around the middle. The
// image is turned as its EXIF data says and has no metadata.
func (s *Store) Avatar(ctx context.Context, src io.Reader) ([]byte, error) {
	if !s.CanConvertImages() {
		return nil, ErrNoImageTools
	}
	head := make([]byte, 16)
	n, err := io.ReadFull(src, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	head = head[:n]
	ext := imageExt(head)
	if ext == "" {
		return nil, ErrNotImage
	}
	stage, err := os.MkdirTemp("", "mealie-avatar-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	upload := filepath.Join(stage, "upload"+ext)
	if _, err := writeFile(upload, io.MultiReader(bytes.NewReader(head), src)); err != nil {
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
	out := filepath.Join(stage, "out.webp")
	side := strconv.Itoa(AvatarSide)
	if err := s.run(ctx, s.thumbnail, upload, "--size", side+"x"+side, "--smartcrop", "centre",
		"--export-profile", "srgb", "-o", out+"[Q=82,strip]"); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}
