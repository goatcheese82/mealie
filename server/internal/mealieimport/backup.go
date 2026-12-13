// Package mealieimport copies the data of a Mealie 3.33 backup into this
// server's database and data folder.
package mealieimport

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/google/uuid"
)

// SupportedVersion is the database version (Alembic revision) of Mealie
// 3.33. A backup of another version can have other columns.
const SupportedVersion = "a136609cde0f"

// maxDatabaseBytes is the largest database.json that the import reads.
const maxDatabaseBytes = 1 << 30

// maxFileBytes is the largest image or attached file that the import copies.
const maxFileBytes = 256 << 20

// ErrNotBackup says that the file is not a Mealie backup.
var ErrNotBackup = errors.New("mealieimport: the file is not a Mealie backup: it has no database.json")

// Backup is an open Mealie backup file.
type Backup struct {
	zip  *zip.ReadCloser
	dump dump
	// images has the original image of each recipe.
	images map[uuid.UUID]*zip.File
	// assets has the attached files of each recipe, by file name.
	assets map[uuid.UUID]map[string]*zip.File
}

// Open reads the database dump of a backup and finds its recipe files.
// The caller closes the backup.
func Open(path string) (*Backup, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("open the backup: %w", err)
	}
	b := &Backup{zip: zr, images: map[uuid.UUID]*zip.File{}, assets: map[uuid.UUID]map[string]*zip.File{}}
	var database *zip.File
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if name == "database.json" {
			database = f
			continue
		}
		b.index(name, f)
	}
	if database == nil {
		zr.Close()
		return nil, ErrNotBackup
	}
	if err := b.readDump(database); err != nil {
		zr.Close()
		return nil, err
	}
	return b, nil
}

// Close closes the backup file.
func (b *Backup) Close() error { return b.zip.Close() }

// Version returns the database version of the backup, or "" when the
// backup does not say.
func (b *Backup) Version() string {
	if len(b.dump.Version) == 0 {
		return ""
	}
	return string(b.dump.Version[0].Version)
}

// index records a recipe image or a recipe asset. Mealie stores them as
// data/recipes/<recipe id>/images/original.webp and
// data/recipes/<recipe id>/assets/<file name>.
func (b *Backup) index(name string, f *zip.File) {
	parts := strings.Split(name, "/")
	if len(parts) != 5 || parts[0] != "data" || parts[1] != "recipes" || f.FileInfo().IsDir() {
		return
	}
	id, err := uuid.Parse(parts[2])
	if err != nil {
		return
	}
	switch parts[3] {
	case "images":
		// Old recipes can have original.jpg. A WebP file wins.
		if !strings.HasPrefix(parts[4], "original.") {
			return
		}
		if _, ok := b.images[id]; !ok || parts[4] == "original.webp" {
			b.images[id] = f
		}
	case "assets":
		if b.assets[id] == nil {
			b.assets[id] = map[string]*zip.File{}
		}
		b.assets[id][parts[4]] = f
	}
}

func (b *Backup) hasImage(recipe uuid.UUID) bool { return b.images[recipe] != nil }

func (b *Backup) hasAsset(recipe uuid.UUID, fileName string) bool {
	return b.assets[recipe][fileName] != nil
}

// open opens a file of the backup. It refuses a file that is larger than
// maxFileBytes, and the reader stops at that size.
func open(f *zip.File) (io.ReadCloser, error) {
	if f.UncompressedSize64 > maxFileBytes {
		return nil, fmt.Errorf("the file is larger than %d MB", maxFileBytes>>20)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(rc, maxFileBytes), rc}, nil
}

// readDump reads database.json: one JSON object with a list of rows for
// each table.
func (b *Backup) readDump(f *zip.File) error {
	if f.UncompressedSize64 > maxDatabaseBytes {
		return fmt.Errorf("database.json is larger than %d MB", maxDatabaseBytes>>20)
	}
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("open database.json: %w", err)
	}
	defer rc.Close()
	raw, err := io.ReadAll(io.LimitReader(rc, maxDatabaseBytes+1))
	if err != nil {
		return fmt.Errorf("read database.json: %w", err)
	}
	if len(raw) > maxDatabaseBytes {
		return fmt.Errorf("database.json is larger than %d MB", maxDatabaseBytes>>20)
	}
	d, err := parseDump(raw)
	if err != nil {
		return err
	}
	b.dump = *d
	return nil
}

// parseDump reads the tables of the dump struct from the JSON text and
// counts the rows of all other tables.
func parseDump(raw []byte) (*dump, error) {
	var tables map[string]json.RawMessage
	if err := json.Unmarshal(raw, &tables); err != nil {
		return nil, fmt.Errorf("database.json: %w", err)
	}
	d := &dump{Other: map[string]int{}}
	v := reflect.ValueOf(d).Elem()
	read := map[string]bool{}
	for i := 0; i < v.NumField(); i++ {
		table := v.Type().Field(i).Tag.Get("table")
		if table == "" {
			continue
		}
		read[table] = true
		rows, ok := tables[table]
		if !ok || isNull(rows) {
			continue
		}
		if err := json.Unmarshal(rows, v.Field(i).Addr().Interface()); err != nil {
			return nil, fmt.Errorf("database.json: table %s: %w", table, err)
		}
	}
	for table, rows := range tables {
		if read[table] || isNull(rows) {
			continue
		}
		var list []json.RawMessage
		if err := json.Unmarshal(rows, &list); err != nil {
			return nil, fmt.Errorf("database.json: table %s: %w", table, err)
		}
		d.Other[table] = len(list)
	}
	return d, nil
}
