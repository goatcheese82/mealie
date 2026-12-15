package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/integrations"
	"github.com/goatcheese82/mealie/server/internal/planner"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// RecipeActionOut is a recipe action.
type RecipeActionOut struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind" enum:"link,post" doc:"link: the browser opens the address. post: the server sends the recipe to the address."`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// RecipeActionsOut is the list of the recipe actions of a household.
type RecipeActionsOut struct {
	Items   []RecipeActionOut `json:"items" nullable:"false"`
	CanEdit bool              `json:"canEdit" doc:"True when you can make, change and delete actions"`
}

// RecipeActionBody is what a person writes for a recipe action.
type RecipeActionBody struct {
	Kind  string `json:"kind" enum:"link,post"`
	Title string `json:"title" minLength:"1" maxLength:"100"`
	URL   string `json:"url" minLength:"1" maxLength:"2000" doc:"An http or https address"`
}

// RunRecipeActionBody names the recipe for a "post" action.
type RunRecipeActionBody struct {
	RecipeID uuid.UUID `json:"recipeId"`
	Scale    float64   `json:"scale,omitempty" minimum:"0" maximum:"1000" doc:"How many times the person makes the recipe. Without it, 1."`
}

// SendResultOut says how a send to an address ended.
type SendResultOut struct {
	OK      bool   `json:"ok" doc:"True when the address took the data"`
	Problem string `json:"problem" enum:",blocked,status,unreachable" doc:"Empty when ok. blocked: the server must not connect to the address. status: the address answered with the status in status. unreachable: no answer came in time."`
	Status  int    `json:"status" doc:"The HTTP status of the answer when problem is status. If not, 0."`
}

func sendResultOut(r integrations.Result) SendResultOut {
	return SendResultOut{OK: r.OK(), Problem: r.Problem, Status: r.Status}
}

// WebhookOut is a webhook.
type WebhookOut struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	URL         string     `json:"url"`
	Enabled     bool       `json:"enabled"`
	Time        string     `json:"time" doc:"The time of day of the send, such as 07:30, in the time zone of the server"`
	LastSentAt  *time.Time `json:"lastSentAt,omitempty" doc:"When the server last sent to the webhook at its time of day. Absent when it never did."`
	LastProblem string     `json:"lastProblem" enum:",blocked,status,unreachable" doc:"How the last send ended. Empty when the address took the data."`
	LastStatus  int        `json:"lastStatus" doc:"The HTTP status of the answer when lastProblem is status"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// WebhooksOut is the list of the webhooks of a household.
type WebhooksOut struct {
	Items    []WebhookOut `json:"items" nullable:"false"`
	TimeZone string       `json:"timeZone" doc:"The time zone of the server, such as America/New_York. The times of day are in it."`
}

// WebhookBody is what a person writes for a webhook.
type WebhookBody struct {
	Name    string `json:"name" minLength:"1" maxLength:"100"`
	URL     string `json:"url" minLength:"1" maxLength:"2000" doc:"An http or https address"`
	Enabled bool   `json:"enabled"`
	Time    string `json:"time" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"The time of day, such as 07:30, in the time zone of the server"`
}

func (b WebhookBody) input() integrations.WebhookInput {
	var hour, minute int
	// The pattern of the field makes the text two numbers.
	_, _ = fmt.Sscanf(b.Time, "%d:%d", &hour, &minute)
	return integrations.WebhookInput{Name: b.Name, URL: b.URL, Enabled: b.Enabled, Minute: hour*60 + minute}
}

func recipeActionOut(a store.RecipeAction) RecipeActionOut {
	return RecipeActionOut{ID: a.ID, Kind: a.Kind, Title: a.Title, URL: a.Url, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt}
}

func webhookOut(w store.Webhook) WebhookOut {
	return WebhookOut{
		ID: w.ID, Name: w.Name, URL: w.Url, Enabled: w.Enabled, Time: fmt.Sprintf("%02d:%02d", w.RunMinute/60, w.RunMinute%60),
		LastSentAt: w.LastSentAt, LastProblem: w.LastProblem, LastStatus: int(w.LastStatus),
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt,
	}
}

const recipeActionDoc = `A recipe action is a button on the recipe page that a household makes for itself.

- A "link" action opens its address in the browser. The web app puts parts of the recipe in the address: ${url} (the address of the recipe page), ${id}, ${slug}, ${servings}, ${yieldQuantity} and ${yieldText}. ${share-link-expires-seconds-N} becomes the address of a new share link that works for N seconds (a day at the least).
- A "post" action lets the server send the recipe to its address as JSON. POST /api/v1/recipe-actions/{id}/run does that.

Every person of the household can read and use the actions. A person who can organize makes, changes and deletes them. A household can have 50 actions.`

const webhookDoc = `A webhook gets the meal plan of the day of your household, each day at its time of day. The server sends a POST with JSON: "event" is "mealPlan.today", "day" is the day, and "entries" has the entries of that day with their recipes. An entry for a whole week is not in it. On a day without entries the server sends nothing.

The time of day is in the time zone of the server (the setting TZ). The server tries a send 4 times when no answer comes or the other program has an error.

The server sends only to public addresses. An address on the network of the server must be in the setting HTTP_ALLOW_HOSTS.

Only a person who can manage the household can read and change the webhooks. A household can have 20 webhooks.`

func (h *handlers) registerIntegrations(a huma.API) {
	h.registerRecipeActions(a)
	h.registerWebhooks(a)
	h.registerNotifiers(a)
}

func (h *handlers) registerRecipeActions(a huma.API) {
	tags := []string{"Recipe actions"}
	writeErrors := []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity}
	type actionOutput struct{ Body RecipeActionOut }
	type listOutput struct{ Body RecipeActionsOut }

	// organizer returns the actor when the person can change the actions.
	organizer := func(ctx context.Context) (recipes.Actor, error) {
		if _, err := signedInWith(ctx, canOrganize); err != nil {
			return recipes.Actor{}, err
		}
		return actor(ctx)
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-recipe-actions", Method: http.MethodGet, Path: "/api/v1/recipe-actions",
		Summary: "The recipe actions of your household", Description: recipeActionDoc + "\n\nThe actions are in the order of their titles.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized},
	}, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		p, err := principal(ctx)
		if err != nil {
			return nil, err
		}
		who, _ := actor(ctx)
		actions, err := h.Integrations.Actions(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "list recipe actions", err)
		}
		out := &listOutput{Body: RecipeActionsOut{Items: make([]RecipeActionOut, 0, len(actions)), CanEdit: canOrganize(p.User)}}
		for _, action := range actions {
			out.Body.Items = append(out.Body.Items, recipeActionOut(action))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-recipe-action", Method: http.MethodPost, Path: "/api/v1/recipe-actions",
		Summary: "Make a recipe action", Description: recipeActionDoc,
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct{ Body RecipeActionBody }) (*actionOutput, error) {
		who, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		action, err := h.Integrations.CreateAction(ctx, who, integrations.ActionInput{Kind: in.Body.Kind, Title: in.Body.Title, URL: in.Body.URL})
		if err != nil {
			return nil, h.fail(ctx, "create recipe action", err)
		}
		return &actionOutput{Body: recipeActionOut(action)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-recipe-action", Method: http.MethodPut, Path: "/api/v1/recipe-actions/{id}",
		Summary: "Change a recipe action", Description: "Send all fields. The answer is 404 for an action of another household.",
		Tags: tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body RecipeActionBody
	}) (*actionOutput, error) {
		who, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		action, err := h.Integrations.UpdateAction(ctx, who, in.ID, integrations.ActionInput{Kind: in.Body.Kind, Title: in.Body.Title, URL: in.Body.URL})
		if err != nil {
			return nil, h.fail(ctx, "update recipe action", err)
		}
		return &actionOutput{Body: recipeActionOut(action)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-recipe-action", Method: http.MethodDelete, Path: "/api/v1/recipe-actions/{id}",
		Summary: "Delete a recipe action", Tags: tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := organizer(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Integrations.DeleteAction(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete recipe action", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "run-recipe-action", Method: http.MethodPost, Path: "/api/v1/recipe-actions/{id}/run",
		Summary:     "Send a recipe to the address of an action",
		Description: "For a \"post\" action of your household and a recipe of your group. The server sends a POST with JSON to the address of the action and waits up to 15 seconds for the answer. The JSON has \"event\" (\"recipe.action\"), \"action\" (id and title), \"scale\", \"recipeUrl\" and \"recipe\", which is the recipe as GET /api/v1/recipes/{id} gives it.\n\nThe answer of this call is 200 also when the address did not take the data: read ok and problem. The server sends only to public addresses. An address on the network of the server must be in the setting HTTP_ALLOW_HOSTS.\n\nThe answer is 422 for a \"link\" action, which the browser opens.",
		Tags:        tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body RunRecipeActionBody
	}) (*struct{ Body SendResultOut }, error) {
		who, err := actor(ctx)
		if err != nil {
			return nil, err
		}
		r, err := h.Recipes.Get(ctx, who, in.Body.RecipeID)
		if err != nil {
			return nil, h.fail(ctx, "run recipe action", err)
		}
		recipe, err := json.Marshal(recipeOut(r))
		if err != nil {
			return nil, h.fail(ctx, "run recipe action", err)
		}
		scale := in.Body.Scale
		if scale <= 0 {
			scale = 1
		}
		res, err := h.Integrations.RunAction(ctx, who, in.ID, r.Slug, recipe, scale, time.Now())
		if err != nil {
			return nil, h.fail(ctx, "run recipe action", err)
		}
		return &struct{ Body SendResultOut }{Body: sendResultOut(res)}, nil
	})
}

func (h *handlers) registerWebhooks(a huma.API) {
	tags := []string{"Webhooks"}
	writeErrors := []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity}
	type hookOutput struct{ Body WebhookOut }
	type listOutput struct{ Body WebhooksOut }

	manager := func(ctx context.Context) (recipes.Actor, error) {
		if _, err := signedInWith(ctx, canManageHousehold); err != nil {
			return recipes.Actor{}, err
		}
		return actor(ctx)
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-webhooks", Method: http.MethodGet, Path: "/api/v1/webhooks",
		Summary: "The webhooks of your household", Description: webhookDoc + "\n\nThe webhooks are in the order of their times of day.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		hooks, err := h.Integrations.Webhooks(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "list webhooks", err)
		}
		out := &listOutput{Body: WebhooksOut{Items: make([]WebhookOut, 0, len(hooks)), TimeZone: h.Integrations.Zone().String()}}
		for _, hook := range hooks {
			out.Body.Items = append(out.Body.Items, webhookOut(hook))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-webhook", Method: http.MethodPost, Path: "/api/v1/webhooks",
		Summary:     "Make a webhook",
		Description: webhookDoc + "\n\nA new webhook whose time of day has passed gets its first send tomorrow.",
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct{ Body WebhookBody }) (*hookOutput, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		hook, err := h.Integrations.CreateWebhook(ctx, who, in.Body.input(), time.Now())
		if err != nil {
			return nil, h.fail(ctx, "create webhook", err)
		}
		return &hookOutput{Body: webhookOut(hook)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-webhook", Method: http.MethodPut, Path: "/api/v1/webhooks/{id}",
		Summary:     "Change a webhook",
		Description: "Send all fields. A webhook whose new time of day has not come today is sent today at that time, also when it was sent today before the change. The answer is 404 for a webhook of another household.",
		Tags:        tags, Security: signedIn, Errors: writeErrors,
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body WebhookBody
	}) (*hookOutput, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		hook, err := h.Integrations.UpdateWebhook(ctx, who, in.ID, in.Body.input(), time.Now())
		if err != nil {
			return nil, h.fail(ctx, "update webhook", err)
		}
		return &hookOutput{Body: webhookOut(hook)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-webhook", Method: http.MethodDelete, Path: "/api/v1/webhooks/{id}",
		Summary: "Delete a webhook", Tags: tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Integrations.DeleteWebhook(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete webhook", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "test-webhook", Method: http.MethodPost, Path: "/api/v1/webhooks/{id}/test",
		Summary:     "Send the meal plan of today to a webhook now",
		Description: "The data is as at the time of day of the webhook, with \"test\": true. The server sends it also when the plan has no entry for today and when the webhook is off, and waits up to 15 seconds for the answer.\n\nThe answer of this call is 200 also when the address did not take the data: read ok and problem.",
		Tags:        tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{ Body SendResultOut }, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		res, err := h.Integrations.TestWebhook(ctx, who, in.ID, time.Now())
		if err != nil {
			return nil, h.fail(ctx, "test webhook", err)
		}
		return &struct{ Body SendResultOut }{Body: sendResultOut(res)}, nil
	})
}

// emit tells the notifiers of the household of the signed-in person that
// something happened. It does nothing without a sign-in.
func (h *handlers) emit(ctx context.Context, t integrations.EventType, name, path string) {
	if h.Integrations == nil {
		return
	}
	who, err := actor(ctx)
	if err != nil {
		return
	}
	h.Integrations.Emit(ctx, integrations.Event{
		Type: t, GroupID: who.GroupID, HouseholdID: who.HouseholdID, UserID: &who.UserID, Name: name, Path: path,
	})
}

// mealName says what a meal plan entry is, such as "Tomato soup" for
// dinner on 2026-12-14.
func mealName(e planner.Entry) string {
	what := e.Title
	if e.Recipe != nil && (what == "" || e.Recipe.Name != "") {
		what = e.Recipe.Name
	}
	when := "on " + e.Day.Format(time.DateOnly)
	if e.WholeWeek() {
		when = "in the week of " + e.Day.Format(time.DateOnly)
	}
	return fmt.Sprintf("%q for %s %s", what, e.EntryType, when)
}

// NotifierOut is a notifier. The address is not in it: it has the secret
// of the service.
type NotifierOut struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Service     string     `json:"service" doc:"The Shoutrrr service of the address, such as ntfy or discord"`
	Enabled     bool       `json:"enabled"`
	Events      []string   `json:"events" nullable:"false" doc:"The kinds of events that the notifier gets"`
	LastSentAt  *time.Time `json:"lastSentAt,omitempty" doc:"When the server last sent a message for an event. Absent when it never did."`
	LastProblem string     `json:"lastProblem" enum:",blocked,failed" doc:"How the last message ended. Empty when the service took it."`
	LastDetail  string     `json:"lastDetail" doc:"The error of the service for the last message, without the address"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

// NotifiersOut is the list of the notifiers of a household.
type NotifiersOut struct {
	Items      []NotifierOut `json:"items" nullable:"false"`
	EventTypes []string      `json:"eventTypes" nullable:"false" doc:"The kinds of events that a notifier can get, in the order of the list that a person chooses from"`
	Services   []string      `json:"services" nullable:"false" doc:"The Shoutrrr services that an address can use"`
}

// NotifierBody is what a person writes for a notifier.
type NotifierBody struct {
	Name    string   `json:"name" minLength:"1" maxLength:"100"`
	URL     string   `json:"url,omitempty" maxLength:"2000" doc:"A Shoutrrr address, such as ntfy://ntfy.sh/kitchen. Necessary for a new notifier. In a change, leave it out to keep the address."`
	Enabled bool     `json:"enabled"`
	Events  []string `json:"events" maxItems:"50" nullable:"false" doc:"Kinds of events from eventTypes of GET /api/v1/notifiers"`
}

func (b NotifierBody) input() integrations.NotifierInput {
	events := make([]integrations.EventType, 0, len(b.Events))
	for _, e := range b.Events {
		events = append(events, integrations.EventType(e))
	}
	return integrations.NotifierInput{Name: b.Name, URL: b.URL, Enabled: b.Enabled, Events: events}
}

// NotifyResultOut says how a message to a notifier ended.
type NotifyResultOut struct {
	OK      bool   `json:"ok" doc:"True when the service took the message"`
	Problem string `json:"problem" enum:",blocked,failed" doc:"Empty when ok. blocked: the server must not connect to the address. failed: the service did not take the message."`
	Detail  string `json:"detail" doc:"The error of the service, without the address"`
}

func notifierOut(n store.Notifier) NotifierOut {
	events := n.Events
	if events == nil {
		events = []string{}
	}
	return NotifierOut{
		ID: n.ID, Name: n.Name, Service: integrations.ServiceOf(n.Url), Enabled: n.Enabled, Events: events,
		LastSentAt: n.LastSentAt, LastProblem: n.LastProblem, LastDetail: n.LastDetail, CreatedAt: n.CreatedAt, UpdatedAt: n.UpdatedAt,
	}
}

const notifierDoc = `A notifier tells a chat or push service when something happens in your household: a new recipe, a change of the meal plan, a new shopping list and more. The address is a Shoutrrr address (https://shoutrrr.nickfedor.com), such as ntfy://ntfy.sh/kitchen or discord://token@channel. Mealie's Apprise addresses do not work here.

The address has the secret of the service in it, so the API takes it and never gives it back. The list shows the service of the address.

The server sends only to public addresses. An address on the network of the server, such as a Gotify server at home, must be in the setting HTTP_ALLOW_HOSTS. The server tries a message 4 times.

Only a person who can manage the household can read and change the notifiers. A household can have 20.`

func (h *handlers) registerNotifiers(a huma.API) {
	tags := []string{"Notifiers"}
	type notifierOutput struct{ Body NotifierOut }
	type listOutput struct{ Body NotifiersOut }

	manager := func(ctx context.Context) (recipes.Actor, error) {
		if _, err := signedInWith(ctx, canManageHousehold); err != nil {
			return recipes.Actor{}, err
		}
		return actor(ctx)
	}
	eventTypes := func() []string {
		out := []string{}
		for _, t := range integrations.EventTypes() {
			out = append(out, string(t))
		}
		return out
	}

	huma.Register(a, huma.Operation{
		OperationID: "list-notifiers", Method: http.MethodGet, Path: "/api/v1/notifiers",
		Summary: "The notifiers of your household", Description: notifierDoc + "\n\nThe notifiers are in the order of their names.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		list, err := h.Integrations.Notifiers(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "list notifiers", err)
		}
		out := &listOutput{Body: NotifiersOut{Items: make([]NotifierOut, 0, len(list)), EventTypes: eventTypes(), Services: h.Integrations.Services()}}
		for _, n := range list {
			out.Body.Items = append(out.Body.Items, notifierOut(n))
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-notifier", Method: http.MethodPost, Path: "/api/v1/notifiers",
		Summary: "Make a notifier", Description: notifierDoc + "\n\nThe server checks the form of the address and connects to nothing. \"Send a test\" shows if the service takes a message.",
		Tags: tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct{ Body NotifierBody }) (*notifierOutput, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		n, err := h.Integrations.CreateNotifier(ctx, who, in.Body.input())
		if err != nil {
			return nil, h.fail(ctx, "create notifier", err)
		}
		return &notifierOutput{Body: notifierOut(n)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "update-notifier", Method: http.MethodPut, Path: "/api/v1/notifiers/{id}",
		Summary: "Change a notifier", Description: "Send all fields. Without url the notifier keeps its address. The answer is 404 for a notifier of another household.",
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *struct {
		ID   uuid.UUID `path:"id"`
		Body NotifierBody
	}) (*notifierOutput, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		n, err := h.Integrations.UpdateNotifier(ctx, who, in.ID, in.Body.input())
		if err != nil {
			return nil, h.fail(ctx, "update notifier", err)
		}
		return &notifierOutput{Body: notifierOut(n)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-notifier", Method: http.MethodDelete, Path: "/api/v1/notifiers/{id}",
		Summary: "Delete a notifier", Tags: tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Integrations.DeleteNotifier(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete notifier", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "test-notifier", Method: http.MethodPost, Path: "/api/v1/notifiers/{id}/test",
		Summary:     "Send a test message to a notifier now",
		Description: "The message goes also when the notifier is off. The server waits for the service, up to about 20 seconds.\n\nThe answer of this call is 200 also when the service did not take the message: read ok, problem and detail.",
		Tags:        tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
	}, func(ctx context.Context, in *idPath) (*struct{ Body NotifyResultOut }, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		res, err := h.Integrations.TestNotifier(ctx, who, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "test notifier", err)
		}
		return &struct{ Body NotifyResultOut }{Body: NotifyResultOut{OK: res.OK(), Problem: res.Problem, Detail: res.Detail}}, nil
	})
}
