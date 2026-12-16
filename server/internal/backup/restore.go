package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/goatcheese82/mealie/server/internal/zipsafe"
)

// appName is the app in the manifest of a backup of this program.
const appName = "mealie-next"

// ErrTooLarge means that an upload is larger than MaxUpload.
var ErrTooLarge = errors.New("backup: the file is too large")

// notBackup is an ErrNotBackup with the reason.
func notBackup(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrNotBackup, fmt.Sprintf(format, args...))
}

func openZip(f *os.File) (*zip.Reader, error) {
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		return nil, notBackup("not a zip file")
	}
	if len(zr.File) > maxEntries {
		return nil, notBackup("more than %d files", maxEntries)
	}
	return zr, nil
}

func readManifest(zr *zip.Reader) (Manifest, error) {
	for _, f := range zr.File {
		if f.Name != manifestName {
			continue
		}
		raw, err := zipsafe.ReadAll(f, maxManifestBytes)
		if err != nil {
			return Manifest{}, notBackup("the manifest cannot be read")
		}
		var m Manifest
		if err := json.Unmarshal(raw, &m); err != nil {
			return Manifest{}, notBackup("the manifest is not valid")
		}
		if m.App != appName {
			return Manifest{}, notBackup("the file is not a backup of this program")
		}
		if m.Format != Format {
			return Manifest{}, notBackup("the backup has the format %d, and this server reads the format %d", m.Format, Format)
		}
		return m, nil
	}
	for _, f := range zr.File {
		if f.Name == oldMealieDatabase {
			return Manifest{}, notBackup("it is a backup of the old Mealie. Copy it into an empty database with mealie-import, as mealie-context.md tells")
		}
	}
	return Manifest{}, notBackup("the file has no %s", manifestName)
}

// oldMealieDatabase is the table dump at the root of a backup of the
// Python Mealie. cmd/mealie-import reads such a backup.
const oldMealieDatabase = "database.json"

// Info is a backup in the backup folder with what its manifest says.
type Info struct {
	Backup
	// Manifest is nil when the file is not a backup that this server reads.
	Manifest *Manifest
	// Fits is true when the backup has the database version of this server.
	Fits bool
}

// Rows returns the number of rows of a table in the backup.
func (m Manifest) Rows(table string) int64 {
	for _, t := range m.Tables {
		if t.Name == table {
			return t.Rows
		}
	}
	return 0
}

// Infos returns the backups with their manifests, the newest first, and
// the database version of this server.
func (s *Service) Infos(ctx context.Context) ([]Info, int64, error) {
	list, err := s.List()
	if err != nil {
		return nil, 0, err
	}
	var schema int64
	if err := s.pool.QueryRow(ctx, `SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&schema); err != nil {
		return nil, 0, err
	}
	out := make([]Info, 0, len(list))
	for _, b := range list {
		info := Info{Backup: b}
		if m, err := s.manifest(b.Name); err == nil {
			info.Manifest = &m
			info.Fits = m.Schema == schema
		}
		out = append(out, info)
	}
	return out, schema, nil
}

func (s *Service) manifest(name string) (Manifest, error) {
	f, err := s.Open(name)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	zr, err := openZip(f)
	if err != nil {
		return Manifest{}, err
	}
	return readManifest(zr)
}

// SafeName makes a name of a backup file from the name of an uploaded file.
func SafeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSuffix(name, filepath.Ext(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	name = strings.TrimLeft(b.String(), "._-")
	if len(name) > 140 {
		name = name[:140]
	}
	if name == "" {
		name = "upload"
	}
	return name + ".zip"
}

// Save keeps an uploaded backup under the name. It answers ErrNotBackup
// when the file is not a backup of this program, and it keeps a backup of
// another database version, which can be restored after an upgrade.
func (s *Service) Save(name string, r io.Reader) (Info, error) {
	final, err := s.path(name)
	if err != nil {
		return Info{}, err
	}
	if err := os.MkdirAll(s.dir(), 0o750); err != nil {
		return Info{}, err
	}
	tmp, err := os.CreateTemp(s.dir(), ".new-*")
	if err != nil {
		return Info{}, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	n, err := io.Copy(tmp, io.LimitReader(r, MaxUpload+1))
	if err != nil {
		return Info{}, err
	}
	if n > MaxUpload {
		return Info{}, ErrTooLarge
	}
	zr, err := openZip(tmp)
	if err != nil {
		return Info{}, err
	}
	m, err := readManifest(zr)
	if err != nil {
		return Info{}, err
	}
	if err := tmp.Close(); err != nil {
		return Info{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(final); err == nil {
		return Info{}, ErrExists
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return Info{}, err
	}
	st, err := os.Stat(final)
	if err != nil {
		return Info{}, err
	}
	return Info{Backup: Backup{Name: name, Size: st.Size(), CreatedAt: st.ModTime()}, Manifest: &m}, nil
}

// Restore replaces every row of the database and the files of the recipes
// with the backup. The sessions come from the backup too, so the people who
// are signed in now are signed out. Nothing changes when it fails.
func (s *Service) Restore(ctx context.Context, name string) (Manifest, error) {
	f, err := s.Open(name)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	zr, err := openZip(f)
	if err != nil {
		return Manifest{}, err
	}
	m, err := readManifest(zr)
	if err != nil {
		return Manifest{}, err
	}
	data := map[string]*zip.File{}
	var files []*zip.File
	for _, zf := range zr.File {
		switch {
		case zf.Name == manifestName:
		case strings.HasPrefix(zf.Name, tablesDir) && strings.HasSuffix(zf.Name, ".tsv"):
			data[strings.TrimSuffix(strings.TrimPrefix(zf.Name, tablesDir), ".tsv")] = zf
		case strings.HasPrefix(zf.Name, recipesDir):
			if strings.HasSuffix(zf.Name, "/") {
				continue
			}
			rel := strings.TrimPrefix(zf.Name, recipesDir)
			if strings.Contains(rel, `\`) || !filepath.IsLocal(filepath.FromSlash(rel)) || !zf.Mode().IsRegular() {
				return Manifest{}, notBackup("the file %q is not allowed", zf.Name)
			}
			if zf.UncompressedSize64 > maxEntryBytes {
				return Manifest{}, notBackup("the file %q is too large", zf.Name)
			}
			files = append(files, zf)
		default:
			return Manifest{}, notBackup("the file %q does not belong in a backup", zf.Name)
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Manifest{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('mealie-backup-restore'))`); err != nil {
		return Manifest{}, err
	}
	// A restore waits at most this long for the requests that use the tables.
	if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '30s'`); err != nil {
		return Manifest{}, err
	}
	schema, err := schemaVersion(ctx, tx)
	if err != nil {
		return Manifest{}, err
	}
	if m.Schema != schema {
		return Manifest{}, &SchemaError{Backup: m.Schema, Server: schema}
	}
	current, err := tables(ctx, tx)
	if err != nil {
		return Manifest{}, err
	}
	if len(current) != len(m.Tables) {
		return Manifest{}, notBackup("the backup has %d tables and this server has %d", len(m.Tables), len(current))
	}
	for _, t := range current {
		i := slices.IndexFunc(m.Tables, func(b Table) bool { return b.Name == t.Name })
		if i < 0 || !slices.Equal(m.Tables[i].Columns, t.Columns) || data[t.Name] == nil {
			return Manifest{}, notBackup("the table %s of the backup does not fit this server", t.Name)
		}
	}

	stage, err := os.MkdirTemp(s.dataDir, ".restore-*")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(stage)
	staged := filepath.Join(stage, "recipes")
	if err := extract(files, staged); err != nil {
		return Manifest{}, err
	}

	names := make([]string, len(current))
	for i, t := range current {
		names[i] = pgx.Identifier{t.Name}.Sanitize()
	}
	if _, err := tx.Exec(ctx, "TRUNCATE "+strings.Join(names, ", ")); err != nil {
		return Manifest{}, fmt.Errorf("backup: empty the tables: %w", err)
	}
	for _, t := range current {
		zf := data[t.Name]
		rc, err := zipsafe.Open(zf, int64(zf.UncompressedSize64))
		if err != nil {
			return Manifest{}, notBackup("the table %s cannot be read", t.Name)
		}
		tag, err := tx.Conn().PgConn().CopyFrom(ctx, rc, "COPY "+copyColumns(t)+" FROM STDIN")
		rc.Close()
		if err != nil {
			return Manifest{}, fmt.Errorf("backup: table %s: %w", t.Name, err)
		}
		if want := m.Rows(t.Name); tag.RowsAffected() != want {
			return Manifest{}, notBackup("the table %s has %d rows and the manifest says %d", t.Name, tag.RowsAffected(), want)
		}
	}

	// The folders change places before the commit, so that a failed
	// commit can put the old folder back.
	live := filepath.Join(s.dataDir, "recipes")
	old := filepath.Join(stage, "old")
	hadLive := true
	if err := os.Rename(live, old); errors.Is(err, fs.ErrNotExist) {
		hadLive = false
	} else if err != nil {
		return Manifest{}, fmt.Errorf("backup: move the recipe files: %w", err)
	}
	if err := os.Rename(staged, live); err != nil {
		if hadLive {
			_ = os.Rename(old, live)
		}
		return Manifest{}, fmt.Errorf("backup: move the restored files: %w", err)
	}
	if err := tx.Commit(context.WithoutCancel(ctx)); err != nil {
		_ = os.Rename(live, staged)
		if hadLive {
			_ = os.Rename(old, live)
		}
		return Manifest{}, fmt.Errorf("backup: commit: %w", err)
	}
	s.log.InfoContext(ctx, "restored a backup", "backup", name, "files", len(files), "created", m.CreatedAt.Format(time.RFC3339))
	return m, nil
}

// extract writes the files of the recipes into dir.
func extract(files []*zip.File, dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	for _, zf := range files {
		dst := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(zf.Name, recipesDir)))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		if err := extractOne(zf, dst); err != nil {
			return err
		}
	}
	return nil
}

func extractOne(zf *zip.File, dst string) error {
	rc, err := zipsafe.Open(zf, int64(zf.UncompressedSize64))
	if err != nil {
		return notBackup("the file %q cannot be read", zf.Name)
	}
	defer rc.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		if errors.Is(err, zipsafe.ErrTooLarge) || errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrChecksum) {
			return notBackup("the file %q cannot be read", zf.Name)
		}
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if !zf.Modified.IsZero() {
		_ = os.Chtimes(dst, zf.Modified, zf.Modified)
	}
	return nil
}
