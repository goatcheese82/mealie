package media

import (
	"path"
	"strings"
	"unicode"
)

// contentTypes are the types the server names when it sends an asset.
// Every other file is sent as application/octet-stream. Types that a
// browser can run, such as HTML and SVG, are never in this list.
var contentTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".heic": "image/heic",
	".pdf": "application/pdf", ".txt": "text/plain; charset=utf-8", ".md": "text/plain; charset=utf-8",
	".csv": "text/csv; charset=utf-8", ".json": "application/json", ".zip": "application/zip",
	".mp4": "video/mp4", ".webm": "video/webm", ".mp3": "audio/mpeg",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".odt":  "application/vnd.oasis.opendocument.text",
}

// ContentType returns the media type to send for a file name.
func ContentType(fileName string) string {
	if t, ok := contentTypes[strings.ToLower(path.Ext(fileName))]; ok {
		return t
	}
	return "application/octet-stream"
}

// ShowsInline reports whether a browser can show the file in a page
// without danger. Only bitmap images do.
func ShowsInline(fileName string) bool {
	return strings.HasPrefix(ContentType(fileName), "image/")
}

// CleanFileName makes the name of an uploaded file safe to store and to
// send back: no folders, no control characters, at most 200 characters.
// An empty result becomes "file".
func CleanFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == '"' {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if runes := []rune(name); len(runes) > 200 {
		ext := path.Ext(name)
		if len([]rune(ext)) > 20 {
			ext = ""
		}
		name = string(runes[:200-len([]rune(ext))]) + ext
	}
	if name == "" {
		return "file"
	}
	return name
}
