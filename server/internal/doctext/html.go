package doctext

import (
	"bytes"
	"io"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// htmlSkipped are elements whose content is not text for a reader.
var htmlSkipped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true, atom.Svg: true,
	atom.Head: true, atom.Iframe: true, atom.Object: true, atom.Select: true, atom.Textarea: true,
}

// htmlBlocks are elements that start on a new line.
var htmlBlocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Br: true, atom.Li: true, atom.Tr: true, atom.H1: true, atom.H2: true,
	atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true, atom.Section: true, atom.Article: true,
	atom.Ul: true, atom.Ol: true, atom.Table: true, atom.Header: true, atom.Footer: true, atom.Blockquote: true,
	atom.Pre: true, atom.Dd: true, atom.Dt: true, atom.Dl: true, atom.Hr: true, atom.Main: true, atom.Aside: true,
	atom.Nav: true, atom.Figure: true, atom.Figcaption: true, atom.Details: true, atom.Summary: true, atom.Form: true,
}

// HTMLText gives the text that a person sees on an HTML page, one block
// on each line. Scripts, styles and the head of the page are left out.
func HTMLText(page []byte) (string, error) {
	text, err := htmlText(page)
	if err != nil {
		return "", err
	}
	return tidy(text), nil
}

func htmlText(page []byte) (string, error) {
	// The page tells its encoding in a meta element, or it is UTF-8.
	r, err := charset.NewReader(bytes.NewReader(page), "")
	if err != nil {
		r = bytes.NewReader(page)
	}
	z := html.NewTokenizer(r)
	var b strings.Builder
	skip := 0
	// atStart is true at the start of a line. space is true when a space
	// waits for the next word, so a line never ends with a space.
	atStart, space := true, false
	line := func() {
		space = false
		if !atStart {
			b.WriteByte('\n')
			atStart = true
		}
	}
	word := func(text string) {
		if space && !atStart {
			b.WriteByte(' ')
		}
		b.WriteString(text)
		atStart, space = false, false
	}
	for b.Len() < MaxTextBytes*2 {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if z.Err() == io.EOF {
				return b.String(), nil
			}
			return "", ErrUnreadable
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := z.TagName()
			a := atom.Lookup(name)
			if htmlSkipped[a] {
				// A skipped element that closes itself, such as a script
				// element in XHTML, has no content.
				if tt != html.SelfClosingTagToken {
					skip++
				}
				continue
			}
			if skip > 0 {
				continue
			}
			switch {
			case htmlBlocks[a]:
				line()
			case a == atom.Td || a == atom.Th:
				space = true
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			a := atom.Lookup(name)
			if htmlSkipped[a] {
				if skip > 0 {
					skip--
				}
				continue
			}
			if skip == 0 && htmlBlocks[a] {
				line()
			}
		case html.TextToken:
			if skip > 0 {
				continue
			}
			// Line ends and many spaces in the source are one space on the page.
			raw := string(z.Text())
			if raw == "" {
				continue
			}
			text := strings.Join(strings.Fields(raw), " ")
			if isSpace(raw[0]) {
				space = true
			}
			if text != "" {
				word(text)
				space = isSpace(raw[len(raw)-1])
			}
		}
	}
	return b.String(), nil
}

func isSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\t' || c == '\r' || c == '\f' }
