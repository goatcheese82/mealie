// Package imports imports recipes after the request returns. A batch is a
// list of web addresses, the photos or the document of one recipe, or the
// export file of another recipe app. Each address, each set of files and
// each recipe of an export is an item. A River worker imports each
// item, and the batch shows how far the work is.
package imports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/goatcheese82/mealie/server/internal/aiimport"
	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/doctext"
	"github.com/goatcheese82/mealie/server/internal/media"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/scrape"
	"github.com/goatcheese82/mealie/server/internal/social"
	"github.com/goatcheese82/mealie/server/internal/store"
)

const (
	// MaxURLs is the largest number of addresses in one batch.
	MaxURLs = 200
	// MaxWaiting is the largest number of addresses of one household that
	// can wait for the workers.
	MaxWaiting = 1000
	// MaxLineLength is the largest number of bytes in one line of a request.
	MaxLineLength = 4096
	// maxStoredURL is how much of a line that is not an address is kept.
	maxStoredURL = 2048
	// workers is how many addresses the server imports at the same time.
	workers = 2
	// queue is the River queue of the import jobs.
	queue = "recipe_imports"
	// listLimit is how many batches a list has.
	listLimit = 20
)

// The states of an item.
const (
	Pending = "pending"
	Running = "running"
	Done    = "done"
	Failed  = "failed"
)

// The kinds of an item.
const (
	// KindURL is a web page.
	KindURL = "url"
	// KindVideo is a video on the web.
	KindVideo = "video"
	// KindImages is one or more photos of one recipe.
	KindImages = "images"
	// KindDocument is one document.
	KindDocument = "document"
	// KindApp is one recipe of the export file of another app.
	KindApp = "app"
)

// The reasons that an item failed.
const (
	CodeBadURL      = "bad_url"
	CodeBlocked     = "blocked"
	CodeNoRecipe    = "no_recipe"
	CodeTooLarge    = "too_large"
	CodeFetchFailed = "fetch_failed"
	CodeInvalid     = "invalid_recipe"
	CodeUserGone    = "user_gone"
	CodeInterrupted = "interrupted"
	CodeInternal    = "internal"
	// The server has no model, or not the model that the item needs.
	CodeAIOff = "ai_off"
	// The provider of the model did not answer or answered with an error.
	CodeAIFailed = "ai_failed"
	// The provider refused the request because of a limit, three times.
	CodeAIRateLimited = "ai_rate_limited"
	// The model gave an answer that is not a recipe: it refused, the
	// answer was cut off, or it was not in the form that the server asked for.
	CodeAIBadAnswer = "ai_bad_answer"
	// The server cannot read the file.
	CodeBadFile = "bad_file"
	// A program that the import needs is not installed on the server.
	CodeToolMissing = "tool_missing"
	// yt-dlp could not get the video.
	CodeVideoFailed = "video_failed"
	// The video is longer than two hours, or it is a live stream.
	CodeVideoTooLong = "video_too_long"
	// The video has no subtitles, no description with a recipe, and no
	// speech that the server can write down.
	CodeVideoNoText = "video_no_text"
)

// appFile is the name of the file of the recipe of an item of an app, and
// appImage that of its picture. The list of an item shows these names.
const (
	appFile  = "recipe.json"
	appImage = "picture"
)

var (
	// ErrNotFound means the batch does not exist in the caller's household.
	ErrNotFound = errors.New("imports: not found")
	// ErrNoURLs means the request has no line with text.
	ErrNoURLs = errors.New("imports: no addresses")
	// ErrTooMany means the request has more than MaxURLs addresses.
	ErrTooMany = errors.New("imports: too many addresses")
	// ErrBusy means the household has too many addresses that wait.
	ErrBusy = errors.New("imports: too many addresses wait")
	// ErrAIOff means the server has no model for the import that the request asks for.
	ErrAIOff = errors.New("imports: the server has no model for this import")
	// ErrNoFiles means the request has no file.
	ErrNoFiles = errors.New("imports: no files")
	// ErrMixedFiles means the files are not the photos of one recipe and not one document.
	ErrMixedFiles = errors.New("imports: send photos of one recipe, or one document")
	// ErrFileType means the server cannot read a file of this kind.
	ErrFileType = errors.New("imports: a file of this kind cannot be read")
	// ErrFileTooLarge means a file is over its limit.
	ErrFileTooLarge = errors.New("imports: a file is too large")
)

// MaxAppFileBytes is the largest export file of an app.
const MaxAppFileBytes = 4 << 30

// Item is one address of a batch, or the files of one recipe.
type Item struct {
	ID uuid.UUID
	// Kind is one of the Kind constants.
	Kind string
	// URL is the web address. It is empty for photos and documents.
	URL string
	// Files are the names of the uploaded files.
	Files  []string
	Status string
	// ErrorCode says why the item failed. HTTPStatus is the status of the
	// site's answer when the code is CodeFetchFailed and the site answered.
	ErrorCode  string
	HTTPStatus int
	Warnings   []string
	// Recipe is the recipe that the import made. It is nil when the item
	// is not done, and when the recipe was deleted.
	Recipe *recipes.Ref
}

// Summary is a batch without its items.
type Summary struct {
	ID               uuid.UUID
	CreatedAt        time.Time
	ImportTags       bool
	ImportCategories bool
	// UseAI is true when a model reads the pages that have no recipe data.
	UseAI bool
	// Source is the app of an export file, or empty.
	Source string
	Total  int
	Done   int
	Failed int
}

// Finished reports whether no item waits.
func (s Summary) Finished() bool { return s.Done+s.Failed >= s.Total }

// Batch is a list of addresses and the state of each one.
type Batch struct {
	Summary
	Items []Item
}

// Options select what each import takes from its page.
type Options struct {
	Tags       bool
	Categories bool
	// UseAI lets a model read a page that has no recipe data.
	UseAI bool
	// Videos says that the addresses are videos.
	Videos bool
}

// Importer saves the recipe of one page, and a recipe that is a draft
// already. *scrape.Service is one.
type Importer interface {
	FromURL(ctx context.Context, a recipes.Actor, text string, opts scrape.Options) (scrape.Result, error)
	// SaveDraft saves a draft with its picture, or with the picture at its
	// ImageURL when image is nil.
	SaveDraft(ctx context.Context, a recipes.Actor, d scrape.Draft, image []byte, opts scrape.Options) (scrape.Result, error)
}

// Rater sets the rating of a person for a recipe. *social.Service is one.
type Rater interface {
	Rate(ctx context.Context, a recipes.Actor, recipeID uuid.UUID, rating *float64) (social.Marks, error)
}

// AIImporter saves recipes that a language model makes. *aiimport.Service is one.
type AIImporter interface {
	FromURL(ctx context.Context, a recipes.Actor, text string, opts scrape.Options) (scrape.Result, error)
	Abilities() aiimport.Abilities
	FromVideo(ctx context.Context, a recipes.Actor, text string, opts scrape.Options) (scrape.Result, error)
	FromImages(ctx context.Context, a recipes.Actor, photos [][]byte, opts scrape.Options) (scrape.Result, error)
	FromDocument(ctx context.Context, a recipes.Actor, fileName string, data []byte, opts scrape.Options) (scrape.Result, error)
}

// Upload is a file of a request.
type Upload struct {
	// Name is the file name as the person gave it.
	Name string
	Data []byte
}

// Service makes batches and runs the workers.
type Service struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	importer Importer
	ai       AIImporter
	rater    Rater
	// filesDir is where the uploaded files of the items wait.
	filesDir string
	log      *slog.Logger
	river    *river.Client[pgx.Tx]

	mu       sync.Mutex
	watchers map[uuid.UUID]map[chan struct{}]struct{}
	closing  chan struct{}
	closeOne sync.Once
}

// quiet drops the records below a warning. River writes its job counts
// every few seconds while it works, which fills the log of the server.
type quiet struct{ slog.Handler }

func (q quiet) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn && q.Handler.Enabled(ctx, level)
}

func (q quiet) WithAttrs(attrs []slog.Attr) slog.Handler { return quiet{q.Handler.WithAttrs(attrs)} }

func (q quiet) WithGroup(name string) slog.Handler { return quiet{q.Handler.WithGroup(name)} }

// New returns a Service. Call Start to run the workers. ai makes the
// recipes that need a language model, and rater keeps the ratings of the
// recipes of an export. dataDir is the data folder of the server: the
// uploaded files wait in its folder "imports".
func New(pool *pgxpool.Pool, importer Importer, ai AIImporter, rater Rater, dataDir string, log *slog.Logger) (*Service, error) {
	s := &Service{
		pool: pool, q: store.New(pool), importer: importer, ai: ai, rater: rater, filesDir: filepath.Join(dataDir, "imports"), log: log,
		watchers: map[uuid.UUID]map[chan struct{}]struct{}{}, closing: make(chan struct{}),
	}
	registry := river.NewWorkers()
	river.AddWorker(registry, &urlWorker{s: s})
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Queues:  map[string]river.QueueConfig{queue: {MaxWorkers: workers}},
		Workers: registry,
		Logger:  slog.New(quiet{log.Handler()}),
	})
	if err != nil {
		return nil, fmt.Errorf("imports: river client: %w", err)
	}
	s.river = client
	return s, nil
}

// Start runs the workers until Stop.
func (s *Service) Start(ctx context.Context) error {
	s.sweep(ctx)
	return s.river.Start(ctx)
}

// Abilities says which imports with a language model the server can do.
func (s *Service) Abilities() aiimport.Abilities { return s.ai.Abilities() }

// itemDir is the folder of the files of an item.
func (s *Service) itemDir(itemID uuid.UUID) string { return filepath.Join(s.filesDir, itemID.String()) }

// sweep removes the folders of files that no worker will read: the files
// of an item that is done, failed or deleted while the server was stopped.
func (s *Service) sweep(ctx context.Context) {
	entries, err := os.ReadDir(s.filesDir)
	if err != nil {
		return
	}
	waiting, err := s.q.ListWaitingImportFileItems(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "the old files of imports were not removed", "error", err)
		return
	}
	keep := map[string]bool{}
	for _, id := range waiting {
		keep[id.String()] = true
	}
	for _, e := range entries {
		if !keep[e.Name()] {
			if err := os.RemoveAll(filepath.Join(s.filesDir, e.Name())); err != nil {
				s.log.WarnContext(ctx, "the files of an import were not removed", "folder", e.Name(), "error", err)
			}
		}
	}
}

// Closing is closed when the server starts to stop. A stream of progress
// ends then, so that the HTTP server can stop.
func (s *Service) Closing() <-chan struct{} { return s.closing }

// Close ends the streams of progress. Call it before the HTTP server stops.
func (s *Service) Close() { s.closeOne.Do(func() { close(s.closing) }) }

// Stop stops the workers. An import that runs gets until ctx ends to
// finish. After that it is cancelled, and its address waits for the next start.
func (s *Service) Stop(ctx context.Context) error {
	s.Close()
	if err := s.river.Stop(ctx); err != nil {
		cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return s.river.StopAndCancel(cancelCtx)
	}
	return nil
}

// Watch gives a channel that gets a value each time the batch changes.
// Call stop when the watcher goes away.
func (s *Service) Watch(batchID uuid.UUID) (changes <-chan struct{}, stop func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if s.watchers[batchID] == nil {
		s.watchers[batchID] = map[chan struct{}]struct{}{}
	}
	s.watchers[batchID][ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.watchers[batchID], ch)
		if len(s.watchers[batchID]) == 0 {
			delete(s.watchers, batchID)
		}
		s.mu.Unlock()
	}
}

func (s *Service) notify(batchID uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.watchers[batchID] {
		select {
		case ch <- struct{}{}:
		default: // The watcher has a change that it did not read yet.
		}
	}
}

// itemRow is a row for the CreateImportItems query.
type itemRow struct {
	Position  int    `json:"position"`
	URL       string `json:"url"`
	Status    string `json:"status"`
	ErrorCode string `json:"error_code"`
}

// plan makes the items of a batch from the lines of a request. A line
// without text is left out, and so is an address that an earlier line has.
// A line that has no web address becomes an item that failed.
func plan(lines []string) []itemRow {
	var rows []itemRow
	seen := map[string]bool{}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		row := itemRow{Position: len(rows), Status: Pending}
		if address, err := scrape.FindURL(line); err == nil {
			row.URL = address
		} else {
			row.URL, row.Status, row.ErrorCode = strings.ToValidUTF8(cut(line, maxStoredURL), ""), Failed, CodeBadURL
		}
		if seen[row.URL] {
			continue
		}
		seen[row.URL] = true
		rows = append(rows, row)
	}
	return rows
}

// cut keeps at most max bytes of s.
func cut(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

// Create makes a batch for the actor and gives its addresses to the workers.
func (s *Service) Create(ctx context.Context, a recipes.Actor, lines []string, opts Options) (Batch, error) {
	can, kind := s.ai.Abilities(), KindURL
	if opts.Videos {
		kind, opts.UseAI = KindVideo, true
	}
	if (opts.UseAI && !can.Pages) || (opts.Videos && !can.Videos) {
		return Batch{}, ErrAIOff
	}
	rows := plan(lines)
	switch {
	case len(rows) == 0:
		return Batch{}, ErrNoURLs
	case len(rows) > MaxURLs:
		return Batch{}, ErrTooMany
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
		waiting, err := q.CountWaitingImportItems(ctx, store.CountWaitingImportItemsParams{HouseholdID: a.HouseholdID})
		if err != nil {
			return err
		}
		if waiting+int64(len(rows)) > MaxWaiting {
			return ErrBusy
		}
		batch, err := q.CreateImportBatch(ctx, store.CreateImportBatchParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, UserID: &a.UserID,
			ImportTags: opts.Tags, ImportCategories: opts.Categories, UseAi: opts.UseAI,
		})
		if err != nil {
			return err
		}
		batchID = batch.ID
		items, err := q.CreateImportItems(ctx, store.CreateImportItemsParams{BatchID: batch.ID, Kind: kind, Rows: raw})
		if err != nil {
			return err
		}
		var jobs []river.InsertManyParams
		for _, item := range items {
			if item.Status == Pending {
				jobs = append(jobs, river.InsertManyParams{Args: urlArgs{ItemID: item.ID}})
			}
		}
		if len(jobs) == 0 {
			return nil
		}
		// The jobs are in the same transaction: a batch has its jobs or does not exist.
		_, err = s.river.InsertManyTx(ctx, tx, jobs)
		return err
	})
	if err != nil {
		return Batch{}, err
	}
	return s.Get(ctx, catalog.Scope{GroupID: a.GroupID, HouseholdID: a.HouseholdID}, batchID)
}

// Get returns a batch of the caller's household.
func (s *Service) Get(ctx context.Context, sc catalog.Scope, id uuid.UUID) (Batch, error) {
	row, err := s.q.GetImportBatch(ctx, store.GetImportBatchParams{ID: id, HouseholdID: sc.HouseholdID, GroupID: sc.GroupID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Batch{}, ErrNotFound
	}
	if err != nil {
		return Batch{}, err
	}
	rows, err := s.q.ListImportItems(ctx, id)
	if err != nil {
		return Batch{}, err
	}
	b := Batch{
		Summary: Summary{
			ID: row.ID, CreatedAt: row.CreatedAt, ImportTags: row.ImportTags, ImportCategories: row.ImportCategories,
			UseAI: row.UseAi, Source: row.Source, Total: len(rows),
		},
		Items: make([]Item, len(rows)),
	}
	for i, r := range rows {
		item := Item{
			ID: r.ID, Kind: r.Kind, URL: r.Url, Files: r.Files, Status: r.Status, ErrorCode: r.ErrorCode,
			HTTPStatus: int(r.ErrorStatus), Warnings: r.Warnings,
		}
		if item.Warnings == nil {
			item.Warnings = []string{}
		}
		if item.Files == nil {
			item.Files = []string{}
		}
		if r.RecipeID != nil && r.RecipeName != nil && r.RecipeSlug != nil {
			item.Recipe = &recipes.Ref{ID: *r.RecipeID, Name: *r.RecipeName, Slug: *r.RecipeSlug}
		}
		switch r.Status {
		case Done:
			b.Done++
		case Failed:
			b.Failed++
		}
		b.Items[i] = item
	}
	return b, nil
}

// List returns the newest batches of the caller's household.
func (s *Service) List(ctx context.Context, sc catalog.Scope) ([]Summary, error) {
	rows, err := s.q.ListImportBatches(ctx, store.ListImportBatchesParams{
		HouseholdID: sc.HouseholdID, GroupID: sc.GroupID, Lim: listLimit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, r := range rows {
		out[i] = Summary{
			ID: r.ID, CreatedAt: r.CreatedAt, ImportTags: r.ImportTags, ImportCategories: r.ImportCategories,
			UseAI: r.UseAi, Source: r.Source, Total: int(r.Total), Done: int(r.Done), Failed: int(r.Failed),
		}
	}
	return out, nil
}

// Delete removes a batch. Its addresses that still wait are not imported.
// The recipes that it made stay.
func (s *Service) Delete(ctx context.Context, sc catalog.Scope, id uuid.UUID) error {
	withFiles, err := s.q.ListImportFileItems(ctx, store.ListImportFileItemsParams{ID: id, HouseholdID: sc.HouseholdID, GroupID: sc.GroupID})
	if err != nil {
		return err
	}
	defer func() {
		for _, itemID := range withFiles {
			s.removeFiles(ctx, itemID)
		}
	}()
	n, err := s.q.DeleteImportBatch(ctx, store.DeleteImportBatchParams{ID: id, HouseholdID: sc.HouseholdID, GroupID: sc.GroupID})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	s.notify(id)
	return nil
}

// removeFiles removes the uploaded files of an item.
func (s *Service) removeFiles(ctx context.Context, itemID uuid.UUID) {
	if err := os.RemoveAll(s.itemDir(itemID)); err != nil {
		s.log.WarnContext(ctx, "the files of an import were not removed", "item", itemID, "error", err)
	}
}

// fileName is the name of the file of an upload in the folder of its item:
// its number in the request. The name that the person gave is not a path.
func fileName(i int) string { return fmt.Sprintf("%02d", i) }

// CreateFromFiles makes a batch with one item for the actor: the photos of
// one recipe, or one document. A model makes the recipe from them.
func (s *Service) CreateFromFiles(ctx context.Context, a recipes.Actor, uploads []Upload) (Batch, error) {
	if len(uploads) == 0 {
		return Batch{}, ErrNoFiles
	}
	can := s.ai.Abilities()
	kind, err := kindOf(uploads, can)
	if err != nil {
		return Batch{}, err
	}
	names := make([]string, len(uploads))
	for i, u := range uploads {
		names[i] = media.CleanFileName(u.Name)
	}

	itemID, err := uuid.NewV7()
	if err != nil {
		return Batch{}, err
	}
	dir := s.itemDir(itemID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return Batch{}, err
	}
	saved := false
	defer func() {
		if !saved {
			s.removeFiles(context.WithoutCancel(ctx), itemID)
		}
	}()
	for i, u := range uploads {
		if err := os.WriteFile(filepath.Join(dir, fileName(i)), u.Data, 0o640); err != nil {
			return Batch{}, err
		}
	}

	var batchID uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.DeleteOldImportBatches(ctx, a.HouseholdID); err != nil {
			return err
		}
		waiting, err := q.CountWaitingImportItems(ctx, store.CountWaitingImportItemsParams{HouseholdID: a.HouseholdID})
		if err != nil {
			return err
		}
		if waiting+1 > MaxWaiting {
			return ErrBusy
		}
		batch, err := q.CreateImportBatch(ctx, store.CreateImportBatchParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, UserID: &a.UserID, UseAi: true,
		})
		if err != nil {
			return err
		}
		batchID = batch.ID
		if err := q.CreateImportFileItem(ctx, store.CreateImportFileItemParams{ID: itemID, BatchID: batch.ID, Kind: kind, Files: names}); err != nil {
			return err
		}
		_, err = s.river.InsertTx(ctx, tx, urlArgs{ItemID: itemID}, nil)
		return err
	})
	if err != nil {
		return Batch{}, err
	}
	saved = true
	return s.Get(ctx, catalog.Scope{GroupID: a.GroupID, HouseholdID: a.HouseholdID}, batchID)
}

// kindOf decides what the uploads are: the photos of one recipe, or one
// document. The start of a file says if it is a picture; the extension of
// its name says which document it is.
func kindOf(uploads []Upload, can aiimport.Abilities) (string, error) {
	pictures := 0
	for _, u := range uploads {
		if media.IsImage(u.Data) {
			pictures++
		}
	}
	switch {
	case pictures == len(uploads):
		if !can.Photos {
			return "", ErrAIOff
		}
		if pictures > aiimport.MaxImages {
			return "", ErrTooMany
		}
		for _, u := range uploads {
			if len(u.Data) > aiimport.MaxImageBytes {
				return "", ErrFileTooLarge
			}
		}
		return KindImages, nil
	case pictures > 0 || len(uploads) > 1:
		return "", ErrMixedFiles
	}
	doc := uploads[0]
	if !doctext.Supported(doc.Name) {
		return "", ErrFileType
	}
	if len(can.Documents) == 0 {
		return "", ErrAIOff
	}
	supported := false
	for _, ext := range can.Documents {
		supported = supported || ext == doctext.Extension(doc.Name)
	}
	if !supported {
		// A PDF on a server without pdftotext.
		return "", ErrFileType
	}
	if len(doc.Data) > doctext.MaxFileBytes {
		return "", ErrFileTooLarge
	}
	return KindDocument, nil
}
