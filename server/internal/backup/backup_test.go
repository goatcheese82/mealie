package backup

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOrder(t *testing.T) {
	all := []Table{{Name: "users"}, {Name: "groups"}, {Name: "households"}, {Name: "recipes"}}
	deps := map[string][]string{
		"users":      {"groups", "households"},
		"households": {"groups"},
		"recipes":    {"households", "users", "gone"}, // a table that is not in the list does not count
	}
	got, err := order(all, deps)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, t := range got {
		names = append(names, t.Name)
	}
	if strings.Join(names, " ") != "groups households users recipes" {
		t.Errorf("order: %v", names)
	}
	if _, err := order(all, map[string][]string{"users": {"groups"}, "groups": {"users"}}); err == nil {
		t.Error("a circle of foreign keys is not an error")
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"mealie-2026-12-15T10-00-00Z.zip": "mealie-2026-12-15T10-00-00Z.zip",
		"My backup (2).zip":               "My-backup--2-.zip",
		"../../etc/passwd":                "passwd.zip",
		`C:\Users\ben\old.ZIP`:            "old.zip",
		".hidden.zip":                     "hidden.zip",
		"":                                "upload.zip",
		"ünïcode":                         "n-code.zip",
		strings.Repeat("a", 300) + ".zip": strings.Repeat("a", 140) + ".zip",
	} {
		got := SafeName(in)
		if got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
		if !validName.MatchString(got) {
			t.Errorf("SafeName(%q) = %q is not a valid name", in, got)
		}
	}
}

// archive makes a zip file with the entries.
func archive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func manifest(t *testing.T, m Manifest) string {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSave(t *testing.T) {
	s := New(nil, t.TempDir(), "test", slog.New(slog.DiscardHandler))
	good := manifest(t, Manifest{Format: Format, App: appName, Version: "1", Schema: 16, Tables: []Table{{Name: "users", Columns: []string{"id"}, Rows: 2}}})
	for name, data := range map[string][]byte{
		"not a zip":   []byte("hello"),
		"no manifest": archive(t, map[string]string{"database/users.tsv": ""}),
		"bad json":    archive(t, map[string]string{manifestName: "{"}),
		"other app":   archive(t, map[string]string{manifestName: manifest(t, Manifest{Format: Format, App: "mealie"})}),
		"new format":  archive(t, map[string]string{manifestName: manifest(t, Manifest{Format: Format + 1, App: appName})}),
	} {
		if _, err := s.Save("x.zip", bytes.NewReader(data)); !errors.Is(err, ErrNotBackup) {
			t.Errorf("%s: %v", name, err)
		}
	}
	oldMealie := archive(t, map[string]string{"database.json": "{}", "data/.secret": "x"})
	if _, err := s.Save("old.zip", bytes.NewReader(oldMealie)); !errors.Is(err, ErrNotBackup) || !strings.Contains(err.Error(), "mealie-import") {
		t.Errorf("a backup of the old Mealie: %v", err)
	}
	if _, err := s.Save("../x.zip", bytes.NewReader(nil)); !errors.Is(err, ErrBadName) {
		t.Errorf("bad name: %v", err)
	}
	info, err := s.Save("one.zip", bytes.NewReader(archive(t, map[string]string{manifestName: good})))
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "one.zip" || info.Manifest == nil || info.Manifest.Rows("users") != 2 || info.Size == 0 {
		t.Errorf("saved: %+v", info)
	}
	if _, err := s.Save("one.zip", bytes.NewReader(archive(t, map[string]string{manifestName: good}))); !errors.Is(err, ErrExists) {
		t.Errorf("same name: %v", err)
	}
	// Only the saved backup is in the folder: the temporary files are gone.
	entries, _ := os.ReadDir(s.dir())
	if len(entries) != 1 || entries[0].Name() != "one.zip" {
		t.Errorf("folder: %v", entries)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0].Name != "one.zip" {
		t.Errorf("list: %v %v", list, err)
	}
	if err := s.Delete("one.zip"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("one.zip"); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete again: %v", err)
	}
	if _, err := s.Open("../../secret.zip"); !errors.Is(err, ErrBadName) {
		t.Errorf("open a bad name: %v", err)
	}
}

// TestRestoreRefusesFiles checks the names of the files before the
// database: a file must not land outside the folder of the recipes.
func TestRestoreRefusesFiles(t *testing.T) {
	dir := t.TempDir()
	s := New(nil, dir, "test", slog.New(slog.DiscardHandler))
	good := manifest(t, Manifest{Format: Format, App: appName})
	for name, entry := range map[string]string{
		"parent":   "data/recipes/../../evil.txt",
		"absolute": "data/recipes//etc/evil.txt",
		"windows":  `data/recipes/a\..\..\evil.txt`,
		"unknown":  "data/other/evil.txt",
		"root":     "evil.txt",
	} {
		if err := os.MkdirAll(s.dir(), 0o750); err != nil {
			t.Fatal(err)
		}
		data := archive(t, map[string]string{manifestName: good, entry: "x"})
		if err := os.WriteFile(filepath.Join(s.dir(), "b.zip"), data, 0o640); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Restore(t.Context(), "b.zip"); !errors.Is(err, ErrNotBackup) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "evil.txt")); err == nil {
		t.Error("a file landed outside the data folder")
	}
}
