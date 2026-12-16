// Package backup makes and restores backups of a whole server: every row
// of the database and the images and files of the recipes, in one zip file.
//
// A backup has a manifest (mealie-backup.json), one file for each table in
// the text format of COPY (database/<table>.tsv), and the files of the
// data folder (data/recipes/...). A backup restores only on a server with
// the same migrations, because the tables must have the same columns.
package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Format is the version of the layout of a backup file.
const Format = 1

const (
	manifestName = "mealie-backup.json"
	tablesDir    = "database/"
	recipesDir   = "data/recipes/"
	// MaxUpload is the largest backup file that an admin can upload.
	MaxUpload = 8 << 30
	// maxEntries is the most files in a backup.
	maxEntries = 500_000
	// maxManifestBytes is the largest manifest.
	maxManifestBytes = 1 << 20
	// maxEntryBytes is the largest file in a backup.
	maxEntryBytes = 4 << 30
)

var (
	// ErrNotFound means that there is no backup with the name.
	ErrNotFound = errors.New("backup: not found")
	// ErrBadName means that a name is not the name of a backup file.
	ErrBadName = errors.New("backup: not a name of a backup file")
	// ErrNotBackup means that a file is not a backup of this program.
	ErrNotBackup = errors.New("backup: not a backup of Mealie")
	// ErrExists means that a backup with the name exists.
	ErrExists = errors.New("backup: a backup with this name exists")
)

// SchemaError means that a backup comes from a server with other migrations.
type SchemaError struct {
	Backup, Server int64
}

func (e *SchemaError) Error() string {
	return fmt.Sprintf("backup: the backup has the database version %d and this server has %d", e.Backup, e.Server)
}

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,150}\.zip$`)

// Table is a table in a backup.
type Table struct {
	Name    string   `json:"name"`
	Columns []string `json:"columns"`
	Rows    int64    `json:"rows"`
}

// Manifest says what a backup holds.
type Manifest struct {
	Format    int       `json:"format"`
	App       string    `json:"app"`
	Version   string    `json:"version"`
	Schema    int64     `json:"schema"`
	CreatedAt time.Time `json:"createdAt"`
	// Tables are in the order of their foreign keys: a table comes after
	// the tables that it refers to.
	Tables []Table `json:"tables"`
	Files  int     `json:"files"`
}

// Backup is a backup file in the backup folder.
type Backup struct {
	Name      string
	Size      int64
	CreatedAt time.Time
}

// Service makes, keeps and restores backups.
type Service struct {
	// mu lets one restore, upload or new backup at a time take a name or the folders.
	mu      sync.Mutex
	pool    *pgxpool.Pool
	dataDir string
	version string
	log     *slog.Logger
}

// New returns a Service. The backups are in dataDir/backups. version is
// the version of the server, for the manifest.
func New(pool *pgxpool.Pool, dataDir, version string, log *slog.Logger) *Service {
	return &Service{pool: pool, dataDir: dataDir, version: version, log: log}
}

func (s *Service) dir() string { return filepath.Join(s.dataDir, "backups") }

func (s *Service) path(name string) (string, error) {
	if !validName.MatchString(name) {
		return "", ErrBadName
	}
	return filepath.Join(s.dir(), name), nil
}

// List returns the backups, the newest first.
func (s *Service) List() ([]Backup, error) {
	entries, err := os.ReadDir(s.dir())
	if errors.Is(err, fs.ErrNotExist) {
		return []Backup{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Backup{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !validName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Backup{Name: e.Name(), Size: info.Size(), CreatedAt: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// Open opens a backup file to read it.
func (s *Service) Open(name string) (*os.File, error) {
	p, err := s.path(name)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	return f, err
}

// Delete deletes a backup file.
func (s *Service) Delete(name string) error {
	p, err := s.path(name)
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrNotFound
	}
	return err
}

// tables returns the tables of the app with their columns, in the order of
// their foreign keys. The tables of the migrations, of River and of the
// instance are not in it: they belong to the server, not to the data.
func tables(ctx context.Context, q pgx.Tx) ([]Table, error) {
	rows, err := q.Query(ctx, `
		SELECT c.relname, array_agg(a.attname::text ORDER BY a.attnum)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
		WHERE n.nspname = current_schema() AND c.relkind IN ('r', 'p')
		  AND c.relname NOT IN ('goose_db_version', 'instance') AND c.relname NOT LIKE 'river\_%'
		GROUP BY c.relname
		ORDER BY c.relname`)
	if err != nil {
		return nil, err
	}
	var all []Table
	for rows.Next() {
		var t Table
		if err := rows.Scan(&t.Name, &t.Columns); err != nil {
			return nil, err
		}
		all = append(all, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	deps := map[string][]string{}
	rows, err = q.Query(ctx, `
		SELECT DISTINCT a.relname, b.relname
		FROM pg_constraint k
		JOIN pg_class a ON a.oid = k.conrelid
		JOIN pg_class b ON b.oid = k.confrelid
		JOIN pg_namespace n ON n.oid = a.relnamespace
		WHERE k.contype = 'f' AND n.nspname = current_schema() AND a.oid <> b.oid`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var from, to string
		if err := rows.Scan(&from, &to); err != nil {
			return nil, err
		}
		deps[from] = append(deps[from], to)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return order(all, deps)
}

// order puts every table after the tables that it refers to. Among tables
// that are free, the order is by name, so it is the same every time.
func order(all []Table, deps map[string][]string) ([]Table, error) {
	byName := map[string]Table{}
	for _, t := range all {
		byName[t.Name] = t
	}
	done := map[string]bool{}
	out := make([]Table, 0, len(all))
	for len(out) < len(all) {
		progress := false
		for _, t := range all {
			if done[t.Name] {
				continue
			}
			ready := true
			for _, d := range deps[t.Name] {
				if _, ok := byName[d]; ok && !done[d] {
					ready = false
					break
				}
			}
			if ready {
				done[t.Name] = true
				out = append(out, t)
				progress = true
			}
		}
		if !progress {
			return nil, errors.New("backup: the foreign keys of the tables make a circle")
		}
	}
	return out, nil
}

func copyColumns(t Table) string {
	cols := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		cols[i] = pgx.Identifier{c}.Sanitize()
	}
	return pgx.Identifier{t.Name}.Sanitize() + " (" + strings.Join(cols, ", ") + ")"
}

func schemaVersion(ctx context.Context, q pgx.Tx) (int64, error) {
	var v int64
	err := q.QueryRow(ctx, `SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&v)
	return v, err
}

// Create makes a backup of the whole server now, and returns its name. The
// rows come from one snapshot of the database, so they fit together.
func (s *Service) Create(ctx context.Context, now time.Time) (string, error) {
	if err := os.MkdirAll(s.dir(), 0o750); err != nil {
		return "", err
	}
	name := "mealie-" + now.UTC().Format("2006-01-02T15-04-05Z") + ".zip"
	final, _ := s.path(name)
	tmp, err := os.CreateTemp(s.dir(), ".new-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()

	if err := s.write(ctx, tmp, now); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(final); err == nil {
		return "", ErrExists
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", err
	}
	return name, nil
}

func (s *Service) write(ctx context.Context, w io.Writer, now time.Time) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	m := Manifest{Format: Format, App: appName, Version: s.version, CreatedAt: now.UTC()}
	if m.Schema, err = schemaVersion(ctx, tx); err != nil {
		return fmt.Errorf("backup: database version: %w", err)
	}
	if m.Tables, err = tables(ctx, tx); err != nil {
		return fmt.Errorf("backup: tables: %w", err)
	}
	zw := zip.NewWriter(w)
	for i, t := range m.Tables {
		entry, err := zw.Create(tablesDir + t.Name + ".tsv")
		if err != nil {
			return err
		}
		tag, err := tx.Conn().PgConn().CopyTo(ctx, entry, "COPY "+copyColumns(t)+" TO STDOUT")
		if err != nil {
			return fmt.Errorf("backup: table %s: %w", t.Name, err)
		}
		m.Tables[i].Rows = tag.RowsAffected()
	}
	if m.Files, err = addFiles(zw, filepath.Join(s.dataDir, "recipes"), recipesDir); err != nil {
		return fmt.Errorf("backup: files: %w", err)
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	entry, err := zw.Create(manifestName)
	if err != nil {
		return err
	}
	if _, err := entry.Write(raw); err != nil {
		return err
	}
	return zw.Close()
}

// addFiles puts the files under root in the zip, under prefix. Image
// uploads that are not finished stay out.
func addFiles(zw *zip.Writer, root, prefix string) (int, error) {
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".upload-") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name = prefix + filepath.ToSlash(rel)
		// Images are compressed already.
		if ext := strings.ToLower(path.Ext(h.Name)); slices.Contains([]string{".webp", ".jpg", ".jpeg", ".png", ".gif", ".zip", ".mp4", ".pdf"}, ext) {
			h.Method = zip.Store
		} else {
			h.Method = zip.Deflate
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		f.Close()
		n++
		return err
	})
	return n, err
}
