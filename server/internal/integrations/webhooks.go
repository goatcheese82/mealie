package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// WebhookInput is what a person writes for a webhook.
type WebhookInput struct {
	Name    string
	URL     string
	Enabled bool
	// Minute is the time of day as minutes after midnight, in the time
	// zone of the server.
	Minute int
}

func (in *WebhookInput) clean() error {
	var err error
	if in.Name, err = cleanName(in.Name); err != nil {
		return err
	}
	if in.URL, err = cleanURL(in.URL); err != nil {
		return err
	}
	if in.Minute < 0 || in.Minute > 1439 {
		return ErrBadTime
	}
	return nil
}

// today returns the day of now in the zone of the server, and the minutes
// after its midnight.
func (s *Service) today(now time.Time) (day time.Time, minute int) {
	local := now.In(s.zone)
	return planner.Day(local.Date()), local.Hour()*60 + local.Minute()
}

// ranToday is the "last run" day of a webhook that a person saved now. A
// webhook whose time of day has passed waits for tomorrow, so that saving
// it does not send. A webhook whose time has not come is sent today, also
// when it was sent today at its old time.
func (s *Service) ranToday(in WebhookInput, now time.Time) *time.Time {
	day, minute := s.today(now)
	if in.Minute <= minute {
		return &day
	}
	return nil
}

// Webhooks returns the webhooks of the actor's household by time of day.
func (s *Service) Webhooks(ctx context.Context, a recipes.Actor) ([]store.Webhook, error) {
	return s.q.ListWebhooks(ctx, a.HouseholdID)
}

// CreateWebhook makes a webhook for the actor's household.
func (s *Service) CreateWebhook(ctx context.Context, a recipes.Actor, in WebhookInput, now time.Time) (store.Webhook, error) {
	if err := in.clean(); err != nil {
		return store.Webhook{}, err
	}
	var out store.Webhook
	err := s.locked(ctx, a.HouseholdID, func(q *store.Queries) error {
		n, err := q.CountWebhooks(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		if n >= MaxWebhooks {
			return ErrTooMany
		}
		out, err = q.CreateWebhook(ctx, store.CreateWebhookParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, Name: in.Name, Url: in.URL, Enabled: in.Enabled,
			RunMinute: int16(in.Minute), LastRunOn: s.ranToday(in, now),
		})
		return err
	})
	return out, err
}

// UpdateWebhook changes a webhook of the actor's household.
func (s *Service) UpdateWebhook(ctx context.Context, a recipes.Actor, id uuid.UUID, in WebhookInput, now time.Time) (store.Webhook, error) {
	if err := in.clean(); err != nil {
		return store.Webhook{}, err
	}
	out, err := s.q.UpdateWebhook(ctx, store.UpdateWebhookParams{
		ID: id, HouseholdID: a.HouseholdID, Name: in.Name, Url: in.URL, Enabled: in.Enabled,
		RunMinute: int16(in.Minute), LastRunOn: s.ranToday(in, now),
	})
	return out, mapErr(err)
}

// DeleteWebhook deletes a webhook of the actor's household.
func (s *Service) DeleteWebhook(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	n, err := s.q.DeleteWebhook(ctx, store.DeleteWebhookParams{ID: id, HouseholdID: a.HouseholdID})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// PlanEvent is the value of "event" in the data that a webhook gets.
const PlanEvent = "mealPlan.today"

// planPayload is what a webhook gets: the meal plan of one day of its
// household.
type planPayload struct {
	Event string `json:"event"`
	// Test is true when a person asked for the send with "Send a test".
	Test      bool           `json:"test"`
	SentAt    time.Time      `json:"sentAt"`
	Day       string         `json:"day"`
	Webhook   payloadRef     `json:"webhook"`
	Household payloadRef     `json:"household"`
	Entries   []payloadEntry `json:"entries"`
}

type payloadRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type payloadEntry struct {
	ID        uuid.UUID `json:"id"`
	EntryType string    `json:"entryType"`
	// Title is empty when the entry is a recipe and has no title of its own.
	Title       string         `json:"title"`
	Note        string         `json:"note"`
	RecipeScale float64        `json:"recipeScale"`
	Recipe      *payloadRecipe `json:"recipe"`
}

type payloadRecipe struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description string    `json:"description"`
	URL         string    `json:"url"`
}

// plan makes the data of a webhook for a day. ok is false when the plan
// of the household has no entry for the day. An entry for a whole week is
// not for one day and is left out.
func (s *Service) plan(ctx context.Context, w store.Webhook, householdName string, day time.Time, test bool, now time.Time) (body []byte, ok bool, err error) {
	entries, err := s.planner.List(ctx, recipes.Actor{GroupID: w.GroupID, HouseholdID: w.HouseholdID}, day, day)
	if err != nil {
		return nil, false, err
	}
	p := planPayload{
		Event: PlanEvent, Test: test, SentAt: now.UTC().Truncate(time.Second), Day: day.Format(time.DateOnly),
		Webhook: payloadRef{ID: w.ID, Name: w.Name}, Household: payloadRef{ID: w.HouseholdID, Name: householdName},
		Entries: []payloadEntry{},
	}
	for _, e := range entries {
		if e.WholeWeek() {
			continue
		}
		out := payloadEntry{ID: e.ID, EntryType: e.EntryType, Title: e.Title, Note: e.Note, RecipeScale: e.RecipeScale}
		if e.Recipe != nil {
			out.Recipe = &payloadRecipe{
				ID: e.Recipe.ID, Name: e.Recipe.Name, Slug: e.Recipe.Slug, Description: e.Recipe.Description,
				URL: s.baseURL + "/recipe/" + url.PathEscape(e.Recipe.Slug),
			}
		}
		p.Entries = append(p.Entries, out)
	}
	body, err = json.Marshal(p)
	return body, len(p.Entries) > 0, err
}

// TestWebhook sends the meal plan of today to a webhook of the actor's
// household now, and says how it ended. The data has "test": true. It
// goes also when the plan has no entry for today and when the webhook is
// off.
func (s *Service) TestWebhook(ctx context.Context, a recipes.Actor, id uuid.UUID, now time.Time) (Result, error) {
	w, err := s.q.GetWebhook(ctx, store.GetWebhookParams{ID: id, HouseholdID: a.HouseholdID})
	if err != nil {
		return Result{}, mapErr(err)
	}
	household, err := s.q.GetHousehold(ctx, store.GetHouseholdParams{ID: w.HouseholdID, GroupID: w.GroupID})
	if err != nil {
		return Result{}, mapErr(err)
	}
	day, _ := s.today(now)
	body, _, err := s.plan(ctx, w, household.Name, day, true, now)
	if err != nil {
		return Result{}, err
	}
	return s.send(ctx, w.Url, body), nil
}

// RunDue gives the meal plan of today to the workers for each webhook
// whose time of day has come, and returns how many sends it planned. A
// webhook is looked at one time a day. A household with no entry on its
// plan for today gets no send.
//
// A webhook whose time passed while the server was off is sent when the
// server looks again on the same day. After midnight it is too late.
func (s *Service) RunDue(ctx context.Context, now time.Time) (int, error) {
	day, minute := s.today(now)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	due, err := s.q.WithTx(tx).ClaimDueWebhooks(ctx, store.ClaimDueWebhooksParams{Today: day, Minute: int32(minute)})
	if err != nil {
		return 0, err
	}
	planned := 0
	for _, row := range due {
		body, ok, err := s.plan(ctx, row.Webhook, row.HouseholdName, day, false, now)
		if err != nil {
			return 0, err
		}
		if !ok {
			continue
		}
		if _, err := s.river.InsertTx(ctx, tx, webhookArgs{WebhookID: row.Webhook.ID, Body: body}, nil); err != nil {
			return 0, err
		}
		planned++
	}
	return planned, tx.Commit(ctx)
}

// webhookArgs is one send to a webhook.
type webhookArgs struct {
	WebhookID uuid.UUID       `json:"webhookId"`
	Body      json.RawMessage `json:"body"`
}

func (webhookArgs) Kind() string { return "webhook_post" }

// attempts is how many times the server tries one send. River waits 1,
// 16 and 81 seconds between the tries.
const attempts = 4

func (webhookArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queue, MaxAttempts: attempts}
}

type webhookWorker struct {
	river.WorkerDefaults[webhookArgs]
	s *Service
}

func (*webhookWorker) Timeout(*river.Job[webhookArgs]) time.Duration {
	return SendTimeout + 10*time.Second
}

func (w *webhookWorker) Work(ctx context.Context, job *river.Job[webhookArgs]) error {
	again, err := w.s.Deliver(ctx, job.Args.WebhookID, job.Args.Body, job.Attempt >= job.MaxAttempts)
	if err != nil {
		return err
	}
	if again {
		return errors.New("integrations: webhook " + job.Args.WebhookID.String() + " did not take the data")
	}
	return nil
}

// Deliver sends body to a webhook and writes down how it ended. again is
// true when the send failed in a way that a later try can mend, and last
// is false: the caller then tries later, and nothing is written down. A
// webhook that a person turned off or deleted after the send was planned
// gets nothing.
func (s *Service) Deliver(ctx context.Context, webhookID uuid.UUID, body []byte, last bool) (again bool, err error) {
	hook, err := s.q.GetWebhookForJob(ctx, webhookID)
	if err != nil {
		if errors.Is(mapErr(err), ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	res := s.send(ctx, hook.Url, body)
	// A try can help when no answer came, and when the other program had
	// an error of its own or asked to wait.
	mendable := res.Problem == ProblemUnreachable ||
		(res.Problem == ProblemStatus && (res.Status >= 500 || res.Status == 408 || res.Status == 429))
	if mendable && !last {
		return true, nil
	}
	if err := s.q.SetWebhookResult(context.WithoutCancel(ctx), store.SetWebhookResultParams{
		ID: hook.ID, SentAt: ptr(time.Now()), Problem: res.Problem, Status: int32(res.Status),
	}); err != nil {
		s.log.ErrorContext(ctx, "save the result of a webhook", "webhook", hook.ID, "error", err)
	}
	if !res.OK() {
		s.log.WarnContext(ctx, "a webhook did not reach its address", "webhook", hook.ID, "problem", res.Problem, "status", res.Status)
	}
	return false, nil
}

func ptr[T any](v T) *T { return &v }
