package integrations

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/nicholas-fedor/shoutrrr"
	"github.com/nicholas-fedor/shoutrrr/pkg/services"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
	"github.com/riverqueue/river"

	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/safehttp"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// EventType is a kind of event that a notifier can get.
type EventType string

// The kinds of events.
const (
	RecipeCreated       EventType = "recipe.created"
	RecipeUpdated       EventType = "recipe.updated"
	RecipeDeleted       EventType = "recipe.deleted"
	MealPlanCreated     EventType = "mealPlan.created"
	MealPlanUpdated     EventType = "mealPlan.updated"
	MealPlanDeleted     EventType = "mealPlan.deleted"
	ShoppingListCreated EventType = "shoppingList.created"
	ShoppingListUpdated EventType = "shoppingList.updated"
	ShoppingListDeleted EventType = "shoppingList.deleted"
	CookbookCreated     EventType = "cookbook.created"
	CookbookUpdated     EventType = "cookbook.updated"
	CookbookDeleted     EventType = "cookbook.deleted"
	TagCreated          EventType = "tag.created"
	TagUpdated          EventType = "tag.updated"
	TagDeleted          EventType = "tag.deleted"
	CategoryCreated     EventType = "category.created"
	CategoryUpdated     EventType = "category.updated"
	CategoryDeleted     EventType = "category.deleted"
	LabelCreated        EventType = "label.created"
	LabelUpdated        EventType = "label.updated"
	LabelDeleted        EventType = "label.deleted"
	UserSignup          EventType = "user.signup"
	// testMessage is the event of "Send a test". No notifier asks for it.
	testMessage EventType = "test"
)

// message is the text of a kind of event. In text, %[1]s is the person
// and %[2]s is the name of the thing.
type message struct {
	title string
	text  string
}

// messages has the events in the order of the list that a person chooses from.
var messages = []struct {
	Type EventType
	message
}{
	{RecipeCreated, message{"New recipe", `%[1]s added the recipe "%[2]s".`}},
	{RecipeUpdated, message{"Recipe changed", `%[1]s changed the recipe "%[2]s".`}},
	{RecipeDeleted, message{"Recipe deleted", `%[1]s deleted the recipe "%[2]s".`}},
	{MealPlanCreated, message{"Meal plan: new entry", `%[1]s put %[2]s on the meal plan.`}},
	{MealPlanUpdated, message{"Meal plan: entry changed", `%[1]s changed an entry of the meal plan. It is now %[2]s.`}},
	{MealPlanDeleted, message{"Meal plan: entry deleted", `%[1]s took %[2]s off the meal plan.`}},
	{ShoppingListCreated, message{"New shopping list", `%[1]s made the shopping list "%[2]s".`}},
	{ShoppingListUpdated, message{"Shopping list changed", `%[1]s changed the shopping list "%[2]s".`}},
	{ShoppingListDeleted, message{"Shopping list deleted", `%[1]s deleted the shopping list "%[2]s".`}},
	{CookbookCreated, message{"New cookbook", `%[1]s made the cookbook "%[2]s".`}},
	{CookbookUpdated, message{"Cookbook changed", `%[1]s changed the cookbook "%[2]s".`}},
	{CookbookDeleted, message{"Cookbook deleted", `%[1]s deleted the cookbook "%[2]s".`}},
	{TagCreated, message{"New tag", `%[1]s made the tag "%[2]s".`}},
	{TagUpdated, message{"Tag changed", `%[1]s changed the tag "%[2]s".`}},
	{TagDeleted, message{"Tag deleted", `%[1]s deleted the tag "%[2]s".`}},
	{CategoryCreated, message{"New category", `%[1]s made the category "%[2]s".`}},
	{CategoryUpdated, message{"Category changed", `%[1]s changed the category "%[2]s".`}},
	{CategoryDeleted, message{"Category deleted", `%[1]s deleted the category "%[2]s".`}},
	{LabelCreated, message{"New label", `%[1]s made the label "%[2]s".`}},
	{LabelUpdated, message{"Label changed", `%[1]s changed the label "%[2]s".`}},
	{LabelDeleted, message{"Label deleted", `%[1]s deleted the label "%[2]s".`}},
	{UserSignup, message{"New person", `%[2]s joined the household.`}},
}

// EventTypes returns the kinds of events that a notifier can ask for, in
// the order of the list that a person chooses from.
func EventTypes() []EventType {
	out := make([]EventType, 0, len(messages))
	for _, m := range messages {
		out = append(out, m.Type)
	}
	return out
}

// Event is something that happened in a household.
type Event struct {
	Type        EventType
	GroupID     uuid.UUID
	HouseholdID uuid.UUID
	// UserID is the person who did it. Nil when the server does not know.
	UserID *uuid.UUID
	// Name is the name of the thing: the recipe, the list, the tag. For
	// the meal plan it is the entry in words, such as "Tomato soup" for
	// dinner on 2026-12-14.
	Name string
	// Path is the page of the thing in the web app, such as
	// /recipe/tomato-soup. Empty when the thing has no page, or is gone.
	Path string
}

// AddressError means that an address of a notifier is not one that the
// server can send to. Detail says why, without the secrets of the address.
type AddressError struct{ Detail string }

func (e *AddressError) Error() string {
	return "integrations: the address of the notifier: " + e.Detail
}

// ErrBadEvent means that a notifier asks for a kind of event that does not exist.
var ErrBadEvent = errors.New("integrations: unknown kind of event")

// MaxNotifiers is the most notifiers of one household.
const MaxNotifiers = 20

// ProblemFailed: the service of a notifier did not take the message.
const ProblemFailed = "failed"

// NotifyResult says how a message to a notifier ended.
type NotifyResult struct {
	// Problem is empty when the service took the message. If not, it is
	// ProblemBlocked or ProblemFailed.
	Problem string
	// Detail is the error of the service, without the secrets of the address.
	Detail string
}

// OK reports whether the service took the message.
func (r NotifyResult) OK() bool { return r.Problem == "" }

// Guard is the address guard: it sends, and it gives the libraries that
// send by themselves a client and a dial function that go through the
// guard. *safehttp.Client is one.
type Guard interface {
	Poster
	HTTPClient() *http.Client
	DialContext(ctx context.Context, network, address string) (net.Conn, error)
}

// ServiceOf returns the Shoutrrr service of an address, such as "ntfy" for
// ntfy://ntfy.sh/topic and "generic" for generic+https://example.com/x.
// It is empty for text that is no address.
func ServiceOf(rawURL string) string {
	scheme, _, ok := strings.Cut(strings.TrimSpace(rawURL), ":")
	if !ok {
		return ""
	}
	scheme, _, _ = strings.Cut(strings.ToLower(scheme), "+")
	return scheme
}

// AllServices returns the Shoutrrr services that a notifier can use when
// the server allows every one. The service "logger" is not one: it writes
// the messages to the log of the server.
func AllServices() []string {
	all := services.SupportedSchemas()
	return slices.DeleteFunc(slices.Clone(all), func(s string) bool { return s == "logger" })
}

// allowServices checks the services that the server allows. None means all.
func allowServices(names []string) ([]string, error) {
	all := AllServices()
	out := []string{}
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || slices.Contains(out, name) {
			continue
		}
		if !slices.Contains(all, name) {
			return nil, fmt.Errorf("integrations: NOTIFIER_SERVICES: %q is not a Shoutrrr service that a notifier can use; these are: %s", name, strings.Join(all, ", "))
		}
		out = append(out, name)
	}
	if len(out) == 0 {
		return all, nil
	}
	slices.Sort(out)
	return out, nil
}

// Services returns the Shoutrrr services that the notifiers of this
// server can use.
func (s *Service) Services() []string { return slices.Clone(s.services) }

var urlToken = regexp.MustCompile(`[A-Za-z0-9._~%+\-]{3,}`)

// redact takes the parts of an address out of a text. The address of a
// notifier has the secret of its service in it, and an error of the
// service can repeat the address. Each service has the secret in another
// part, so every part goes.
func redact(text, rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return text
	}
	text = strings.ReplaceAll(text, rawURL, "(address)")
	_, rest, _ := strings.Cut(rawURL, ":")
	tokens := urlToken.FindAllString(rest, -1)
	// The longest first, so a part of a longer part leaves nothing behind.
	slices.SortFunc(tokens, func(a, b string) int { return len(b) - len(a) })
	for _, token := range tokens {
		if len(token) >= 8 {
			text = strings.ReplaceAll(text, token, "***")
		} else {
			text = replaceWord(text, token, "***")
		}
	}
	return text
}

// replaceWord replaces old in text where no letter or digit is next to
// it. A short part of an address, such as the path /fail, is often a word,
// and "failed" must stay "failed". A secret is longer, and goes everywhere.
func replaceWord(text, old, repl string) string {
	isWord := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
	}
	var out strings.Builder
	for {
		i := strings.Index(text, old)
		if i < 0 {
			out.WriteString(text)
			return out.String()
		}
		end := i + len(old)
		if (i > 0 && isWord(text[i-1])) || (end < len(text) && isWord(text[end])) {
			out.WriteString(text[:end])
		} else {
			out.WriteString(text[:i])
			out.WriteString(repl)
		}
		text = text[end:]
	}
}

// detail makes the error of a service short enough to keep and to show.
func detail(err error, rawURL string) string {
	text := redact(err.Error(), rawURL)
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > 300 {
		text = string(r[:300]) + "…"
	}
	return text
}

// sender makes the Shoutrrr sender of an address. It connects to nothing.
// dial is the dialer of the services that connect without HTTP, such as
// smtp and mqtt. Nil means the guard's.
func (s *Service) sender(rawURL string, dial func(ctx context.Context, network, address string) (net.Conn, error)) (interface {
	SendContext(ctx context.Context, message string, params *types.Params) []error
	Close() error
}, error) {
	service := ServiceOf(rawURL)
	if service == "" || !slices.Contains(AllServices(), service) {
		return nil, &AddressError{Detail: "the address must start with the name of a service, such as ntfy:// or discord://"}
	}
	if !slices.Contains(s.services, service) {
		return nil, &AddressError{Detail: "this server does not send to the service " + service}
	}
	if dial == nil {
		dial = s.http.DialContext
	}
	sender, err := shoutrrr.NewSenderWithOptions(nil, types.SenderOptions{
		HTTPClient: s.http.HTTPClient(), DialContext: dial, Timeout: SendTimeout,
	}, rawURL)
	if err != nil {
		return nil, &AddressError{Detail: detail(err, rawURL)}
	}
	return sender, nil
}

// shout sends a message through the Shoutrrr address and says how it ended.
func (s *Service) shout(ctx context.Context, rawURL, title, body string) NotifyResult {
	// Some services, such as mqtt, try to connect again and again and then
	// say only that the time ran out. The dialer remembers that the guard
	// stopped them.
	var blocked atomic.Bool
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := s.http.DialContext(ctx, network, address)
		if errors.Is(err, safehttp.ErrBlocked) {
			blocked.Store(true)
		}
		return conn, err
	}
	sender, err := s.sender(rawURL, dial)
	if err != nil {
		return NotifyResult{Problem: ProblemFailed, Detail: detail(err, rawURL)}
	}
	defer sender.Close()
	ctx, cancel := context.WithTimeout(ctx, SendTimeout+5*time.Second)
	defer cancel()
	params := types.Params{}
	params.SetTitle(title)
	err = errors.Join(sender.SendContext(ctx, body, &params)...)
	switch {
	case err == nil:
		return NotifyResult{}
	case errors.Is(err, safehttp.ErrBlocked), blocked.Load():
		return NotifyResult{Problem: ProblemBlocked}
	default:
		return NotifyResult{Problem: ProblemFailed, Detail: detail(err, rawURL)}
	}
}

// NotifierInput is what a person writes for a notifier.
type NotifierInput struct {
	Name string
	// URL is a Shoutrrr address. Empty in a change keeps the address.
	URL     string
	Enabled bool
	Events  []EventType
}

func (s *Service) cleanNotifier(in *NotifierInput, needURL bool) error {
	var err error
	if in.Name, err = cleanName(in.Name); err != nil {
		return err
	}
	in.URL = strings.TrimSpace(in.URL)
	if len(in.URL) > MaxURL {
		return &AddressError{Detail: "the address is too long"}
	}
	if in.URL != "" || needURL {
		sender, err := s.sender(in.URL, nil)
		if err != nil {
			return err
		}
		_ = sender.Close()
	}
	known := EventTypes()
	events := make([]EventType, 0, len(in.Events))
	for _, e := range in.Events {
		if !slices.Contains(known, e) {
			return ErrBadEvent
		}
		if !slices.Contains(events, e) {
			events = append(events, e)
		}
	}
	in.Events = events
	return nil
}

func eventNames(events []EventType) []string {
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, string(e))
	}
	return out
}

// Notifiers returns the notifiers of the actor's household by name.
func (s *Service) Notifiers(ctx context.Context, a recipes.Actor) ([]store.Notifier, error) {
	return s.q.ListNotifiers(ctx, a.HouseholdID)
}

// CreateNotifier makes a notifier for the actor's household.
func (s *Service) CreateNotifier(ctx context.Context, a recipes.Actor, in NotifierInput) (store.Notifier, error) {
	if err := s.cleanNotifier(&in, true); err != nil {
		return store.Notifier{}, err
	}
	var out store.Notifier
	err := s.locked(ctx, a.HouseholdID, func(q *store.Queries) error {
		n, err := q.CountNotifiers(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		if n >= MaxNotifiers {
			return ErrTooMany
		}
		out, err = q.CreateNotifier(ctx, store.CreateNotifierParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, Name: in.Name, Url: in.URL, Enabled: in.Enabled,
			Events: eventNames(in.Events),
		})
		return err
	})
	return out, err
}

// UpdateNotifier changes a notifier of the actor's household. An empty
// address keeps the address that the notifier has.
func (s *Service) UpdateNotifier(ctx context.Context, a recipes.Actor, id uuid.UUID, in NotifierInput) (store.Notifier, error) {
	if err := s.cleanNotifier(&in, false); err != nil {
		return store.Notifier{}, err
	}
	out, err := s.q.UpdateNotifier(ctx, store.UpdateNotifierParams{
		ID: id, HouseholdID: a.HouseholdID, Name: in.Name, Url: in.URL, Enabled: in.Enabled, Events: eventNames(in.Events),
	})
	return out, mapErr(err)
}

// DeleteNotifier deletes a notifier of the actor's household.
func (s *Service) DeleteNotifier(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	n, err := s.q.DeleteNotifier(ctx, store.DeleteNotifierParams{ID: id, HouseholdID: a.HouseholdID})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// TestNotifier sends a test message to a notifier of the actor's
// household now, and says how it ended. It goes also when the notifier is off.
func (s *Service) TestNotifier(ctx context.Context, a recipes.Actor, id uuid.UUID) (NotifyResult, error) {
	n, err := s.q.GetNotifier(ctx, store.GetNotifierParams{ID: id, HouseholdID: a.HouseholdID})
	if err != nil {
		return NotifyResult{}, mapErr(err)
	}
	return s.shout(ctx, n.Url, "Test from Mealie", `This is a test of the notifier "`+n.Name+`".`), nil
}

// text makes the title and the text of the message of an event.
func (s *Service) text(e Event, who string) (title, body string) {
	i := slices.IndexFunc(messages, func(m struct {
		Type EventType
		message
	}) bool {
		return m.Type == e.Type
	})
	if i < 0 {
		return string(e.Type), e.Name
	}
	if who == "" {
		who = "Somebody"
	}
	body = fmt.Sprintf(messages[i].text, who, e.Name)
	if e.Path != "" {
		body += "\n" + s.baseURL + e.Path
	}
	return messages[i].title, body
}

// Emit tells the notifiers of a household that something happened. It
// gives the messages to the workers and does not wait for the sends. A
// failure is written to the log: the change that the event is about is
// done, and it must not fail because of a notifier.
func (s *Service) Emit(ctx context.Context, e Event) {
	// The request can end before the workers have the messages.
	ctx = context.WithoutCancel(ctx)
	ids, err := s.q.ListNotifierIDsForEvent(ctx, store.ListNotifierIDsForEventParams{HouseholdID: e.HouseholdID, Event: string(e.Type)})
	if err != nil {
		s.log.ErrorContext(ctx, "find the notifiers of an event", "event", e.Type, "error", err)
		return
	}
	if len(ids) == 0 {
		return
	}
	who := ""
	if e.UserID != nil {
		// The full name, or the user name when the account has none.
		who, _ = s.q.GetUserFullName(ctx, *e.UserID)
	}
	title, body := s.text(e, strings.TrimSpace(who))
	jobs := make([]river.InsertManyParams, 0, len(ids))
	for _, id := range ids {
		jobs = append(jobs, river.InsertManyParams{Args: notifyArgs{NotifierID: id, Event: string(e.Type), Title: title, Body: body}})
	}
	if _, err := s.river.InsertMany(ctx, jobs); err != nil {
		s.log.ErrorContext(ctx, "plan the messages of an event", "event", e.Type, "error", err)
	}
}

// notifyArgs is one message to a notifier.
type notifyArgs struct {
	NotifierID uuid.UUID `json:"notifierId"`
	Event      string    `json:"event"`
	Title      string    `json:"title"`
	Body       string    `json:"body"`
}

func (notifyArgs) Kind() string { return "notifier_message" }

func (notifyArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: queue, MaxAttempts: attempts}
}

type notifyWorker struct {
	river.WorkerDefaults[notifyArgs]
	s *Service
}

func (*notifyWorker) Timeout(*river.Job[notifyArgs]) time.Duration {
	return SendTimeout + 15*time.Second
}

func (w *notifyWorker) Work(ctx context.Context, job *river.Job[notifyArgs]) error {
	again, err := w.s.Notify(ctx, job.Args.NotifierID, job.Args.Event, job.Args.Title, job.Args.Body, job.Attempt >= job.MaxAttempts)
	if err != nil {
		return err
	}
	if again {
		return errors.New("integrations: notifier " + job.Args.NotifierID.String() + " did not take the message")
	}
	return nil
}

// Notify sends a message to a notifier and writes down how it ended.
// again is true when the service did not take the message and last is
// false: the caller then tries later, and nothing is written down. A
// notifier that a person turned off or deleted, or that no longer asks
// for the kind of event, gets nothing.
func (s *Service) Notify(ctx context.Context, notifierID uuid.UUID, event, title, body string, last bool) (again bool, err error) {
	n, err := s.q.GetNotifierForJob(ctx, notifierID)
	if err != nil {
		if errors.Is(mapErr(err), ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if !slices.Contains(n.Events, event) {
		return false, nil
	}
	res := s.shout(ctx, n.Url, title, body)
	if res.Problem == ProblemFailed && !last {
		return true, nil
	}
	if err := s.q.SetNotifierResult(context.WithoutCancel(ctx), store.SetNotifierResultParams{
		ID: n.ID, SentAt: ptr(time.Now()), Problem: res.Problem, Detail: res.Detail,
	}); err != nil {
		s.log.ErrorContext(ctx, "save the result of a notifier", "notifier", n.ID, "error", err)
	}
	if !res.OK() {
		s.log.WarnContext(ctx, "a notifier did not take a message", "notifier", n.ID, "service", ServiceOf(n.Url), "problem", res.Problem, "detail", res.Detail)
	}
	return false, nil
}

// RecipeChanged tells the notifiers of the household of the person who
// made a change of a recipe. Give it to recipes.Service.OnChange.
func (s *Service) RecipeChanged(ctx context.Context, c recipes.Change) {
	types := map[recipes.ChangeKind]EventType{recipes.Created: RecipeCreated, recipes.Updated: RecipeUpdated, recipes.Deleted: RecipeDeleted}
	t, ok := types[c.Kind]
	if !ok || c.Actor.Visitor || c.Actor.HouseholdID == uuid.Nil {
		return
	}
	e := Event{Type: t, GroupID: c.Actor.GroupID, HouseholdID: c.Actor.HouseholdID, Name: c.Recipe.Name}
	if c.Actor.UserID != uuid.Nil {
		e.UserID = &c.Actor.UserID
	}
	if c.Kind != recipes.Deleted {
		e.Path = "/recipe/" + url.PathEscape(c.Recipe.Slug)
	}
	s.Emit(ctx, e)
}
