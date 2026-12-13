package recipezip

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/media"
)

// The limits of an archive that the server reads. A zip file can say that
// a small file is small and then give much more data, so each limit is
// checked while the file is read.
const (
	// MaxArchiveBytes is the largest archive.
	MaxArchiveBytes = 256 << 20
	maxEntries      = 200
	maxDirectory    = 1 << 20
	// MaxDocumentBytes is the largest recipe.json.
	MaxDocumentBytes = 4 << 20
	maxImage         = 20 << 20
	maxAsset         = 50 << 20
	maxAssets        = 50
)

// Write writes an archive. image is the picture of the recipe or nil.
// assets has one reader for each item of d.Assets.
func Write(w io.Writer, d Document, image io.Reader, assets []io.Reader) error {
	if len(assets) != len(d.Assets) {
		return fmt.Errorf("recipezip: %d assets and %d files", len(d.Assets), len(assets))
	}
	d.Format, d.Version, d.Image = Format, Version, ""
	if image != nil {
		d.Image = imageName
	}
	d.Assets = append([]Asset(nil), d.Assets...)
	for i := range d.Assets {
		// The number keeps two files with the same name apart.
		d.Assets[i].File = fmt.Sprintf("%s%02d-%s", assetDir, i+1, media.CleanFileName(d.Assets[i].FileName))
	}
	doc, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	add := func(name string, method uint16, src io.Reader) error {
		f, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			return err
		}
		_, err = io.Copy(f, src)
		return err
	}
	if err := add(documentName, zip.Deflate, bytes.NewReader(doc)); err != nil {
		return err
	}
	if image != nil {
		// WebP is compressed. A second compression only costs time.
		if err := add(imageName, zip.Store, image); err != nil {
			return err
		}
	}
	for i, src := range assets {
		if err := add(d.Assets[i].File, zip.Deflate, src); err != nil {
			return err
		}
	}
	return zw.Close()
}

// Archive is a recipe file that was opened.
type Archive struct {
	Document Document
	image    *zip.File
	assets   []*zip.File
}

// directory examines the end of a zip file before the zip reader makes
// an item in memory for each entry. It refuses a file with too many
// entries.
func directory(r io.ReaderAt, size int64) error {
	// The record is the last 22 bytes, or it is before a comment of at most 65535 bytes.
	const record, maxComment = 22, 65535
	n := min(size, int64(record+maxComment))
	if n < record {
		return ErrNotRecipe
	}
	tail := make([]byte, n)
	if _, err := r.ReadAt(tail, size-n); err != nil && err != io.EOF {
		return ErrNotRecipe
	}
	at := bytes.LastIndex(tail, []byte{'P', 'K', 5, 6})
	if at < 0 || at+record > len(tail) {
		return ErrNotRecipe
	}
	entries := binary.LittleEndian.Uint16(tail[at+10:])
	bytesOfDirectory := binary.LittleEndian.Uint32(tail[at+12:])
	// 0xffff means a zip64 file, which is for more entries or more bytes
	// than a recipe file can have.
	if entries > maxEntries || bytesOfDirectory > maxDirectory {
		return ErrTooLarge
	}
	return nil
}

// Open reads the document of an archive. It reads archives that this
// package wrote and the recipe zip files of Mealie 3, which have the
// recipe as <slug>.json and the picture as original.webp.
func Open(r io.ReaderAt, size int64) (*Archive, error) {
	if size > MaxArchiveBytes {
		return nil, ErrTooLarge
	}
	if err := directory(r, size); err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotRecipe, err)
	}
	if len(zr.File) > maxEntries {
		return nil, ErrTooLarge
	}
	files := map[string]*zip.File{}
	var doc, webp *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if _, dup := files[f.Name]; !dup {
			files[f.Name] = f
		}
		// Mealie 3 puts its two files at the top of the archive.
		if !strings.Contains(f.Name, "/") {
			switch strings.ToLower(path.Ext(f.Name)) {
			case ".json":
				if doc == nil {
					doc = f
				}
			case ".webp":
				if webp == nil {
					webp = f
				}
			}
		}
	}
	own := files[documentName] != nil
	if own {
		doc = files[documentName]
	}
	if doc == nil {
		return nil, ErrNotRecipe
	}
	data, err := readAll(doc, MaxDocumentBytes)
	if err != nil {
		return nil, err
	}
	d, err := ParseDocument(data)
	if err != nil {
		return nil, err
	}
	a := &Archive{Document: d}
	if own {
		a.image = files[d.Image]
	} else {
		a.image = webp
	}
	if len(a.Document.Assets) > maxAssets {
		a.Document.Assets = a.Document.Assets[:maxAssets]
	}
	for _, asset := range a.Document.Assets {
		// A missing file gives nil. The import then tells that the file was not attached.
		a.assets = append(a.assets, files[asset.File])
	}
	return a, nil
}

// HasImage tells if the archive has a picture.
func (a *Archive) HasImage() bool { return a.image != nil }

// Image opens the picture. The reader gives ErrTooLarge when the picture
// is over the limit.
func (a *Archive) Image() (io.ReadCloser, error) { return open(a.image, maxImage) }

// Asset opens the file of Document.Assets[i].
func (a *Archive) Asset(i int) (io.ReadCloser, error) {
	if i < 0 || i >= len(a.assets) || a.assets[i] == nil {
		return nil, fmt.Errorf("recipezip: the archive does not have the file of asset %d", i)
	}
	return open(a.assets[i], maxAsset)
}

func open(f *zip.File, limit int64) (io.ReadCloser, error) {
	if f == nil {
		return nil, fmt.Errorf("recipezip: the archive does not have the file")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	return &capped{rc: rc, left: limit}, nil
}

func readAll(f *zip.File, limit int64) ([]byte, error) {
	rc, err := open(f, limit)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotRecipe, err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		if err == ErrTooLarge {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrNotRecipe, err)
	}
	return data, nil
}

// capped reads at most left bytes and then gives ErrTooLarge if there is more.
type capped struct {
	rc   io.ReadCloser
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left <= 0 {
		var one [1]byte
		for {
			n, err := c.rc.Read(one[:])
			if n > 0 {
				return 0, ErrTooLarge
			}
			if err != nil {
				return 0, err
			}
		}
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.rc.Read(p)
	c.left -= int64(n)
	return n, err
}

func (c *capped) Close() error { return c.rc.Close() }
