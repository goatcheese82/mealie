package mail

import (
	"strings"
	"testing"
	"time"
)

func TestFormatStripsHeaderInjection(t *testing.T) {
	out := string(Format("a@b.c", Message{To: "x@y.z\r\nBcc: evil@e.com", Subject: "Hi\nBcc: e", Body: "line1\nline2"}, time.Unix(0, 0)))
	if strings.Contains(out, "\r\nBcc:") {
		t.Fatalf("header injection: %q", out)
	}
	if !strings.Contains(out, "line1\r\nline2") {
		t.Fatalf("body line endings: %q", out)
	}
}
