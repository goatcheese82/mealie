package admin

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// StaleAfter is the age of an unfinished upload that the clean-up removes.
// An upload that runs is younger.
const StaleAfter = time.Hour

// staleRestoreAfter is the age of the folder of a restore that stopped.
// A restore of a large backup can take long, so it is older than StaleAfter.
const staleRestoreAfter = 24 * time.Hour

// Storage is what the data folder holds.
type Storage struct {
	// DataBytes is the size of the whole data folder.
	DataBytes int64
	// RecipeBytes is the size of the images and files of the recipes.
	RecipeBytes int64
	// ImportBytes is the size of the uploaded files that wait for an import.
	ImportBytes int64
	// BackupBytes is the size of the backups.
	BackupBytes int64
	// OrphanFolders are folders of recipes that are gone, older than
	// StaleAfter, and OrphanBytes their size.
	OrphanFolders int
	OrphanBytes   int64
	// StaleUploads are image uploads, backup uploads and restores that did
	// not finish, and StaleBytes their size.
	StaleUploads int
	StaleBytes   int64
}

// Cleaned says what the clean-up removed.
type Cleaned struct {
	OrphanFolders int
	StaleUploads  int
	Bytes         int64
}

func (s *Service) recipesDir() string { return filepath.Join(s.dataDir, "recipes") }

// size returns the size of the files under a path. A path that does not
// exist has the size 0.
func size(path string) (int64, error) {
	var total int64
	err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// unfinished finds the files of backups and restores that stopped.
func (s *Service) unfinished(now time.Time) []string {
	var out []string
	old := func(dir, prefix string, age time.Duration) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if !strings.HasPrefix(e.Name(), prefix) {
				continue
			}
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > age {
				out = append(out, filepath.Join(dir, e.Name()))
			}
		}
	}
	old(s.dataDir, ".restore-", staleRestoreAfter)
	old(filepath.Join(s.dataDir, "backups"), ".new-", StaleAfter)
	return out
}

// leftovers finds what the clean-up removes: the folders of recipes that
// are gone, and the image uploads, backup uploads and restores that did
// not finish.
func (s *Service) leftovers(ctx context.Context, now time.Time) (orphans, stale []string, err error) {
	ids, err := s.q.ListAllRecipeIDs(ctx)
	if err != nil {
		return nil, nil, err
	}
	stale = s.unfinished(now)
	known := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		known[id] = true
	}
	entries, err := os.ReadDir(s.recipesDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, stale, nil
	}
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		path := filepath.Join(s.recipesDir(), e.Name())
		id, err := uuid.Parse(e.Name())
		if !e.IsDir() || err != nil {
			// Not a folder of the server. It stays.
			continue
		}
		if !known[id] {
			// A recipe that is made now can have its folder before the
			// list above has its row. A young folder stays.
			if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > StaleAfter {
				orphans = append(orphans, path)
			}
			continue
		}
		uploads, err := os.ReadDir(filepath.Join(path, "images"))
		if err != nil {
			continue
		}
		for _, u := range uploads {
			if !u.IsDir() || !strings.HasPrefix(u.Name(), ".upload-") {
				continue
			}
			if info, err := u.Info(); err == nil && now.Sub(info.ModTime()) > StaleAfter {
				stale = append(stale, filepath.Join(path, "images", u.Name()))
			}
		}
	}
	return orphans, stale, nil
}

// Storage measures the data folder.
func (s *Service) Storage(ctx context.Context) (Storage, error) {
	var out Storage
	var err error
	if out.DataBytes, err = size(s.dataDir); err != nil {
		return out, err
	}
	if out.RecipeBytes, err = size(s.recipesDir()); err != nil {
		return out, err
	}
	if out.ImportBytes, err = size(filepath.Join(s.dataDir, "imports")); err != nil {
		return out, err
	}
	if out.BackupBytes, err = size(filepath.Join(s.dataDir, "backups")); err != nil {
		return out, err
	}
	orphans, stale, err := s.leftovers(ctx, time.Now())
	if err != nil {
		return out, err
	}
	out.OrphanFolders, out.StaleUploads = len(orphans), len(stale)
	for _, p := range orphans {
		n, err := size(p)
		if err != nil {
			return out, err
		}
		out.OrphanBytes += n
	}
	for _, p := range stale {
		n, err := size(p)
		if err != nil {
			return out, err
		}
		out.StaleBytes += n
	}
	return out, nil
}

// Clean removes the folders of recipes that are gone and the unfinished
// uploads and restores.
func (s *Service) Clean(ctx context.Context) (Cleaned, error) {
	var out Cleaned
	orphans, stale, err := s.leftovers(ctx, time.Now())
	if err != nil {
		return out, err
	}
	remove := func(list []string, count *int) {
		for _, p := range list {
			n, _ := size(p)
			if err := os.RemoveAll(p); err != nil {
				s.log.WarnContext(ctx, "a file of the clean-up was not removed", "path", p, "error", err)
				continue
			}
			out.Bytes += n
			*count++
		}
	}
	remove(orphans, &out.OrphanFolders)
	remove(stale, &out.StaleUploads)
	return out, nil
}
