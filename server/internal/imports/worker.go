package imports

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/goatcheese82/mealie/server/internal/ai"
	"github.com/goatcheese82/mealie/server/internal/aiimport"
	"github.com/goatcheese82/mealie/server/internal/doctext"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/store"
	"github.com/goatcheese82/mealie/server/internal/video"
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

// Timeout is long enough for the longest import: a video of which the
// server downloads the sound, has the speech written down, and has the
// recipe made by a slow model. Each of those steps has its own limit.
func (*urlWorker) Timeout(*river.Job[urlArgs]) time.Duration { return 25 * time.Minute }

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
	case errors.Is(err, ai.ErrRateLimited) && ctx.Err() == nil && job.Attempt < job.MaxAttempts:
		// The provider wants fewer requests. River runs the job again later.
		s.log.WarnContext(ctx, "the AI provider has a rate limit; the import waits", "item", item.ID, "attempt", job.Attempt)
		if rerr := s.q.ReleaseImportItem(ctx, item.ID); rerr != nil {
			return rerr
		}
		s.notify(item.BatchID)
		return err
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
		switch code {
		case CodeAIFailed, CodeAIBadAnswer, CodeVideoFailed, CodeToolMissing:
			// The person sees only the code. The log has the reason.
			s.log.WarnContext(ctx, "an import with a language model failed", "item", item.ID, "kind", item.Kind, "code", code, "error", err)
		}
		finish.ErrorCode, finish.ErrorStatus = code, int32(status)
	}
	if err := s.q.FinishImportItem(ctx, finish); err != nil {
		return err
	}
	if item.Kind == KindImages || item.Kind == KindDocument || item.Kind == KindApp {
		s.removeFiles(ctx, item.ID)
	}
	s.notify(item.BatchID)
	return nil
}

// errFilesGone means the uploaded files of an item are not in the data folder.
var errFilesGone = errors.New("imports: the files of the item are gone")

// files reads the uploaded files of an item.
func (s *Service) files(item store.ClaimImportItemRow) ([][]byte, error) {
	if len(item.Files) == 0 {
		return nil, errFilesGone
	}
	out := make([][]byte, len(item.Files))
	for i := range item.Files {
		data, err := os.ReadFile(filepath.Join(s.itemDir(item.ID), fileName(i)))
		if errors.Is(err, os.ErrNotExist) {
			return nil, errFilesGone
		}
		if err != nil {
			return nil, err
		}
		out[i] = data
	}
	return out, nil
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
	opts := scrape.Options{
		Tags: item.ImportTags, Categories: item.ImportCategories, CreateOrganizers: user.IsAdmin || user.CanOrganize,
	}
	switch item.Kind {
	case KindURL:
		if item.UseAi {
			return w.s.ai.FromURL(ctx, actor, item.Url, opts)
		}
		return w.s.importer.FromURL(ctx, actor, item.Url, opts)
	case KindVideo:
		return w.s.ai.FromVideo(ctx, actor, item.Url, opts)
	case KindImages:
		photos, err := w.s.files(item)
		if err != nil {
			return scrape.Result{}, err
		}
		return w.s.ai.FromImages(ctx, actor, photos, opts)
	case KindApp:
		return w.importApp(ctx, actor, item, opts)
	case KindDocument:
		docs, err := w.s.files(item)
		if err != nil {
			return scrape.Result{}, err
		}
		return w.s.ai.FromDocument(ctx, actor, item.Files[0], docs[0], opts)
	}
	return scrape.Result{}, fmt.Errorf("imports: an item of the kind %q", item.Kind)
}

// classify gives the code of an error of an import, and the HTTP status
// of the site's answer when there is one.
func classify(err error) (code string, httpStatus int) {
	var (
		noPage   *scrape.FetchError
		invalid  *recipes.InvalidError
		provider *ai.ProviderError
		download *video.DownloadError
	)
	switch {
	case errors.Is(err, errUserGone):
		return CodeUserGone, 0
	case errors.Is(err, ai.ErrOff):
		return CodeAIOff, 0
	case errors.Is(err, ai.ErrRateLimited):
		return CodeAIRateLimited, 0
	case errors.As(err, &provider):
		return CodeAIFailed, provider.Status
	case errors.Is(err, ai.ErrRefused), errors.Is(err, ai.ErrCutOff), errors.Is(err, ai.ErrBadAnswer):
		return CodeAIBadAnswer, 0
	case errors.Is(err, aiimport.ErrNoRecipe):
		return CodeNoRecipe, 0
	case errors.Is(err, aiimport.ErrNoSpeech):
		return CodeVideoNoText, 0
	case errors.Is(err, video.ErrTooLong):
		return CodeVideoTooLong, 0
	case errors.As(err, &download):
		return CodeVideoFailed, 0
	case errors.Is(err, video.ErrNoTool), errors.Is(err, doctext.ErrNoPDFTool), errors.Is(err, doctext.ErrNoPageTool), errors.Is(err, media.ErrNoImageTools):
		return CodeToolMissing, 0
	case errors.Is(err, doctext.ErrTooLarge):
		return CodeTooLarge, 0
	case errors.Is(err, errFilesGone), errors.Is(err, errBadItem), errors.Is(err, doctext.ErrUnsupported), errors.Is(err, doctext.ErrUnreadable), errors.Is(err, doctext.ErrNoText),
		errors.Is(err, media.ErrNotImage), errors.Is(err, media.ErrTooManyPixels), errors.Is(err, aiimport.ErrTooManyImages):
		return CodeBadFile, 0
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
