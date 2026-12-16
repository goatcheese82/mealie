package appimport

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/zipsafe"
)

// budget is how many bytes the zip files of one export can still unpack to.
type budget struct{ left int64 }

func newBudget() *budget { return &budget{left: maxTotalBytes} }

// archive is a zip file of an export. Its files have clean names with
// forward slashes. Folders, the files of macOS (__MACOSX, .DS_Store) and
// names that leave the archive are left out.
type archive struct {
	files  []*zip.File
	byName map[string]*zip.File
	budget *budget
}

// isZip reports whether the data starts as a zip file.
func isZip(head []byte) bool { return bytes.HasPrefix(head, []byte("PK\x03\x04")) }

// startsAsZip reports whether the file starts as a zip file.
func startsAsZip(r io.ReaderAt) bool {
	head := make([]byte, 4)
	n, _ := r.ReadAt(head, 0)
	return isZip(head[:n])
}

func openArchive(r io.ReaderAt, size int64, b *budget) (*archive, error) {
	zr, err := zipsafe.NewReader(r, size, maxEntries)
	switch {
	case errors.Is(err, zipsafe.ErrTooLarge):
		return nil, ErrTooLarge
	case err != nil:
		return nil, ErrNotExport
	}
	a := &archive{byName: map[string]*zip.File{}, budget: b}
	for _, f := range zr.File {
		name, ok := cleanName(f.Name)
		if !ok || !f.Mode().IsRegular() {
			continue
		}
		f.Name = name
		a.files = append(a.files, f)
		a.byName[name] = f
	}
	// The order of a zip file is the order of the app that wrote it. Sorted,
	// the recipes come in the same order on each import.
	slices.SortStableFunc(a.files, func(x, y *zip.File) int { return strings.Compare(x.Name, y.Name) })
	return a, nil
}

// cleanName gives the name of a file of a zip file with forward slashes,
// and false for a name that is a folder, a file of macOS or outside the
// archive.
func cleanName(name string) (string, bool) {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasSuffix(name, "/") || strings.HasPrefix(name, "/") {
		return "", false
	}
	name = path.Clean(name)
	if name == "." || name == ".." || strings.HasPrefix(name, "../") {
		return "", false
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "__MACOSX" || strings.HasPrefix(part, ".") {
			return "", false
		}
	}
	return name, true
}

// read reads a file of the archive within the limits.
func (a *archive) read(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxFileBytes || int64(f.UncompressedSize64) > a.budget.left {
		return nil, ErrTooLarge
	}
	data, err := zipsafe.ReadAll(f, min(maxFileBytes, a.budget.left))
	switch {
	case errors.Is(err, zipsafe.ErrTooLarge):
		return nil, ErrTooLarge
	case err != nil:
		return nil, ErrNotExport
	}
	a.budget.left -= int64(len(data))
	return data, nil
}

// readName reads the file with the name, or gives nil when there is none.
func (a *archive) readName(name string) ([]byte, error) {
	f := a.byName[name]
	if f == nil {
		return nil, nil
	}
	return a.read(f)
}

// image reads a picture of a recipe. It gives nil for a file that is not
// there, is too large or is not a picture: a recipe without its picture is
// still a recipe.
func (a *archive) image(name string) []byte {
	f := a.byName[name]
	if f == nil || f.UncompressedSize64 > MaxImageBytes {
		return nil
	}
	data, err := a.read(f)
	if err != nil || !isImage(data) {
		return nil
	}
	return data
}

// nested opens a zip file in the archive.
func (a *archive) nested(f *zip.File) (*archive, error) {
	data, err := a.read(f)
	if err != nil {
		return nil, err
	}
	return openArchive(bytes.NewReader(data), int64(len(data)), a.budget)
}

// withExt gives the files whose names end with the extension, in a folder
// or not.
func (a *archive) withExt(ext string) []*zip.File {
	var out []*zip.File
	for _, f := range a.files {
		if strings.EqualFold(path.Ext(f.Name), ext) {
			out = append(out, f)
		}
	}
	return out
}

// inside gives the name of a file that a document of the archive links
// to, relative to the folder of the document. It is empty for a link that
// leaves the archive or is a web address.
func inside(dir, link string) string {
	link = strings.TrimSpace(strings.ReplaceAll(link, "\\", "/"))
	if link == "" || scheme.MatchString(link) || strings.HasPrefix(link, "/") {
		return ""
	}
	name := path.Clean(path.Join(dir, link))
	if name == "." || name == ".." || strings.HasPrefix(name, "../") {
		return ""
	}
	return name
}

// scheme matches a link with a scheme, such as a web address.
var scheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:`)

func isImage(data []byte) bool { return len(data) > 0 && media.IsImage(data) }
