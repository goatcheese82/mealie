// Package integrations sends data of a household to other programs. A
// recipe action is a button on the recipe page that opens an address or
// sends the recipe to one. A webhook gets the meal plan of the day, each
// day at its time. A notifier tells a chat or push service when something
// happens in the household.
//
// The server sends only through the address guard of internal/safehttp,
// so a person cannot make it call a program on the network of the server.
package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/safehttp"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Errors that the API maps to HTTP statuses.
var (
	ErrNotFound = errors.New("integrations: not found")
	// ErrNoName means that an action has no title or a webhook has no name.
	ErrNoName = errors.New("integrations: a name is necessary")
	// ErrBadURL means that an address is not an http or https address.
	ErrBadURL = errors.New("integrations: the address must start with http:// or https:// and name a host")
	// ErrTooMany means that the household has the most actions or
	// webhooks it can have.
	ErrTooMany = errors.New("integrations: too many")
	// ErrNotPost means that a person asked the server to run an action
	// that only opens an address in the browser.
	ErrNotPost = errors.New("integrations: the server runs only the actions that send")
	// ErrBadTime means that a time of day is not from 00:00 to 23:59.
	ErrBadTime = errors.New("integrations: the time of day must be from 00:00 to 23:59")
)

// Limits.
const (
	// MaxActions and MaxWebhooks are for one household.
	MaxActions  = 50
	MaxWebhooks = 20
	MaxName     = 100
	MaxURL      = 2000
	// SendTimeout is how long the server waits for one address.
	SendTimeout = 15 * time.Second
)

// The kinds of recipe actions.
const (
	// KindLink opens the address in the browser of the person.
	KindLink = "link"
	// KindPost lets the server send the recipe to the address.
	KindPost = "post"
)

// The problems of a send.
const (
	// ProblemBlocked: the server must not connect to the address.
	ProblemBlocked = "blocked"
	// ProblemStatus: the address answered, and not with a 2xx status.
	ProblemStatus = "status"
	// ProblemUnreachable: no answer came in time.
	ProblemUnreachable = "unreachable"
)

// Result says how a send ended.
type Result struct {
	// Problem is empty when the address took the data.
	Problem string
	// Status is the HTTP status of the answer for ProblemStatus.
	Status int
}

// OK reports whether the address took the data.
func (r Result) OK() bool { return r.Problem == "" }

// Poster sends JSON to an address. *safehttp.Client is one.
type Poster interface {
	PostJSON(ctx context.Context, rawURL string, body []byte) error
}

// Planner gives the meal plan. *planner.Service is one.
type Planner interface {
	List(ctx context.Context, a recipes.Actor, from, to time.Time) ([]planner.Entry, error)
}

// Config is what a Service needs.
type Config struct {
	Pool *pgxpool.Pool
	// HTTP is the address guard. Every send goes through it.
	HTTP    Guard
	Planner Planner
	// BaseURL is the public address of the server, without a slash at the end.
	BaseURL string
	// Zone is the time zone of the server. The times of day of the
	// webhooks are in it.
	Zone *time.Location
	// NotifierServices are the Shoutrrr services that notifiers can use.
	// Empty allows every one of AllServices.
	NotifierServices []string
	Log              *slog.Logger
}

// Service keeps the recipe actions and the webhooks, and sends.
type Service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	http    Guard
	planner Planner
	baseURL string
	zone    *time.Location
	log     *slog.Logger
	river   *river.Client[pgx.Tx]
	// services are the Shoutrrr services that notifiers can use.
	services []string
}

// quiet drops the records below a warning. River writes its job counts
// every few seconds while it works, which fills the log of the server.
type quiet struct{ slog.Handler }

func (q quiet) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn && q.Handler.Enabled(ctx, level)
}

func (q quiet) WithAttrs(attrs []slog.Attr) slog.Handler { return quiet{q.Handler.WithAttrs(attrs)} }

func (q quiet) WithGroup(name string) slog.Handler { return quiet{q.Handler.WithGroup(name)} }

const (
	queue   = "integrations"
	workers = 4
)

// New returns a Service. Call Start to run the workers that send to the
// webhooks.
func New(cfg Config) (*Service, error) {
	if cfg.Zone == nil {
		cfg.Zone = time.UTC
	}
	s := &Service{
		pool: cfg.Pool, q: store.New(cfg.Pool), http: cfg.HTTP, planner: cfg.Planner,
		baseURL: strings.TrimRight(cfg.BaseURL, "/"), zone: cfg.Zone, log: cfg.Log,
	}
	allowed, err := allowServices(cfg.NotifierServices)
	if err != nil {
		return nil, err
	}
	s.services = allowed
	registry := river.NewWorkers()
	river.AddWorker(registry, &webhookWorker{s: s})
	river.AddWorker(registry, &notifyWorker{s: s})
	client, err := river.NewClient(riverpgxv5.New(cfg.Pool), &river.Config{
		Queues:  map[string]river.QueueConfig{queue: {MaxWorkers: workers}},
		Workers: registry,
		Logger:  slog.New(quiet{cfg.Log.Handler()}),
	})
	if err != nil {
		return nil, fmt.Errorf("integrations: river client: %w", err)
	}
	s.river = client
	return s, nil
}

// Start runs the workers until Stop.
func (s *Service) Start(ctx context.Context) error { return s.river.Start(ctx) }

// Stop stops the workers. A send that runs gets until ctx ends to finish.
func (s *Service) Stop(ctx context.Context) error {
	if err := s.river.Stop(ctx); err != nil {
		cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return s.river.StopAndCancel(cancelCtx)
	}
	return nil
}

// Zone is the time zone of the times of day of the webhooks.
func (s *Service) Zone() *time.Location { return s.zone }

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// cleanURL checks an address that a person wrote. It must be an http or
// https address with a host. The text stays as the person wrote it: the
// address of a link action has fields such as ${slug} in it.
func cleanURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > MaxURL || strings.ContainsAny(raw, " \t\r\n") {
		return "", ErrBadURL
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", ErrBadURL
	}
	return raw, nil
}

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len([]rune(name)) > MaxName {
		return "", ErrNoName
	}
	return name, nil
}

// locked runs fn in a transaction that holds the lock of the household.
func (s *Service) locked(ctx context.Context, householdID uuid.UUID, fn func(q *store.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	if err := q.LockIntegrations(ctx, householdID); err != nil {
		return err
	}
	if err := fn(q); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// send posts body to the address and says how it ended. It waits at most
// SendTimeout.
func (s *Service) send(ctx context.Context, rawURL string, body []byte) Result {
	ctx, cancel := context.WithTimeout(ctx, SendTimeout)
	defer cancel()
	err := s.http.PostJSON(ctx, rawURL, body)
	var status *safehttp.StatusError
	switch {
	case err == nil:
		return Result{}
	case errors.As(err, &status):
		return Result{Problem: ProblemStatus, Status: status.Code}
	case errors.Is(err, safehttp.ErrBlocked), errors.Is(err, safehttp.ErrBadURL):
		return Result{Problem: ProblemBlocked}
	default:
		return Result{Problem: ProblemUnreachable}
	}
}

// ActionInput is what a person writes for a recipe action.
type ActionInput struct {
	Kind  string
	Title string
	URL   string
}

func (in *ActionInput) clean() error {
	var err error
	if in.Title, err = cleanName(in.Title); err != nil {
		return err
	}
	if in.URL, err = cleanURL(in.URL); err != nil {
		return err
	}
	if in.Kind != KindLink && in.Kind != KindPost {
		return fmt.Errorf("integrations: unknown kind %q", in.Kind)
	}
	return nil
}

// Actions returns the recipe actions of the actor's household by title.
func (s *Service) Actions(ctx context.Context, a recipes.Actor) ([]store.RecipeAction, error) {
	return s.q.ListRecipeActions(ctx, a.HouseholdID)
}

// CreateAction makes a recipe action for the actor's household.
func (s *Service) CreateAction(ctx context.Context, a recipes.Actor, in ActionInput) (store.RecipeAction, error) {
	if err := in.clean(); err != nil {
		return store.RecipeAction{}, err
	}
	var out store.RecipeAction
	err := s.locked(ctx, a.HouseholdID, func(q *store.Queries) error {
		n, err := q.CountRecipeActions(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		if n >= MaxActions {
			return ErrTooMany
		}
		out, err = q.CreateRecipeAction(ctx, store.CreateRecipeActionParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, Kind: in.Kind, Title: in.Title, Url: in.URL,
		})
		return err
	})
	return out, err
}

// UpdateAction changes a recipe action of the actor's household.
func (s *Service) UpdateAction(ctx context.Context, a recipes.Actor, id uuid.UUID, in ActionInput) (store.RecipeAction, error) {
	if err := in.clean(); err != nil {
		return store.RecipeAction{}, err
	}
	out, err := s.q.UpdateRecipeAction(ctx, store.UpdateRecipeActionParams{
		ID: id, HouseholdID: a.HouseholdID, Kind: in.Kind, Title: in.Title, Url: in.URL,
	})
	return out, mapErr(err)
}

// DeleteAction deletes a recipe action of the actor's household.
func (s *Service) DeleteAction(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	n, err := s.q.DeleteRecipeAction(ctx, store.DeleteRecipeActionParams{ID: id, HouseholdID: a.HouseholdID})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// actionPayload is what a "post" action sends.
type actionPayload struct {
	Event  string        `json:"event"`
	SentAt time.Time     `json:"sentAt"`
	Action payloadAction `json:"action"`
	// Scale is how many times the person makes the recipe: 2 is a double batch.
	Scale float64 `json:"scale"`
	// RecipeURL is the address of the page of the recipe.
	RecipeURL string `json:"recipeUrl"`
	// Recipe is the recipe as GET /api/v1/recipes/{id} gives it.
	Recipe json.RawMessage `json:"recipe"`
}

type payloadAction struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

// ActionEvent is the value of "event" in the data of a "post" action.
const ActionEvent = "recipe.action"

// RunAction sends a recipe to the address of a "post" action of the
// actor's household, and says how it ended. recipe is the recipe as the
// API gives it, and slug is its slug. The caller checks that the actor can
// read the recipe.
func (s *Service) RunAction(ctx context.Context, a recipes.Actor, id uuid.UUID, slug string, recipe json.RawMessage, scale float64, now time.Time) (Result, error) {
	action, err := s.q.GetRecipeAction(ctx, store.GetRecipeActionParams{ID: id, HouseholdID: a.HouseholdID})
	if err != nil {
		return Result{}, mapErr(err)
	}
	if action.Kind != KindPost {
		return Result{}, ErrNotPost
	}
	body, err := json.Marshal(actionPayload{
		Event: ActionEvent, SentAt: now.UTC().Truncate(time.Second), Action: payloadAction{ID: action.ID, Title: action.Title},
		Scale: scale, RecipeURL: s.baseURL + "/recipe/" + url.PathEscape(slug), Recipe: recipe,
	})
	if err != nil {
		return Result{}, err
	}
	res := s.send(ctx, action.Url, body)
	if !res.OK() {
		s.log.WarnContext(ctx, "a recipe action did not reach its address", "action", action.ID, "problem", res.Problem, "status", res.Status)
	}
	return res, nil
}
