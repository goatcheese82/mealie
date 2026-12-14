package doctext

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"image/jpeg"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

func file(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func text(t *testing.T, name string, data []byte) string {
	t.Helper()
	got, err := New().Text(context.Background(), name, data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return got
}

func TestDOCX(t *testing.T) {
	// python-docx made the file: headings, a list, a table and a paragraph with a tab and a line break.
	got := text(t, "Pancakes.DOCX", file(t, "pancakes.docx"))
	want := strings.Join([]string{
		"Grandma's Pancakes", "Thin pancakes for a slow Sunday — crêpes, really.", "Ingredients",
		"250 g flour", "3 eggs", "½ l milk", "a pinch of salt",
		"Prep", "15 minutes", "Cook", "20 minutes",
		"Steps", "Mix the flour and the eggs.\tThen add the milk.", "Rest the batter.",
	}, "\n")
	if got != want {
		t.Fatalf("text:\n%q\nwant:\n%q", got, want)
	}
}

func TestODT(t *testing.T) {
	// odfpy made the file: a heading, a list, a table and a paragraph with spaces, a tab and a line break.
	got := text(t, "pancakes.odt", file(t, "pancakes.odt"))
	want := strings.Join([]string{
		"Grandma's Pancakes", "Thin pancakes for a slow Sunday — crêpes, really.",
		"250 g flour", "3 eggs", "½ l milk",
		"Prep", "15 minutes", "Cook", "20 minutes",
		"Mix the flour   and the eggs.\tThen add the milk.", "Rest the batter.",
	}, "\n")
	if got != want {
		t.Fatalf("text:\n%q\nwant:\n%q", got, want)
	}
}

func officeFile(t *testing.T, name, xml string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create(name)
	_, _ = f.Write([]byte(xml))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOfficeDetails(t *testing.T) {
	const w = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`
	docx := officeFile(t, "word/document.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document `+w+`><w:body>
		<w:p><w:r><w:t>Kept text of the recipe</w:t></w:r><w:del><w:r><w:delText>deleted words</w:delText></w:r></w:del></w:p>
		<w:p><w:r><w:instrText>HYPERLINK "x"</w:instrText></w:r><w:r><w:t xml:space="preserve">a &amp; b &lt;c&gt; </w:t></w:r><w:r><w:t>end</w:t></w:r></w:p>
		</w:body></w:document>`)
	if got, want := text(t, "a.docx", docx), "Kept text of the recipe\na & b <c> end"; got != want {
		t.Errorf("docx: %q, want %q", got, want)
	}
	const ns = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/"`
	odt := officeFile(t, "content.xml", `<?xml version="1.0" encoding="UTF-8"?><office:document-content `+ns+`><office:body><office:text>
		<text:tracked-changes><text:changed-region><text:deletion><text:p>removed paragraph</text:p></text:deletion></text:changed-region></text:tracked-changes>
		<text:p>Kept text <text:span>of the</text:span> recipe<office:annotation><dc:creator>Ben</dc:creator><text:p>a comment</text:p></office:annotation>.</text:p>
		<text:h>Second heading here</text:h>
		</office:text></office:body></office:document-content>`)
	if got, want := text(t, "a.odt", odt), "Kept text of the recipe.\nSecond heading here"; got != want {
		t.Errorf("odt: %q, want %q", got, want)
	}
}

func TestRTF(t *testing.T) {
	got := text(t, "pancakes.rtf", file(t, "pancakes.rtf"))
	want := strings.Join([]string{
		"Grandma’s Pancakes", "Thin pancakes — crêpes, really. Café style.",
		"250 g flour", "3 eggs", "½ l milk", "{braces} and a back\\slash\ttabbed", "Emoji 😉 done", "Fry each pancake.",
	}, "\n")
	if got != want {
		t.Fatalf("text:\n%q\nwant:\n%q", got, want)
	}
	for name, tc := range map[string]struct{ in, want string }{
		"code page 1251":  {`{\rtf1\ansi\ansicpg1251 \'cf\'f0\'e8\'e2\'e5\'f2, this is Russian text}`, "Привет, this is Russian text"},
		"shift-jis":       {`{\rtf1\ansi\ansicpg932 \'93\'fa\'96\'7b and more text to read here}`, "日本 and more text to read here"},
		"binary data":     {"{\\rtf1 before the data {\\pict\\bin5 }{}{\x00} after the data}", "before the data  after the data"},
		"uc2":             {`{\rtf1\uc2 a\u233 ??b and some more text to read}`, "aéb and some more text to read"},
		"uc0":             {`{\rtf1\uc0 a\u233 b and some more text to read}`, "aéb and some more text to read"},
		"not closed":      {`{\rtf1 the file stops in the middle {\b of a group`, "the file stops in the middle of a group"},
		"symbols":         {`{\rtf1 one\~two\_three\-four\ldblquote q\rdblquote\bullet  and more}`, "one two-threefour“q”• and more"},
		"line end is par": {"{\\rtf1 first line of text\\\nsecond line of text}", "first line of text\nsecond line of text"},
	} {
		if got := text(t, "a.rtf", []byte(tc.in)); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestHTML(t *testing.T) {
	page := `<!DOCTYPE html><html><head><title>Not in the text</title><style>p{color:red}</style>
		<script>var x = "<p>not text</p>";</script></head><body>
		<nav><a href="/">Home</a> <a href="/r">Recipes</a></nav>
		<h1>Grandma&rsquo;s   Pancakes</h1>
		<p>Thin <b>pancakes</b>, for a
		   slow Sunday.</p>
		<ul><li>250 g flour</li><li>3 eggs</li></ul>
		<table><tr><td>Prep</td><td>15 minutes</td></tr></table>
		<script type="application/ld+json">{"@type":"Recipe"}</script><noscript>Turn on scripts</noscript>
		<p>Mix.<br>Fry.</p><svg><text>drawing</text></svg></body></html>`
	want := strings.Join([]string{
		"Home Recipes", "Grandma’s Pancakes", "Thin pancakes, for a slow Sunday.", "250 g flour", "3 eggs",
		"Prep 15 minutes", "Mix.", "Fry.",
	}, "\n")
	got := text(t, "page.html", []byte(page))
	if got != want {
		t.Fatalf("text:\n%q\nwant:\n%q", got, want)
	}
	// A page in another encoding tells it in a meta element.
	latin := append([]byte(`<html><head><meta charset="iso-8859-1"></head><body><p>Cr`), 0xea)
	latin = append(latin, []byte(`pes for breakfast today</p></body></html>`)...)
	if got := text(t, "page.htm", latin); got != "Crêpes for breakfast today" {
		t.Errorf("latin page: %q", got)
	}
	if got, err := HTMLText([]byte("<p>Hi</p>")); err != nil || got != "Hi" {
		t.Errorf("HTMLText: %q %v", got, err)
	}
}

func TestPlain(t *testing.T) {
	const recipe = "Crêpes\r\n\r\n\r\n\r\n250 g flour   \r\n3 eggs\r\n"
	const want = "Crêpes\n\n250 g flour\n3 eggs"
	utf16le := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(recipe)) {
		utf16le = append(utf16le, byte(u), byte(u>>8))
	}
	for name, data := range map[string][]byte{
		"utf-8":          []byte(recipe),
		"utf-8 with BOM": append([]byte{0xef, 0xbb, 0xbf}, recipe...),
		"utf-16":         utf16le,
		"windows-1252":   []byte(strings.Replace(recipe, "ê", "\xea", 1)),
	} {
		if got := text(t, "recipe.txt", data); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got := text(t, "README.md", []byte("# Pancakes\n\n- 250 g flour\n- 3 eggs\n")); got != "# Pancakes\n\n- 250 g flour\n- 3 eggs" {
		t.Errorf("markdown: %q", got)
	}
}

func TestPDF(t *testing.T) {
	r := New()
	if !r.CanReadPDF() {
		if _, err := r.Text(context.Background(), "a.pdf", file(t, "pancakes.pdf")); !errors.Is(err, ErrNoPDFTool) {
			t.Fatalf("without pdftotext: %v", err)
		}
		if os.Getenv("MEALIE_REQUIRE_PDFTOTEXT") != "" {
			t.Fatal("pdftotext is not installed")
		}
		t.Skip("pdftotext is not installed")
	}
	// fpdf2 made the files. The first has two pages of text.
	// Versions of pdftotext put empty lines in different places, so the test
	// compares the lines that have text.
	var lines []string
	for _, line := range strings.Split(text(t, "pancakes.pdf", file(t, "pancakes.pdf")), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	got := strings.Join(lines, "\n")
	want := strings.Join([]string{
		"Grandma's Pancakes", "Thin pancakes for a slow Sunday.", "250 g flour", "3 eggs", "500 ml milk",
		"Mix the flour and the eggs. Then add the milk.", "Fry each pancake for 2 minutes.",
	}, "\n")
	if got != want {
		t.Fatalf("text:\n%q\nwant:\n%q", got, want)
	}
	// A page without text, as a scan is.
	if _, err := r.Text(context.Background(), "scan.pdf", file(t, "scan.pdf")); !errors.Is(err, ErrNoText) {
		t.Errorf("scan: %v", err)
	}
	half := file(t, "pancakes.pdf")
	if _, err := r.Text(context.Background(), "half.pdf", half[:len(half)/3]); !errors.Is(err, ErrUnreadable) && !errors.Is(err, ErrNoText) {
		t.Errorf("a PDF that is cut off: %v", err)
	}
	if _, err := r.Text(context.Background(), "fake.pdf", []byte("this is not a PDF file at all")); !errors.Is(err, ErrUnreadable) {
		t.Errorf("not a PDF: %v", err)
	}
}

func TestErrors(t *testing.T) {
	r := New()
	ctx := context.Background()
	for name, tc := range map[string]struct {
		file string
		data []byte
		want error
	}{
		"unknown kind":      {"recipe.xlsx", []byte("data"), ErrUnsupported},
		"no extension":      {"recipe", []byte("a recipe with enough text in it"), ErrUnsupported},
		"old word file":     {"recipe.doc", []byte("data"), ErrUnsupported},
		"short text":        {"a.txt", []byte("  too short  \n"), ErrNoText},
		"empty":             {"a.txt", nil, ErrNoText},
		"docx is text":      {"a.docx", []byte("this is not a zip file"), ErrUnreadable},
		"docx is other zip": {"a.docx", officeFile(t, "content.xml", "<a/>"), ErrUnreadable},
		"odt is other zip":  {"a.odt", officeFile(t, "word/document.xml", "<a/>"), ErrUnreadable},
		"docx without text": {"a.docx", officeFile(t, "word/document.xml", `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"/>`), ErrNoText},
		"rtf is text":       {"a.rtf", []byte("this is plain text and not rich text"), ErrUnreadable},
		"too large":         {"a.txt", make([]byte, MaxFileBytes+1), ErrTooLarge},
	} {
		if _, err := r.Text(ctx, tc.file, tc.data); !errors.Is(err, tc.want) {
			t.Errorf("%s: error %v, want %v", name, err, tc.want)
		}
	}
	for name, want := range map[string]bool{"a.PDF": true, "b.docx": true, "c.htm": true, "d.doc": false, "e": false, "f.tar.gz": false, "g.Md": true} {
		if Supported(name) != want {
			t.Errorf("Supported(%q) = %v", name, !want)
		}
	}
}

func TestLimits(t *testing.T) {
	// A long text is cut at the limit, at a character boundary.
	long := strings.Repeat("crêpes and pancakes for all\n", MaxTextBytes/20)
	got := text(t, "long.txt", []byte(long))
	if len(got) > MaxTextBytes || len(got) < MaxTextBytes-64 || !strings.HasPrefix(got, "crêpes") || strings.ToValidUTF8(got, "") != got {
		t.Fatalf("long text: %d bytes", len(got))
	}
	// A small DOCX file that unpacks to very much XML is refused.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("word/document.xml")
	chunk := bytes.Repeat([]byte(" "), 1<<20)
	for range maxXML>>20 + 1 {
		_, _ = f.Write(chunk)
	}
	_ = zw.Close()
	if buf.Len() > 1<<20 {
		t.Fatalf("the test file is %d bytes", buf.Len())
	}
	if _, err := New().Text(context.Background(), "bomb.docx", buf.Bytes()); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("bomb: %v", err)
	}
}

func FuzzRTF(f *testing.F) {
	seed, _ := os.ReadFile("testdata/pancakes.rtf")
	f.Add(seed)
	f.Add([]byte(`{\rtf1\uc1\u-10179\'3f\bin999999999 x`))
	f.Add([]byte(`{\rtf1\'`))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, _ := rtf(data)
		_ = tidy(out)
	})
}

func FuzzHTML(f *testing.F) {
	f.Add([]byte("<p>Hi<script>x</script><br/>"))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, _ := htmlText(data)
		_ = tidy(out)
	})
}

func TestPDFPages(t *testing.T) {
	r := New()
	if !r.CanDrawPDF() {
		if _, err := r.PDFPages(context.Background(), file(t, "scan.pdf"), 3); !errors.Is(err, ErrNoPageTool) {
			t.Fatalf("without pdftoppm: %v", err)
		}
		if os.Getenv("MEALIE_REQUIRE_PDFTOTEXT") != "" {
			t.Fatal("pdftoppm is not installed")
		}
		t.Skip("pdftoppm is not installed")
	}
	// The file has two pages. Each picture is a JPEG with a long side of 2000 pixels.
	pages, err := r.PDFPages(context.Background(), file(t, "pancakes.pdf"), 5)
	if err != nil || len(pages) != 2 {
		t.Fatalf("%d pages, %v", len(pages), err)
	}
	for i, p := range pages {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(p))
		if err != nil || max(cfg.Width, cfg.Height) != 2000 {
			t.Errorf("page %d: %dx%d, %v", i+1, cfg.Width, cfg.Height, err)
		}
	}
	if pages, err := r.PDFPages(context.Background(), file(t, "pancakes.pdf"), 1); err != nil || len(pages) != 1 {
		t.Fatalf("first page only: %d pages, %v", len(pages), err)
	}
	if _, err := r.PDFPages(context.Background(), []byte("this is not a PDF file at all"), 1); !errors.Is(err, ErrUnreadable) {
		t.Errorf("not a PDF: %v", err)
	}
	if _, err := r.PDFPages(context.Background(), []byte("%PDF-1.7 and then nothing of use"), 1); !errors.Is(err, ErrUnreadable) {
		t.Errorf("a broken PDF: %v", err)
	}
}
