// Package media keeps the files of recipes on disk: the image in three
// sizes, and the assets. It makes the image sizes with the libvips tools.
package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrNotImage says that the upload is not an image the server can read.
	ErrNotImage = errors.New("media: not a supported image")
	// ErrTooManyPixels says that the image is larger than MaxPixels.
	ErrTooManyPixels = errors.New("media: image has too many pixels")
	// ErrNoImageTools says that the libvips tools are not installed.
	ErrNoImageTools = errors.New("media: vipsthumbnail and vipsheader are not installed")
)

// MaxPixels is the largest image the server accepts, as width times height.
const MaxPixels = 1 << 28

// Size is one of the sizes that the server keeps of a recipe image.
type Size string

// The image sizes. Each one fits in a square with this many pixels a side:
// Original 2048, Medium 1024, Small 640. A smaller upload is not enlarged.
const (
	Original Size = "original"
	Medium   Size = "medium"
	Small    Size = "small"
)

// Sizes lists the image sizes, largest first.
var Sizes = []Size{Original, Medium, Small}

func (s Size) side() int {
	switch s {
	case Medium:
		return 1024
	case Small:
		return 640
	default:
		return 2048
	}
}

// ParseSize returns the size with this name.
func ParseSize(name string) (Size, bool) {
	for _, s := range Sizes {
		if string(s) == name {
			return s, true
		}
	}
	return "", false
}

// Store keeps recipe files below a root folder.
type Store struct {
	root      string
	thumbnail string
	header    string
	// slots limits how many images are converted at the same time.
	slots chan struct{}
}

// New returns a Store that keeps its files in dataDir/recipes. It finds
// the libvips tools on the PATH. Without them, SaveImage returns
// ErrNoImageTools and everything else works.
func New(dataDir string) *Store {
	s := &Store{root: filepath.Join(dataDir, "recipes"), slots: make(chan struct{}, 2)}
	if path, err := exec.LookPath("vipsthumbnail"); err == nil {
		s.thumbnail = path
	}
	if path, err := exec.LookPath("vipsheader"); err == nil {
		s.header = path
	}
	return s
}

// CanConvertImages reports whether the libvips tools are installed.
func (s *Store) CanConvertImages() bool { return s.thumbnail != "" && s.header != "" }

func (s *Store) recipeDir(recipeID uuid.UUID) string {
	return filepath.Join(s.root, recipeID.String())
}

func (s *Store) imageDir(recipeID uuid.UUID) string {
	return filepath.Join(s.recipeDir(recipeID), "images")
}

// ImagePath returns the path of one size of a recipe's image.
func (s *Store) ImagePath(recipeID uuid.UUID, size Size) string {
	return filepath.Join(s.imageDir(recipeID), string(size)+".webp")
}

// AssetPath returns the path of an asset's file.
func (s *Store) AssetPath(recipeID, assetID uuid.UUID) string {
	return filepath.Join(s.recipeDir(recipeID), "assets", assetID.String())
}

// imageExt returns the file extension for the image format that the
// first bytes of a file show, or "" when the format is not accepted.
// Formats that can run code or read other files, such as SVG, are not.
func imageExt(head []byte) string {
	has := func(prefix string) bool { return bytes.HasPrefix(head, []byte(prefix)) }
	switch {
	case has("\xFF\xD8\xFF"):
		return ".jpg"
	case has("\x89PNG\r\n\x1a\n"):
		return ".png"
	case has("GIF87a"), has("GIF89a"):
		return ".gif"
	case len(head) >= 12 && has("RIFF") && string(head[8:12]) == "WEBP":
		return ".webp"
	case has("II*\x00"), has("MM\x00*"):
		return ".tif"
	case len(head) >= 12 && string(head[4:8]) == "ftyp":
		switch string(head[8:12]) {
		case "avif", "avis":
			return ".avif"
		case "heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1":
			return ".heic"
		}
	}
	return ""
}

// IsImage reports whether the data starts as an image that the server reads.
func IsImage(data []byte) bool { return imageExt(data[:min(len(data), 16)]) != "" }

// SaveImage reads an uploaded image and stores it as WebP in every size,
// in place of the image the recipe had. The old image stays when the
// upload cannot be read.
func (s *Store) SaveImage(ctx context.Context, recipeID uuid.UUID, src io.Reader) error {
	if !s.CanConvertImages() {
		return ErrNoImageTools
	}
	head := make([]byte, 16)
	n, err := io.ReadFull(src, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return err
	}
	head = head[:n]
	ext := imageExt(head)
	if ext == "" {
		return ErrNotImage
	}

	dir := s.imageDir(recipeID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	// The upload and the new sizes are made in a folder of their own. A
	// failure leaves the image that the recipe has.
	stage, err := os.MkdirTemp(dir, ".upload-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	upload := filepath.Join(stage, "upload"+ext)
	if _, err := writeFile(upload, io.MultiReader(bytes.NewReader(head), src)); err != nil {
		return err
	}

	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	width, height, err := s.dimensions(ctx, upload)
	if err != nil {
		return err
	}
	if width*height > MaxPixels {
		return ErrTooManyPixels
	}
	for _, size := range Sizes {
		side := strconv.Itoa(size.side())
		out := filepath.Join(stage, string(size)+".webp")
		// ">" only makes images smaller. The image is turned as its EXIF
		// data says, changed to sRGB, and saved without metadata.
		if err := s.run(ctx, s.thumbnail, upload, "--size", side+"x"+side+">",
			"--export-profile", "srgb", "-o", out+"[Q=80,strip]"); err != nil {
			return err
		}
	}
	for _, size := range Sizes {
		if err := os.Rename(filepath.Join(stage, string(size)+".webp"), s.ImagePath(recipeID, size)); err != nil {
			return err
		}
	}
	return nil
}

var dimensionsPattern = regexp.MustCompile(`: (\d+)x(\d+) `)

// dimensions returns the width and height of an image file.
func (s *Store) dimensions(ctx context.Context, path string) (width, height int, err error) {
	out, err := s.output(ctx, s.header, path)
	if err != nil {
		return 0, 0, err
	}
	m := dimensionsPattern.FindSubmatch(out)
	if m == nil {
		return 0, 0, fmt.Errorf("media: cannot read the size in %q", out)
	}
	width, _ = strconv.Atoi(string(m[1]))
	height, _ = strconv.Atoi(string(m[2]))
	return width, height, nil
}

func (s *Store) run(ctx context.Context, name string, args ...string) error {
	_, err := s.output(ctx, name, args...)
	return err
}

// output runs a libvips tool. A file that the tool cannot read gives ErrNotImage.
func (s *Store) output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	// Turns off the loaders that are not safe for files from strangers.
	cmd.Env = append(os.Environ(), "VIPS_BLOCK_UNTRUSTED=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err == nil {
		return stdout.Bytes(), nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return nil, fmt.Errorf("%w: %s", ErrNotImage, bytes.TrimSpace(stderr.Bytes()))
	}
	return nil, err
}

// DeleteImage removes every size of a recipe's image.
func (s *Store) DeleteImage(recipeID uuid.UUID) error {
	var first error
	for _, size := range Sizes {
		if err := os.Remove(s.ImagePath(recipeID, size)); err != nil && !errors.Is(err, os.ErrNotExist) && first == nil {
			first = err
		}
	}
	return first
}

// SaveAsset stores an asset's file and returns its size in bytes.
func (s *Store) SaveAsset(recipeID, assetID uuid.UUID, src io.Reader) (int64, error) {
	path := s.AssetPath(recipeID, assetID)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return 0, err
	}
	n, err := writeFile(path, src)
	if err != nil {
		_ = os.Remove(path)
	}
	return n, err
}

// DeleteAsset removes an asset's file.
func (s *Store) DeleteAsset(recipeID, assetID uuid.UUID) error {
	if err := os.Remove(s.AssetPath(recipeID, assetID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// DeleteRecipe removes every file of a recipe.
func (s *Store) DeleteRecipe(recipeID uuid.UUID) error {
	return os.RemoveAll(s.recipeDir(recipeID))
}

func writeFile(path string, src io.Reader) (int64, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, src)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return n, err
}
