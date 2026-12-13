// Package video gets what a recipe needs from a video on the web: its
// title, its description, its subtitles and, when it has no subtitles, its
// sound. The work is done by the yt-dlp program.
package video

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	// ErrNoTool means yt-dlp is not installed.
	ErrNoTool = errors.New("video: yt-dlp is not installed")
	// ErrNoAudio means the video has no sound that the server can get, or
	// the sound is larger than MaxAudioBytes.
	ErrNoAudio = errors.New("video: no audio to download")
	// ErrTooLong means the video is longer than MaxDuration.
	ErrTooLong = errors.New("video: the video is too long")
)

// DownloadError means yt-dlp could not get the video. Detail is the last
// line that the program wrote, for the log of the server.
type DownloadError struct {
	Detail string
	Err    error
}

func (e *DownloadError) Error() string { return fmt.Sprintf("video: yt-dlp failed: %s", e.Detail) }

func (e *DownloadError) Unwrap() error { return e.Err }

const (
	// MaxAudioBytes is the largest sound file that the server downloads.
	// It is the limit of the speech API of OpenAI.
	MaxAudioBytes = 25 << 20
	// MaxDuration is the longest video that the server reads.
	MaxDuration = 2 * time.Hour

	infoTimeout  = 2 * time.Minute
	audioTimeout = 5 * time.Minute
	// maxInfoBytes is the largest description file that the server reads.
	maxInfoBytes = 16 << 20
	// maxSubtitleBytes is the largest subtitle file that the server reads.
	maxSubtitleBytes = 4 << 20
	// maxTextChars is how much of a title, a description or the subtitles is kept.
	maxTextChars = 100000
)

// subtitleLanguages are the languages of the subtitles that the server
// asks for, in the order in which it prefers them.
var subtitleLanguages = []string{"en", "fr", "es", "de", "it"}

// Reader runs yt-dlp.
type Reader struct {
	ytdlp string
	// cookies is the path of a cookie file for yt-dlp, or empty.
	cookies string
}

// New returns a Reader. It finds yt-dlp on the PATH. cookiesFile is a file
// in the Netscape format for sites that want a login, or empty.
func New(cookiesFile string) *Reader {
	p, _ := exec.LookPath("yt-dlp")
	return &Reader{ytdlp: p, cookies: cookiesFile}
}

// NewWithProgram returns a Reader that runs the program at path as yt-dlp.
func NewWithProgram(path, cookiesFile string) *Reader {
	return &Reader{ytdlp: path, cookies: cookiesFile}
}

// Available tells if yt-dlp is installed.
func (r *Reader) Available() bool { return r != nil && r.ytdlp != "" }

// Video is what the server knows about a video.
type Video struct {
	Title       string
	Description string
	// Thumbnail is the address of a picture of the video, or empty.
	Thumbnail string
	// Subtitles is the text of the subtitles, or empty when the video has none.
	Subtitles string
}

// common are the arguments of every run. The program reads no settings
// file, takes one video and not a list, and keeps no cache.
func (r *Reader) common() []string {
	args := []string{
		"--ignore-config", "--no-playlist", "--no-progress", "--quiet", "--no-warnings", "--no-cache-dir",
		"--socket-timeout", "20", "--retries", "2", "--max-downloads", "1",
	}
	if r.cookies != "" {
		args = append(args, "--cookies", r.cookies)
	}
	return args
}

func (r *Reader) run(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, r.ytdlp, args...)
	cmd.Dir = dir
	// The program gets only what it needs from the environment of the
	// server. HOME is the work folder, so it leaves no files elsewhere.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "TMPDIR=" + dir, "LANG=C.UTF-8"}
	for _, name := range []string{"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy", "SSL_CERT_FILE"} {
		if v := os.Getenv(name); v != "" {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	var stderr tail
	cmd.Stderr = &stderr
	cmd.WaitDelay = 3 * time.Second
	err := cmd.Run()
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var exit *exec.ExitError
	// yt-dlp ends with 101 when --max-downloads stopped it, which is not an error.
	if errors.As(err, &exit) && exit.ExitCode() == 101 {
		return nil
	}
	return &DownloadError{Detail: stderr.lastLine(), Err: err}
}

// tail keeps the end of what a program wrote.
type tail struct{ buf []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > 8192 {
		t.buf = t.buf[len(t.buf)-8192:]
	}
	return len(p), nil
}

func (t *tail) lastLine() string {
	lines := strings.Split(strings.TrimSpace(strings.ToValidUTF8(string(t.buf), "")), "\n")
	line := strings.TrimSpace(lines[len(lines)-1])
	if len(line) > 500 {
		line = line[:500]
	}
	return line
}

// Info gets the title, the description and the subtitles of the video at
// the address. dir is an empty folder for the files of the program. The
// caller examines the address before: see scrape.Service.CheckURL.
func (r *Reader) Info(ctx context.Context, dir, address string) (Video, error) {
	if !r.Available() {
		return Video{}, ErrNoTool
	}
	ctx, cancel := context.WithTimeout(ctx, infoTimeout)
	defer cancel()
	args := append(r.common(),
		"--skip-download", "--write-info-json", "--write-subs", "--write-auto-subs",
		"--sub-langs", strings.Join(subtitleLanguages, ","), "--sub-format", "vtt",
		"-P", dir, "-o", "video.%(ext)s", "--", address)
	if err := r.run(ctx, dir, args...); err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil {
			return Video{}, &DownloadError{Detail: "no answer in time", Err: err}
		}
		return Video{}, err
	}
	raw, err := readLimited(filepath.Join(dir, "video.info.json"), maxInfoBytes)
	if err != nil {
		return Video{}, &DownloadError{Detail: "yt-dlp wrote no description of the video", Err: err}
	}
	var info struct {
		Title       string  `json:"title"`
		Description string  `json:"description"`
		Thumbnail   string  `json:"thumbnail"`
		Duration    float64 `json:"duration"`
		IsLive      bool    `json:"is_live"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return Video{}, &DownloadError{Detail: "the description of the video is not JSON", Err: err}
	}
	if info.IsLive || info.Duration > MaxDuration.Seconds() {
		return Video{}, ErrTooLong
	}
	v := Video{
		Title: cut(strings.TrimSpace(info.Title), 500), Description: cut(strings.TrimSpace(info.Description), maxTextChars),
		Thumbnail: strings.TrimSpace(info.Thumbnail),
	}
	for _, lang := range subtitleLanguages {
		raw, err := readLimited(filepath.Join(dir, "video."+lang+".vtt"), maxSubtitleBytes)
		if err != nil {
			continue
		}
		if text := SubtitleText(string(raw)); text != "" {
			v.Subtitles = cut(text, maxTextChars)
			break
		}
	}
	return v, nil
}

// Audio downloads the sound of the video into dir and gives the path of
// the file. The file has the format that the site gives, because the
// server has no program to change it. The error is ErrNoAudio when there is
// no file that the server can use.
func (r *Reader) Audio(ctx context.Context, dir, address string) (string, error) {
	if !r.Available() {
		return "", ErrNoTool
	}
	ctx, cancel := context.WithTimeout(ctx, audioTimeout)
	defer cancel()
	args := append(r.common(),
		// A file with only sound is small. Without one, the smallest file with sound.
		"-f", "bestaudio[ext=m4a]/bestaudio[ext=mp3]/bestaudio/worst",
		"--max-filesize", fmt.Sprint(MaxAudioBytes), "--no-part",
		"-P", dir, "-o", "audio.%(ext)s", "--", address)
	if err := r.run(ctx, dir, args...); err != nil {
		if errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil {
			return "", &DownloadError{Detail: "the download took too long", Err: err}
		}
		return "", err
	}
	names, err := filepath.Glob(filepath.Join(dir, "audio.*"))
	if err != nil {
		return "", err
	}
	for _, name := range names {
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > MaxAudioBytes {
			continue
		}
		// The speech API of OpenAI takes these formats.
		switch strings.ToLower(filepath.Ext(name)) {
		case ".m4a", ".mp3", ".mp4", ".mpeg", ".mpga", ".wav", ".webm", ".ogg", ".oga", ".flac":
			return name, nil
		}
	}
	return "", ErrNoAudio
}

func readLimited(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > max {
		return nil, fmt.Errorf("video: %s is larger than %d bytes", filepath.Base(path), max)
	}
	return raw, nil
}

// cut keeps at most max characters of s.
func cut(s string, max int) string {
	n := 0
	for i := range s {
		if n == max {
			return s[:i]
		}
		n++
	}
	return s
}

var (
	vttTag = regexp.MustCompile(`<[^>]*>`)
	vttCue = regexp.MustCompile(`^\d+$`)
)

// SubtitleText gives the text of a WebVTT subtitle file, without the times
// and the tags. Automatic subtitles show each line two or three times
// while it moves up the screen. The text has such a line one time.
func SubtitleText(vtt string) string {
	vtt = strings.TrimPrefix(vtt, string(rune(0xfeff)))
	var b bytes.Buffer
	last, skip := "", false
	for _, line := range strings.Split(strings.ReplaceAll(vtt, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			skip = false
			continue
		case skip:
			continue
		case strings.HasPrefix(line, "WEBVTT"), strings.HasPrefix(line, "Kind:"), strings.HasPrefix(line, "Language:"):
			continue
		case strings.HasPrefix(line, "NOTE"), strings.HasPrefix(line, "STYLE"), strings.HasPrefix(line, "REGION"):
			// A block of comments or of style goes to the next empty line.
			skip = true
			continue
		case strings.Contains(line, "-->"), vttCue.MatchString(line):
			continue
		}
		line = strings.Join(strings.Fields(htmlEntities.Replace(vttTag.ReplaceAllString(line, ""))), " ")
		if line == "" || line == last {
			continue
		}
		last = line
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(line)
	}
	return b.String()
}

var htmlEntities = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&nbsp;", " ", "&quot;", `"`, "&#39;", "'")
