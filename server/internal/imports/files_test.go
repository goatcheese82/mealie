package imports

import (
	"errors"
	"strings"
	"testing"

	"github.com/goatcheese82/mealie/server/internal/aiimport"
)

func TestKindOf(t *testing.T) {
	jpg := []byte("\xFF\xD8\xFF\xE0 the rest of a photo")
	png := []byte("\x89PNG\r\n\x1a\n the rest of a picture")
	text := []byte("250 g flour and 3 eggs")
	all := aiimport.Abilities{Pages: true, Photos: true, Documents: []string{"pdf", "docx", "txt"}}
	big := func(n int) []byte { return append([]byte("\xFF\xD8\xFF\xE0"), make([]byte, n)...) }
	photos := func(n int) []Upload {
		out := make([]Upload, n)
		for i := range out {
			out[i] = Upload{Name: "p.jpg", Data: jpg}
		}
		return out
	}
	cases := []struct {
		name    string
		uploads []Upload
		can     aiimport.Abilities
		want    string
		err     error
	}{
		{"one photo", photos(1), all, KindImages, nil},
		{"ten photos", photos(10), all, KindImages, nil},
		{"eleven photos", photos(11), all, "", ErrTooMany},
		// What a file is, is in its first bytes. Its name can say something else.
		{"a photo with the name of a document", []Upload{{Name: "scan.pdf", Data: png}}, all, KindImages, nil},
		{"a document with the name of a photo", []Upload{{Name: "notes.jpg", Data: text}}, all, "", ErrFileType},
		{"a photo that is too large", []Upload{{Name: "p.jpg", Data: big(aiimport.MaxImageBytes)}}, all, "", ErrFileTooLarge},
		{"photos without an image model", photos(2), aiimport.Abilities{Pages: true, Documents: []string{"txt"}}, "", ErrAIOff},
		{"a document", []Upload{{Name: "Recipe.TXT", Data: text}}, all, KindDocument, nil},
		{"a document without a model", []Upload{{Name: "recipe.txt", Data: text}}, aiimport.Abilities{Documents: []string{}}, "", ErrAIOff},
		{"a PDF on a server without pdftotext", []Upload{{Name: "recipe.pdf", Data: []byte("%PDF-1.7")}}, aiimport.Abilities{Pages: true, Documents: []string{"txt"}}, "", ErrFileType},
		{"a kind that no reader knows", []Upload{{Name: "recipe.pages", Data: text}}, all, "", ErrFileType},
		{"a file without an extension", []Upload{{Name: "recipe", Data: text}}, all, "", ErrFileType},
		{"two documents", []Upload{{Name: "a.txt", Data: text}, {Name: "b.txt", Data: text}}, all, "", ErrMixedFiles},
		{"a photo and a document", []Upload{{Name: "a.jpg", Data: jpg}, {Name: "b.txt", Data: text}}, all, "", ErrMixedFiles},
		{"an empty file", []Upload{{Name: "a.txt", Data: nil}}, all, KindDocument, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := kindOf(c.uploads, c.can)
			if got != c.want || !errors.Is(err, c.err) {
				t.Fatalf("got %q, %v; want %q, %v", got, err, c.want, c.err)
			}
		})
	}
}

// The name of a file in the folder of its item is a number, so a name
// from a person is never part of a path.
func TestFileName(t *testing.T) {
	for i := range 12 {
		if name := fileName(i); len(name) != 2 || strings.ContainsAny(name, `/\.`) {
			t.Errorf("fileName(%d) = %q", i, name)
		}
	}
}
