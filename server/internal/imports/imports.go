// Package imports imports recipes from a list of web addresses after the
// request returns. A batch is the list, and each address is an item. A
// River worker imports each item, and the batch shows how far the work is.
package imports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/scrape"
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
)

// Item is one address of a batch.
type Item struct {
	ID     uuid.UUID
	URL    string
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
	Total            int
	Done             int
	Failed           int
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
}

// Importer saves the recipe of one page. *scrape.Service is one.
type Importer interface {
	FromURL(ctx context.Context, a recipes.Actor, text string, opts scrape.Options) (scrape.Result, error)
}

// Service makes batches and runs the workers.
type Service struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	importer Importer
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

// New returns a Service. Call Start to run the workers.
func New(pool *pgxpool.Pool, importer Importer, log *slog.Logger) (*Service, error) {
	s := &Service{
		pool: pool, q: store.New(pool), importer: importer, log: log,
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
	return s.river.Start(ctx)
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
		waiting, err := q.CountWaitingImportItems(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		if waiting+int64(len(rows)) > MaxWaiting {
			return ErrBusy
		}
		batch, err := q.CreateImportBatch(ctx, store.CreateImportBatchParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, UserID: &a.UserID,
			ImportTags: opts.Tags, ImportCategories: opts.Categories,
		})
		if err != nil {
			return err
		}
		batchID = batch.ID
		items, err := q.CreateImportItems(ctx, store.CreateImportItemsParams{BatchID: batch.ID, Rows: raw})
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
			Total: len(rows),
		},
		Items: make([]Item, len(rows)),
	}
	for i, r := range rows {
		item := Item{
			ID: r.ID, URL: r.Url, Status: r.Status, ErrorCode: r.ErrorCode, HTTPStatus: int(r.ErrorStatus),
			Warnings: r.Warnings,
		}
		if item.Warnings == nil {
			item.Warnings = []string{}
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
			Total: int(r.Total), Done: int(r.Done), Failed: int(r.Failed),
		}
	}
	return out, nil
}

// Delete removes a batch. Its addresses that still wait are not imported.
// The recipes that it made stay.
func (s *Service) Delete(ctx context.Context, sc catalog.Scope, id uuid.UUID) error {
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
