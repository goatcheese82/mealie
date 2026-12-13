package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "Usage: mealie-import") {
		t.Errorf("no file: code %d, %q", code, errOut.String())
	}
	errOut.Reset()
	if code := run([]string{"-help"}, &out, &errOut); code != 0 || !strings.Contains(errOut.String(), "-dry-run") {
		t.Errorf("-help: code %d, %q", code, errOut.String())
	}
	if code := run([]string{"-unknown", "x.zip"}, &out, &errOut); code != 2 {
		t.Errorf("unknown flag: code %d", code)
	}
	errOut.Reset()
	if code := run([]string{"/does/not/exist.zip"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "open the backup") {
		t.Errorf("a file that is not there: code %d, %q", code, errOut.String())
	}
	if out.Len() != 0 {
		t.Errorf("standard output: %q", out.String())
	}
}
