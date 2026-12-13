package recipezip

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/zipsafe"
)

// The limits of an archive that the server reads. A zip file can say that
// a small file is small and then give much more data, so each limit is
// checked while the file is read.
const (
	// MaxArchiveBytes is the largest archive.
	MaxArchiveBytes = 256 << 20
	maxEntries      = 200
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

// Open reads the document of an archive. It reads archives that this
// package wrote and the recipe zip files of Mealie 3, which have the
// recipe as <slug>.json and the picture as original.webp.
func Open(r io.ReaderAt, size int64) (*Archive, error) {
	if size > MaxArchiveBytes {
		return nil, ErrTooLarge
	}
	zr, err := zipsafe.NewReader(r, size, maxEntries)
	if err != nil {
		return nil, zipErr(err)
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

// zipErr gives the error of this package for an error of the zip reader.
func zipErr(err error) error {
	if errors.Is(err, zipsafe.ErrTooLarge) {
		return ErrTooLarge
	}
	return fmt.Errorf("%w: %v", ErrNotRecipe, err)
}

func open(f *zip.File, limit int64) (io.ReadCloser, error) {
	if f == nil {
		return nil, errors.New("recipezip: the archive does not have the file")
	}
	return zipsafe.Open(f, limit)
}

func readAll(f *zip.File, limit int64) ([]byte, error) {
	data, err := zipsafe.ReadAll(f, limit)
	if err != nil {
		return nil, zipErr(err)
	}
	return data, nil
}
