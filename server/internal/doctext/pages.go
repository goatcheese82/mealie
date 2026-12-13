package doctext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"
)

// ErrNoPageTool means pdftoppm is not installed.
var ErrNoPageTool = errors.New("doctext: pdftoppm is not installed")

const (
	// pageSide is the longer side of a picture of a page, in pixels.
	pageSide = 2000
	// maxPageBytes is the largest picture of a page that the reader gives.
	maxPageBytes = 8 << 20
)

// CanDrawPDF tells if pdftoppm is installed.
func (r *Reader) CanDrawPDF() bool { return r.pdftoppm != "" }

// PDFPages gives a JPEG picture of each of the first pages of a PDF, for a
// PDF that has no text, as a scan has. It needs pdftoppm from poppler-utils.
func (r *Reader) PDFPages(ctx context.Context, data []byte, pages int) ([][]byte, error) {
	if r.pdftoppm == "" {
		return nil, ErrNoPageTool
	}
	if len(data) > MaxFileBytes {
		return nil, ErrTooLarge
	}
	if !isPDF(data) {
		return nil, ErrUnreadable
	}
	dir, err := os.MkdirTemp("", "mealie-pages-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(src, data, 0o600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, pdfTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.pdftoppm, "-q", "-jpeg", "-jpegopt", "quality=80",
		"-scale-to", fmt.Sprint(pageSide), "-f", "1", "-l", fmt.Sprint(pages), src, filepath.Join(dir, "page"))
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("%w: pdftoppm: %v", ErrUnreadable, ctx.Err())
		}
		return nil, fmt.Errorf("%w: pdftoppm: %v", ErrUnreadable, err)
	}
	// The names are page-1.jpg, or page-01.jpg when the file has ten or
	// more pages: the numbers have the same width, so the names sort.
	names, err := filepath.Glob(filepath.Join(dir, "page-*.jpg"))
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out [][]byte
	for _, name := range names {
		if len(out) == pages {
			break
		}
		info, err := os.Stat(name)
		if err != nil || info.Size() > maxPageBytes {
			return nil, fmt.Errorf("%w: a picture of a page is too large", ErrUnreadable)
		}
		img, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	if len(out) == 0 {
		return nil, ErrUnreadable
	}
	return out, nil
}

// isPDF tells if the data starts as a PDF does.
func isPDF(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(data[:min(len(data), 1024)], "\x00\t\n\f\r \xef\xbb\xbf"), []byte("%PDF-"))
}
