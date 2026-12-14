package doctext

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/zipsafe"
)

// maxOfficeEntries is the most entries of a DOCX or ODT file. A document
// with many pictures has some hundreds.
const maxOfficeEntries = 5000

// part opens one XML file of an office document, which is a zip file.
func part(data []byte, name string) (io.ReadCloser, error) {
	zr, err := zipsafe.NewReader(bytes.NewReader(data), int64(len(data)), maxOfficeEntries)
	if err != nil {
		return nil, officeErr(err)
	}
	var found *zip.File
	for _, f := range zr.File {
		if f.Name == name {
			found = f
			break
		}
	}
	if found == nil {
		return nil, ErrUnreadable
	}
	rc, err := zipsafe.Open(found, maxXML)
	return rc, officeErr(err)
}

func officeErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, zipsafe.ErrTooLarge):
		return ErrTooLarge
	}
	return ErrUnreadable
}

// walk reads XML and calls the functions for each element and each text.
// The XML decoder of Go does not load external entities.
func walk(r io.Reader, start func(space, name string, attrs []xml.Attr), end func(space, name string), chars func(text string)) error {
	dec := xml.NewDecoder(r)
	dec.Strict = false
	// Some writers name an encoding that Go does not have. The files are UTF-8.
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return officeErr(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			start(t.Name.Space, t.Name.Local, t.Attr)
		case xml.EndElement:
			end(t.Name.Space, t.Name.Local)
		case xml.CharData:
			chars(string(t))
		}
	}
}

const wordSpace = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"

// docx gives the text of a Word document: its paragraphs, also those in
// tables, in the order of the document. Text that a tracked change
// deleted is left out.
func docx(data []byte) (string, error) {
	rc, err := part(data, "word/document.xml")
	if err != nil {
		return "", err
	}
	defer rc.Close()
	var b strings.Builder
	inText := 0
	err = walk(rc, func(space, name string, _ []xml.Attr) {
		if space != wordSpace {
			return
		}
		switch name {
		case "t":
			inText++
		case "tab":
			b.WriteByte('\t')
		case "br", "cr":
			b.WriteByte('\n')
		}
	}, func(space, name string) {
		if space != wordSpace {
			return
		}
		switch name {
		case "t":
			inText--
		case "p":
			b.WriteByte('\n')
		}
	}, func(text string) {
		if inText > 0 && b.Len() < MaxTextBytes*2 {
			b.WriteString(text)
		}
	})
	return b.String(), err
}

const (
	odfText   = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"
	odfOffice = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
)

// odt gives the text of an OpenDocument text: its paragraphs and
// headings, also those in tables and lists. Comments and the record of
// tracked changes are left out.
func odt(data []byte) (string, error) {
	rc, err := part(data, "content.xml")
	if err != nil {
		return "", err
	}
	defer rc.Close()
	var b strings.Builder
	inPara, skip := 0, 0
	hidden := func(space, name string) bool {
		return (space == odfOffice && name == "annotation") || (space == odfText && name == "tracked-changes")
	}
	err = walk(rc, func(space, name string, attrs []xml.Attr) {
		if hidden(space, name) {
			skip++
		}
		if space != odfText || skip > 0 {
			return
		}
		switch name {
		case "p", "h":
			inPara++
		case "tab":
			b.WriteByte('\t')
		case "line-break":
			b.WriteByte('\n')
		case "s":
			// One element stands for c spaces.
			n := 1
			for _, a := range attrs {
				if a.Name.Local == "c" {
					if c, err := strconv.Atoi(a.Value); err == nil && c > 0 && c <= 1000 {
						n = c
					}
				}
			}
			b.WriteString(strings.Repeat(" ", n))
		}
	}, func(space, name string) {
		if hidden(space, name) {
			skip--
			return
		}
		if space == odfText && skip == 0 && (name == "p" || name == "h") {
			inPara--
			if inPara == 0 {
				b.WriteByte('\n')
			}
		}
	}, func(text string) {
		if inPara > 0 && skip == 0 && b.Len() < MaxTextBytes*2 {
			b.WriteString(text)
		}
	})
	return b.String(), err
}
