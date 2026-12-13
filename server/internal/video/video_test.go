package video

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fake writes a program that stands in for yt-dlp. It writes its
// arguments to args.txt in its work folder and then runs the script.
func fake(t *testing.T, script string) *Reader {
	t.Helper()
	path := filepath.Join(t.TempDir(), "yt-dlp")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > args.txt\n" + script + "\n"
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Reader{ytdlp: path}
}

func args(t *testing.T, dir string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

const subtitles = `WEBVTT
Kind: captions
Language: en

NOTE
This block is a comment
with two lines.

00:00:00.000 --> 00:00:02.000 align:start position:0%
first we <00:00:00.500><c>mix</c> the flour

00:00:02.000 --> 00:00:04.000
first we mix the flour
then we add 3 eggs &amp; milk

2
00:00:04.000 --> 00:00:06.000
then we add 3 eggs &amp; milk
`

func TestSubtitleText(t *testing.T) {
	got := SubtitleText(string(rune(0xfeff)) + strings.ReplaceAll(subtitles, "\n", "\r\n"))
	if want := "first we mix the flour then we add 3 eggs & milk"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := SubtitleText("WEBVTT\n\n"); got != "" {
		t.Fatalf("an empty file: %q", got)
	}
}

func TestInfo(t *testing.T) {
	r := fake(t, `cat > video.info.json <<'JSON'
{"title": " Pancakes in 5 minutes ", "description": "250 g flour\n3 eggs", "thumbnail": "https://img.example/p.jpg", "duration": 300}
JSON
cat > video.fr.vtt <<'VTT'
WEBVTT

00:00:00.000 --> 00:00:02.000
on mélange la farine
VTT
`)
	r.cookies = "/config/cookies.txt"
	dir := t.TempDir()
	v, err := r.Info(context.Background(), dir, "https://video.example/watch?v=1")
	if err != nil {
		t.Fatal(err)
	}
	want := Video{Title: "Pancakes in 5 minutes", Description: "250 g flour\n3 eggs", Thumbnail: "https://img.example/p.jpg", Subtitles: "on mélange la farine"}
	if v != want {
		t.Fatalf("got %+v", v)
	}
	got := args(t, dir)
	line := strings.Join(got, " ")
	for _, part := range []string{
		"--ignore-config", "--no-playlist", "--no-cache-dir", "--skip-download", "--write-info-json", "--write-subs", "--write-auto-subs",
		"--sub-langs en,fr,es,de,it", "--sub-format vtt", "--cookies /config/cookies.txt", "-P " + dir, "-o video.%(ext)s",
	} {
		if !strings.Contains(line, part) {
			t.Errorf("the arguments do not have %q: %s", part, line)
		}
	}
	// The address is the last argument, after "--", so it is never an option.
	if n := len(got); got[n-2] != "--" || got[n-1] != "https://video.example/watch?v=1" {
		t.Errorf("the end of the arguments: %q", got[len(got)-2:])
	}
}

func TestInfoErrors(t *testing.T) {
	ctx := context.Background()
	t.Run("the program fails", func(t *testing.T) {
		r := fake(t, `echo "WARNING: something" >&2; echo "ERROR: [generic] Unable to download webpage: HTTP Error 404" >&2; exit 1`)
		_, err := r.Info(ctx, t.TempDir(), "https://video.example/x")
		var failed *DownloadError
		if !errors.As(err, &failed) || failed.Detail != "ERROR: [generic] Unable to download webpage: HTTP Error 404" {
			t.Fatalf("got %#v", err)
		}
	})
	t.Run("no description", func(t *testing.T) {
		var failed *DownloadError
		if _, err := fake(t, "exit 0").Info(ctx, t.TempDir(), "https://video.example/x"); !errors.As(err, &failed) {
			t.Fatalf("got %#v", err)
		}
	})
	t.Run("too long", func(t *testing.T) {
		r := fake(t, `echo '{"title": "A day of cooking", "duration": 7201}' > video.info.json`)
		if _, err := r.Info(ctx, t.TempDir(), "https://video.example/x"); !errors.Is(err, ErrTooLong) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("live", func(t *testing.T) {
		r := fake(t, `echo '{"title": "Live now", "is_live": true}' > video.info.json`)
		if _, err := r.Info(ctx, t.TempDir(), "https://video.example/x"); !errors.Is(err, ErrTooLong) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("stopped", func(t *testing.T) {
		ctx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := fake(t, "sleep 5").Info(ctx, t.TempDir(), "https://video.example/x"); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("not installed", func(t *testing.T) {
		r := &Reader{}
		if r.Available() {
			t.Fatal("available without a program")
		}
		if _, err := r.Info(ctx, t.TempDir(), "https://video.example/x"); !errors.Is(err, ErrNoTool) {
			t.Fatalf("got %v", err)
		}
		if _, err := r.Audio(ctx, t.TempDir(), "https://video.example/x"); !errors.Is(err, ErrNoTool) {
			t.Fatalf("got %v", err)
		}
	})
}

// The program gets a small environment: no secret of the server goes to it.
func TestEnvironment(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgresql://secret")
	t.Setenv("AI_API_KEY", "secret")
	r := fake(t, `env > env.txt; echo '{"title": "x"}' > video.info.json`)
	dir := t.TempDir()
	if _, err := r.Info(context.Background(), dir, "https://video.example/x"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "env.txt"))
	if err != nil {
		t.Fatal(err)
	}
	env := string(raw)
	if strings.Contains(env, "secret") || !strings.Contains(env, "HOME="+dir) || !strings.Contains(env, "PATH=") {
		t.Fatalf("the environment of the program:\n%s", env)
	}
}

func TestAudio(t *testing.T) {
	ctx := context.Background()
	t.Run("a file", func(t *testing.T) {
		r := fake(t, `printf 'sound' > audio.m4a`)
		dir := t.TempDir()
		path, err := r.Audio(ctx, dir, "https://video.example/x")
		if err != nil || path != filepath.Join(dir, "audio.m4a") {
			t.Fatalf("%q, %v", path, err)
		}
		line := strings.Join(args(t, dir), " ")
		for _, part := range []string{"-f bestaudio[ext=m4a]/bestaudio[ext=mp3]/bestaudio/worst", "--max-filesize 26214400", "--no-part", "-o audio.%(ext)s"} {
			if !strings.Contains(line, part) {
				t.Errorf("the arguments do not have %q: %s", part, line)
			}
		}
	})
	t.Run("the end of the downloads is not an error", func(t *testing.T) {
		r := fake(t, `printf 'sound' > audio.webm; exit 101`)
		if path, err := r.Audio(ctx, t.TempDir(), "https://video.example/x"); err != nil || !strings.HasSuffix(path, "audio.webm") {
			t.Fatalf("%q, %v", path, err)
		}
	})
	for name, script := range map[string]string{
		"no file":                 `exit 0`,
		"an empty file":           `: > audio.m4a`,
		"a format of no use":      `printf 'x' > audio.mkv`,
		"a file that is a folder": `mkdir audio.m4a`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := fake(t, script).Audio(ctx, t.TempDir(), "https://video.example/x"); !errors.Is(err, ErrNoAudio) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// TestRealProgram runs the real yt-dlp against a file on a test server,
// when the program is installed. It shows that the program accepts the
// arguments of this package.
func TestRealProgram(t *testing.T) {
	r := New("")
	if !r.Available() {
		if os.Getenv("MEALIE_REQUIRE_YTDLP") != "" {
			t.Fatal("yt-dlp is not installed")
		}
		t.Skip("yt-dlp is not installed")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed, so the test has no video file")
	}
	site := t.TempDir()
	clip := filepath.Join(site, "pancakes.mp4")
	make := exec.Command(ffmpeg, "-loglevel", "error", "-y", "-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-f", "lavfi", "-i", "color=c=blue:s=160x120:d=2", "-c:v", "libx264", "-c:a", "aac", "-shortest", clip)
	if out, err := make.CombinedOutput(); err != nil {
		t.Skipf("ffmpeg could not make the video file: %v: %s", err, out)
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(site)))
	defer srv.Close()
	// The test server is on this computer, so no proxy.
	t.Setenv("NO_PROXY", "127.0.0.1")
	t.Setenv("no_proxy", "127.0.0.1")

	dir := t.TempDir()
	v, err := r.Info(context.Background(), dir, srv.URL+"/pancakes.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if v.Title != "pancakes" || v.Subtitles != "" {
		t.Errorf("video: %+v", v)
	}
	path, err := r.Audio(context.Background(), dir, srv.URL+"/pancakes.mp4")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(clip)
	if got, _ := os.ReadFile(path); len(got) != len(want) || filepath.Ext(path) != ".mp4" {
		t.Errorf("the file %s has %d bytes, the video has %d", path, len(got), len(want))
	}
	var failed *DownloadError
	if _, err := r.Info(context.Background(), t.TempDir(), srv.URL+"/missing.mp4"); !errors.As(err, &failed) || !strings.Contains(failed.Detail, "404") {
		t.Errorf("a video that does not exist: %#v", err)
	}
}
