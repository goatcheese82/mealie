package imports

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/scrape"
)

func TestPlan(t *testing.T) {
	long := "x" + strings.Repeat("é", 2000)
	rows := plan([]string{
		" https://example.com/a ",
		"",
		"Soup - https://example.com/b.",
		"https://example.com/a",
		"no address here",
		"   ",
		"www.example.com/c",
		"no address here",
		long,
	})
	got := []string{}
	for _, r := range rows {
		got = append(got, fmt.Sprintf("%d %s %s %s", r.Position, r.URL, r.Status, r.ErrorCode))
	}
	want := []string{
		"0 https://example.com/a pending ",
		"1 https://example.com/b pending ",
		"2 no address here failed bad_url",
		"3 https://www.example.com/c pending ",
	}
	if len(got) != 5 || strings.Join(got[:4], "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s\nwant:\n%s\nand one long line", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A long line is cut, and the cut does not leave half a character.
	if last := rows[4]; len(last.URL) > maxStoredURL || last.Status != Failed || !strings.HasPrefix(last.URL, "xééé") ||
		strings.ContainsRune(last.URL, '�') {
		t.Errorf("long line: %d bytes, status %s", len(last.URL), last.Status)
	}
	if rows := plan([]string{"", " "}); len(rows) != 0 {
		t.Errorf("empty lines made %d rows", len(rows))
	}
}

func TestClassify(t *testing.T) {
	tests := []struct {
		err    error
		code   string
		status int
	}{
		{errUserGone, CodeUserGone, 0},
		{scrape.ErrBadURL, CodeBadURL, 0},
		{fmt.Errorf("%w: 10.0.0.1", scrape.ErrBlocked), CodeBlocked, 0},
		{scrape.ErrNoRecipe, CodeNoRecipe, 0},
		{scrape.ErrEmpty, CodeNoRecipe, 0},
		{scrape.ErrTooLarge, CodeTooLarge, 0},
		{&scrape.FetchError{Status: 404}, CodeFetchFailed, 404},
		{&scrape.FetchError{Err: context.DeadlineExceeded}, CodeFetchFailed, 0},
		{&recipes.InvalidError{Msg: "the name is too long"}, CodeInvalid, 0},
		{errors.New("the database is away"), CodeInternal, 0},
	}
	for _, tt := range tests {
		if code, status := classify(tt.err); code != tt.code || status != tt.status {
			t.Errorf("classify(%v) = %q, %d; want %q, %d", tt.err, code, status, tt.code, tt.status)
		}
	}
}

func TestSummaryFinished(t *testing.T) {
	if (Summary{Total: 3, Done: 1, Failed: 1}).Finished() {
		t.Error("a batch with an address that waits is finished")
	}
	if !(Summary{Total: 3, Done: 1, Failed: 2}).Finished() {
		t.Error("a batch without an address that waits is not finished")
	}
}

func TestQuietLogger(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(quiet{slog.NewTextHandler(&buf, nil)}).With("part", "river").WithGroup("g")
	log.Info("job counts")
	log.Warn("slow job")
	log.Error("job failed")
	out := buf.String()
	if strings.Contains(out, "job counts") || !strings.Contains(out, "slow job") || !strings.Contains(out, "job failed") {
		t.Fatalf("log: %s", out)
	}
}
