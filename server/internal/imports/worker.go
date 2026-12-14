package imports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// urlArgs is the job that imports one item.
type urlArgs struct {
	ItemID uuid.UUID `json:"item_id"`
}

func (urlArgs) Kind() string { return "recipe_import_url" }

// InsertOpts puts the job in its queue. A job runs again only when the
// server stopped or the database failed while it worked: a page that does
// not load is a result, not an error of the job.
func (urlArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queue, MaxAttempts: 3}
}

type urlWorker struct {
	river.WorkerDefaults[urlArgs]
	s *Service
}

// Timeout is long enough for a page, its picture and the conversion of the picture.
func (*urlWorker) Timeout(*river.Job[urlArgs]) time.Duration { return 4 * time.Minute }

func (w *urlWorker) Work(ctx context.Context, job *river.Job[urlArgs]) error {
	s := w.s
	item, err := s.q.ClaimImportItem(ctx, job.Args.ItemID)
	if errors.Is(err, pgx.ErrNoRows) {
		// The batch was deleted, or another run finished the item.
		return nil
	}
	if err != nil {
		return err
	}
	s.notify(item.BatchID)

	finish := store.FinishImportItemParams{ID: item.ID, Status: Failed, Warnings: []string{}}
	res, err := w.importItem(ctx, item)
	switch {
	case err == nil:
		finish.Status, finish.RecipeID = Done, &res.Recipe.ID
		for _, warning := range res.Warnings {
			finish.Warnings = append(finish.Warnings, string(warning))
		}
	case ctx.Err() != nil:
		// The server stops, or the job ran out of time. The item waits
		// again, and River runs the job again when it can.
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if job.Attempt >= job.MaxAttempts {
			finish.ErrorCode = CodeInterrupted
			err = s.q.FinishImportItem(release, finish)
		} else {
			err = s.q.ReleaseImportItem(release, item.ID)
		}
		s.notify(item.BatchID)
		return errors.Join(ctx.Err(), err)
	default:
		code, status := classify(err)
		if code == CodeInternal {
			s.log.ErrorContext(ctx, "import of a web address failed", "item", item.ID, "error", err)
			if job.Attempt < job.MaxAttempts {
				// For example the database did not answer. Try again later.
				_ = s.q.ReleaseImportItem(ctx, item.ID)
				s.notify(item.BatchID)
				return err
			}
		}
		finish.ErrorCode, finish.ErrorStatus = code, int32(status)
	}
	if err := s.q.FinishImportItem(ctx, finish); err != nil {
		return err
	}
	s.notify(item.BatchID)
	return nil
}

// errUserGone means the person who made the batch cannot own its recipes.
var errUserGone = errors.New("imports: the user of the batch is gone")

func (w *urlWorker) importItem(ctx context.Context, item store.ClaimImportItemRow) (scrape.Result, error) {
	if item.UserID == nil {
		return scrape.Result{}, errUserGone
	}
	user, err := w.s.q.GetUser(ctx, *item.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return scrape.Result{}, errUserGone
	}
	if err != nil {
		return scrape.Result{}, err
	}
	// The rights are those that the person has now, in the household of the batch.
	if user.GroupID != item.GroupID || user.HouseholdID != item.HouseholdID {
		return scrape.Result{}, errUserGone
	}
	actor := recipes.Actor{UserID: user.ID, GroupID: user.GroupID, HouseholdID: user.HouseholdID, Admin: user.IsAdmin}
	return w.s.importer.FromURL(ctx, actor, item.Url, scrape.Options{
		Tags: item.ImportTags, Categories: item.ImportCategories, CreateOrganizers: user.IsAdmin || user.CanOrganize,
	})
}

// classify gives the code of an error of an import, and the HTTP status
// of the site's answer when there is one.
func classify(err error) (code string, httpStatus int) {
	var (
		noPage  *scrape.FetchError
		invalid *recipes.InvalidError
	)
	switch {
	case errors.Is(err, errUserGone):
		return CodeUserGone, 0
	case errors.Is(err, scrape.ErrBadURL):
		return CodeBadURL, 0
	case errors.Is(err, scrape.ErrBlocked):
		return CodeBlocked, 0
	case errors.Is(err, scrape.ErrNoRecipe), errors.Is(err, scrape.ErrEmpty):
		return CodeNoRecipe, 0
	case errors.Is(err, scrape.ErrTooLarge):
		return CodeTooLarge, 0
	case errors.As(err, &noPage):
		return CodeFetchFailed, noPage.Status
	case errors.As(err, &invalid):
		return CodeInvalid, 0
	}
	return CodeInternal, 0
}
