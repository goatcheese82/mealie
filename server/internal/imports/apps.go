package imports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/goatcheese82/mealie/server/internal/appimport"
	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// appRecipe is the file of an item of an app: the recipe as the export
// file has it.
type appRecipe struct {
	Draft  json.RawMessage `json:"draft"`
	Rating float64         `json:"rating,omitempty"`
}

// appRow is a row for the CreateImportAppItems query.
type appRow struct {
	ID        uuid.UUID `json:"id"`
	Position  int       `json:"position"`
	URL       string    `json:"url"`
	Files     []string  `json:"files"`
	Status    string    `json:"status"`
	ErrorCode string    `json:"error_code"`
}

// CreateFromApp makes a batch of the recipes of the export file of
// another app, and gives them to the workers. The file is read from body,
// which can be as large as MaxAppFileBytes. The error is one of
// appimport's when the file is not an export of the app.
func (s *Service) CreateFromApp(ctx context.Context, a recipes.Actor, app string, body io.Reader, opts Options) (Batch, error) {
	if !appimport.Known(app) {
		return Batch{}, appimport.ErrUnknownApp
	}
	if err := os.MkdirAll(s.filesDir, 0o750); err != nil {
		return Batch{}, err
	}
	// The file goes to the disk as it arrives: an export with its pictures
	// can be larger than the memory of the server.
	tmp, err := os.CreateTemp(s.filesDir, ".upload-*")
	if err != nil {
		return Batch{}, err
	}
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}()
	size, err := io.Copy(tmp, io.LimitReader(body, MaxAppFileBytes+1))
	if err != nil {
		return Batch{}, fmt.Errorf("imports: read the upload: %w", err)
	}
	if size > MaxAppFileBytes {
		return Batch{}, ErrFileTooLarge
	}
	if size == 0 {
		return Batch{}, ErrNoFiles
	}

	var rows []appRow
	saved := false
	defer func() {
		if !saved {
			for _, r := range rows {
				if len(r.Files) > 0 {
					s.removeFiles(context.WithoutCancel(ctx), r.ID)
				}
			}
		}
	}()
	pending := 0
	err = appimport.Read(app, tmp, size, func(rec appimport.Recipe) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		row := appRow{ID: id, Position: len(rows), URL: rec.Name, Files: []string{}, Status: Pending}
		if rec.Problem != nil {
			row.Status, row.ErrorCode = Failed, CodeBadFile
			rows = append(rows, row)
			return nil
		}
		// The row is in the list before its files exist, so that they are
		// removed when a later step fails.
		rows = append(rows, row)
		files, err := s.writeApp(id, rec)
		if err != nil {
			return err
		}
		rows[len(rows)-1].Files = files
		pending++
		return nil
	})
	if err != nil {
		return Batch{}, err
	}

	raw, err := json.Marshal(rows)
	if err != nil {
		return Batch{}, err
	}
	var batchID uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteOldImportBatches(ctx, a.HouseholdID); err != nil {
			return err
		}
		waiting, err := q.CountWaitingImportItems(ctx, store.CountWaitingImportItemsParams{HouseholdID: a.HouseholdID, Apps: true})
		if err != nil {
			return err
		}
		if waiting+int64(pending) > appimport.MaxRecipes {
			return ErrBusy
		}
		batch, err := q.CreateImportBatch(ctx, store.CreateImportBatchParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, UserID: &a.UserID,
			ImportTags: opts.Tags, ImportCategories: opts.Categories, Source: app,
		})
		if err != nil {
			return err
		}
		batchID = batch.ID
		if err := q.CreateImportAppItems(ctx, store.CreateImportAppItemsParams{BatchID: batch.ID, Rows: raw}); err != nil {
			return err
		}
		var jobs []river.InsertManyParams
		for _, r := range rows {
			if r.Status == Pending {
				jobs = append(jobs, river.InsertManyParams{Args: urlArgs{ItemID: r.ID}})
			}
		}
		if len(jobs) == 0 {
			return nil
		}
		// The jobs are in the same transaction: a batch has its jobs or does not exist.
		_, err = s.river.InsertManyFastTx(ctx, tx, jobs)
		return err
	})
	if err != nil {
		return Batch{}, err
	}
	saved = true
	return s.Get(ctx, catalog.Scope{GroupID: a.GroupID, HouseholdID: a.HouseholdID}, batchID)
}

// writeApp writes the files of an item of an app and gives their names.
func (s *Service) writeApp(id uuid.UUID, rec appimport.Recipe) ([]string, error) {
	draft, err := json.Marshal(rec.Draft)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(appRecipe{Draft: draft, Rating: rec.Rating})
	if err != nil {
		return nil, err
	}
	dir := s.itemDir(id)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, fileName(0)), data, 0o640); err != nil {
		return nil, err
	}
	if rec.Image == nil {
		return []string{appFile}, nil
	}
	if err := os.WriteFile(filepath.Join(dir, fileName(1)), rec.Image, 0o640); err != nil {
		return nil, err
	}
	return []string{appFile, appImage}, nil
}

// errBadItem means the file of an item of an app cannot be read.
var errBadItem = errors.New("imports: the file of the recipe cannot be read")

// importApp saves the recipe of an item of an app.
func (w *urlWorker) importApp(ctx context.Context, actor recipes.Actor, item store.ClaimImportItemRow, opts scrape.Options) (scrape.Result, error) {
	files, err := w.s.files(item)
	if err != nil {
		return scrape.Result{}, err
	}
	var rec appRecipe
	if err := json.Unmarshal(files[0], &rec); err != nil {
		return scrape.Result{}, fmt.Errorf("%w: %v", errBadItem, err)
	}
	var d scrape.Draft
	if err := json.Unmarshal(rec.Draft, &d); err != nil {
		return scrape.Result{}, fmt.Errorf("%w: %v", errBadItem, err)
	}
	var image []byte
	if len(files) > 1 {
		image = files[1]
	}
	res, err := w.s.importer.SaveDraft(ctx, actor, d, image, opts)
	if err != nil {
		return res, err
	}
	if rec.Rating > 0 && w.s.rater != nil {
		// The recipe is saved. A rating that does not work is only logged.
		if _, err := w.s.rater.Rate(ctx, actor, res.Recipe.ID, &rec.Rating); err != nil {
			w.s.log.WarnContext(ctx, "the rating of an imported recipe was not saved", "recipe", res.Recipe.ID, "error", err)
		}
	}
	return res, nil
}
