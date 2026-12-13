package zipsafe

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

// archive makes a zip file with one entry for each name. Each entry holds body.
func archive(t *testing.T, body string, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestNewReader(t *testing.T) {
	data := archive(t, "hello", "a.txt", "b.txt")
	zr, err := NewReader(bytes.NewReader(data), int64(len(data)), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("entries: %d", len(zr.File))
	}
	if _, err := NewReader(bytes.NewReader(data), int64(len(data)), 1); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("one entry too many: %v", err)
	}
}

func TestNewReaderRefuses(t *testing.T) {
	good := archive(t, "hello", "a.txt")
	// The end record says 0xffff entries, as a zip64 file does.
	many := bytes.Clone(good)
	at := bytes.LastIndex(many, []byte{'P', 'K', 5, 6})
	many[at+10], many[at+11] = 0xff, 0xff
	// The end record says that the list of entries has 16 MiB.
	wide := bytes.Clone(good)
	wide[at+14] = 0xff

	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"empty", nil, ErrNotZip},
		{"short", []byte("PK"), ErrNotZip},
		{"text", []byte(strings.Repeat("not a zip file ", 10)), ErrNotZip},
		{"cut", good[:len(good)-30], ErrNotZip},
		{"zip64 count", many, ErrTooLarge},
		{"large directory", wide, ErrTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := NewReader(bytes.NewReader(c.data), int64(len(c.data)), 10)
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

func TestReadAll(t *testing.T) {
	data := archive(t, "0123456789", "a.txt")
	zr, err := NewReader(bytes.NewReader(data), int64(len(data)), 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		limit int64
		want  error
	}{{9, ErrTooLarge}, {10, nil}, {11, nil}, {0, ErrTooLarge}} {
		t.Run(fmt.Sprint(c.limit), func(t *testing.T) {
			got, err := ReadAll(zr.File[0], c.limit)
			if !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
			if c.want == nil && string(got) != "0123456789" {
				t.Fatalf("data: %q", got)
			}
		})
	}
}

// An entry that says it is small and then gives much more data stops at the limit.
func TestReadAllStopsABomb(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("zeros")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(make([]byte, 8<<20)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	if len(data) > 64<<10 {
		t.Fatalf("the test file did not compress: %d bytes", len(data))
	}
	zr, err := NewReader(bytes.NewReader(data), int64(len(data)), 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAll(zr.File[0], 1<<20); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestOpenEmptyEntry(t *testing.T) {
	data := archive(t, "", "empty")
	zr, err := NewReader(bytes.NewReader(data), int64(len(data)), 10)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadAll(zr.File[0], 0)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %q, %v", got, err)
	}
}
