// Package doctext gets the plain text of a document that a person
// uploads: PDF, DOCX, ODT, RTF, HTML, Markdown and plain text. The text is
// the input for a reader that makes a recipe from it.
//
// A PDF needs pdftotext from poppler-utils. The other formats are read in Go.
package doctext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

var (
	// ErrUnsupported means the package does not read this kind of file.
	ErrUnsupported = errors.New("doctext: this kind of file is not supported")
	// ErrUnreadable means the file is damaged or is not what its name says.
	ErrUnreadable = errors.New("doctext: the file could not be read")
	// ErrNoText means the file has no text, or too little to be a recipe.
	// A PDF of scanned pages is such a file.
	ErrNoText = errors.New("doctext: the file has no readable text")
	// ErrTooLarge means the file is over MaxFileBytes.
	ErrTooLarge = errors.New("doctext: the file is too large")
	// ErrNoPDFTool means pdftotext is not installed.
	ErrNoPDFTool = errors.New("doctext: pdftotext is not installed")
)

const (
	// MaxFileBytes is the largest document.
	MaxFileBytes = 50 << 20
	// MaxTextBytes is the most text that Text gives. More text is cut off.
	MaxTextBytes = 1 << 20
	// MinTextBytes is the least text that can be a recipe.
	MinTextBytes = 20
	// maxXML is the largest XML file inside a DOCX or ODT file.
	maxXML = 64 << 20
	// maxPDFPages is the number of pages that are read from a PDF.
	maxPDFPages = 200
	pdfTimeout  = 60 * time.Second
)

// Extensions are the file extensions that Text reads, without the dot.
var Extensions = []string{"pdf", "docx", "odt", "rtf", "html", "htm", "md", "txt"}

// Extension gives the extension of a file name in lower case, without the dot.
func Extension(fileName string) string {
	return strings.ToLower(strings.TrimPrefix(path.Ext(fileName), "."))
}

// Supported tells if Text reads a file with this name.
func Supported(fileName string) bool {
	ext := Extension(fileName)
	for _, e := range Extensions {
		if e == ext {
			return true
		}
	}
	return false
}

// Reader gets the text of documents.
type Reader struct {
	pdftotext string
}

// New returns a Reader. It finds pdftotext on the PATH.
func New() *Reader {
	p, _ := exec.LookPath("pdftotext")
	return &Reader{pdftotext: p}
}

// CanReadPDF tells if pdftotext is installed.
func (r *Reader) CanReadPDF() bool { return r.pdftotext != "" }

// Text gives the text of a document. The extension of the file name
// selects the reader.
func (r *Reader) Text(ctx context.Context, fileName string, data []byte) (string, error) {
	if len(data) > MaxFileBytes {
		return "", ErrTooLarge
	}
	var (
		text string
		err  error
	)
	switch Extension(fileName) {
	case "pdf":
		text, err = r.pdf(ctx, data)
	case "docx":
		text, err = docx(data)
	case "odt":
		text, err = odt(data)
	case "rtf":
		text, err = rtf(data)
	case "html", "htm":
		text, err = htmlText(data)
	case "md", "txt":
		text, err = plain(data)
	default:
		return "", ErrUnsupported
	}
	if err != nil {
		return "", err
	}
	text = tidy(text)
	if len(strings.TrimSpace(text)) < MinTextBytes {
		return "", ErrNoText
	}
	return text, nil
}

// pdf runs pdftotext on the file. The program reads a file that people
// send, so it gets a time limit and its output has a size limit.
func (r *Reader) pdf(ctx context.Context, data []byte) (string, error) {
	if r.pdftotext == "" {
		return "", ErrNoPDFTool
	}
	if !bytes.HasPrefix(bytes.TrimLeft(data[:min(len(data), 1024)], "\x00\t\n\f\r \xef\xbb\xbf"), []byte("%PDF-")) {
		return "", ErrUnreadable
	}
	f, err := os.CreateTemp("", "mealie-doc-*.pdf")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, pdfTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.pdftotext, "-q", "-enc", "UTF-8", "-nopgbrk", "-l", fmt.Sprint(maxPDFPages), f.Name(), "-")
	out := &limited{max: MaxTextBytes}
	cmd.Stdout = out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("%w: pdftotext: %v", ErrUnreadable, ctx.Err())
		}
		return "", fmt.Errorf("%w: pdftotext: %v", ErrUnreadable, err)
	}
	return out.buf.String(), nil
}

// limited keeps the first max bytes and drops the rest.
type limited struct {
	buf bytes.Buffer
	max int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

// plain gives the text of a text file. A file that is not UTF-8 is read
// as UTF-16 when it starts with a byte order mark, and else as Windows-1252.
func plain(data []byte) (string, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}), bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(data)
		if err != nil {
			return "", ErrUnreadable
		}
		return string(out), nil
	case utf8.Valid(data):
		return string(data), nil
	}
	out, err := charmap.Windows1252.NewDecoder().Bytes(data)
	if err != nil {
		return "", ErrUnreadable
	}
	return string(out), nil
}

// tidy makes the text regular: one kind of line end, no spaces at the end
// of a line, at most one empty line between paragraphs, and at most
// MaxTextBytes.
func tidy(text string) string {
	text = strings.ToValidUTF8(text, "")
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\x00", "", string(rune(0xfeff)), "", "\f", "\n", string(rune(0xa0)), " ").Replace(text)
	var b strings.Builder
	empty := 0
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			empty++
			continue
		}
		if b.Len() > 0 {
			if empty > 0 {
				b.WriteByte('\n')
			}
			b.WriteByte('\n')
		}
		empty = 0
		if b.Len()+len(line) > MaxTextBytes {
			room := MaxTextBytes - b.Len()
			for room > 0 && !utf8.RuneStart(line[room]) {
				room--
			}
			b.WriteString(line[:room])
			break
		}
		b.WriteString(line)
	}
	return b.String()
}
