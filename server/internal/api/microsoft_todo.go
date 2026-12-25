package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/mstodo"
	"github.com/goatcheese82/mealie/server/internal/recipes"
)

// TodoAccountOut is the Microsoft account of a household.
type TodoAccountOut struct {
	Name        string    `json:"name" doc:"The name that Microsoft gives for the account, such as its email address"`
	Problem     string    `json:"problem" enum:",sign_in" doc:"Empty when the account works. sign_in: Microsoft takes the sign-in no more, and a person must connect the account again."`
	ConnectedAt time.Time `json:"connectedAt"`
}

// TodoLinkOut is a link between a shopping list and a list of Microsoft To Do.
type TodoLinkOut struct {
	ID           uuid.UUID  `json:"id"`
	ListID       uuid.UUID  `json:"listId" doc:"The shopping list"`
	ListName     string     `json:"listName"`
	TodoListID   string     `json:"todoListId" doc:"The list of Microsoft To Do"`
	TodoListName string     `json:"todoListName" doc:"The name of that list when the link was made"`
	SyncedAt     *time.Time `json:"syncedAt,omitempty" doc:"The last look that worked. Absent before the first one."`
	Problem      string     `json:"problem" enum:",list_gone,failed" doc:"How the last look ended. Empty when it worked. list_gone: the list is no longer in Microsoft To Do, so end the link. failed: Microsoft or the server had an error, and the link tries again."`
	Detail       string     `json:"detail" doc:"More about a look that failed"`
	Push         bool       `json:"push" doc:"True when Microsoft tells the server about each change of this list. If not, the server asks each half minute."`
	CreatedAt    time.Time  `json:"createdAt"`
}

// TodoStatusOut is the link of a household with Microsoft To Do.
type TodoStatusOut struct {
	Enabled     bool            `json:"enabled" doc:"False when the server has no app registration of Microsoft (the settings MSTODO_CLIENT_ID and MSTODO_CLIENT_SECRET). Nothing else works then."`
	RedirectURI string          `json:"redirectUri" doc:"The redirect URI that the app registration of Microsoft must have"`
	Account     *TodoAccountOut `json:"account,omitempty" doc:"The account of your household. Absent when it has none."`
	Items       []TodoLinkOut   `json:"items" nullable:"false" doc:"The links, in the order of the names of the shopping lists"`
}

// TodoListOut is a list of Microsoft To Do.
type TodoListOut struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default" doc:"True for the list Tasks, which every account has"`
	Shared  bool   `json:"shared" doc:"True when other people see the list too"`
	Linked  bool   `json:"linked" doc:"True when the list has a link already"`
}

// TodoListsOut is the lists of Microsoft To Do of an account.
type TodoListsOut struct {
	Items []TodoListOut `json:"items" nullable:"false"`
}

// TodoLinkBody is what a person chooses for a link.
type TodoLinkBody struct {
	ListID      uuid.UUID `json:"listId" doc:"The shopping list"`
	TodoListID  string    `json:"todoListId,omitempty" maxLength:"512" doc:"The list of Microsoft To Do. Leave it out to make a new list there."`
	NewListName string    `json:"newListName,omitempty" maxLength:"100" doc:"The name of the new list. Without it, the name of the shopping list."`
}

func todoLinkOut(l mstodo.Link) TodoLinkOut {
	return TodoLinkOut{
		ID: l.ID, ListID: l.ListID, ListName: l.ListName, TodoListID: l.TodoListID, TodoListName: l.TodoListName,
		SyncedAt: l.SyncedAt, Problem: l.Problem, Detail: l.Detail, Push: l.Push, CreatedAt: l.CreatedAt,
	}
}

const todoDoc = `A household can connect one Microsoft account and keep a shopping list and a list of Microsoft To Do the same. New items, new texts and checks go from each side to the other. The server speaks with Microsoft for that, so no other program is necessary.

The server needs an app registration of Microsoft: the settings MSTODO_CLIENT_ID and MSTODO_CLIENT_SECRET. Without them, enabled is false.

Only a person who can manage the household can read and change this.`

// todoCookie keeps the state of a sign-in at Microsoft.
const todoCookie = "mealie_mstodo"

const (
	todoPath = "/api/v1/microsoft-todo"
	// todoPage is the page of the app for Microsoft To Do.
	todoPage = "/household/microsoft-todo"
)

func (h *handlers) todoCookie(value string, maxAge int) http.Cookie {
	return http.Cookie{
		Name: todoCookie, Value: value, Path: todoPath, MaxAge: maxAge,
		HttpOnly: true, Secure: h.SecureCookies, SameSite: http.SameSiteLaxMode,
	}
}

// todoProblem is the code that the page shows for a sign-in that failed.
func todoProblem(err error) string {
	var ge *mstodo.GraphError
	switch {
	case errors.Is(err, errTodoState):
		return "state"
	case errors.Is(err, errTodoDenied):
		return "denied"
	case errors.Is(err, mstodo.ErrNoToken), errors.As(err, &ge), errors.Is(err, mstodo.ErrSignIn):
		return "refused"
	case errors.Is(err, mstodo.ErrUnreachable):
		return "unreachable"
	}
	return "failed"
}

var (
	errTodoState  = errors.New("the state of the sign-in at Microsoft does not fit")
	errTodoDenied = errors.New("the person did not let the server use the tasks")
)

func (h *handlers) registerMicrosoftTodo(a huma.API) {
	tags := []string{"Microsoft To Do"}
	type statusOutput struct{ Body TodoStatusOut }
	type linkOutput struct{ Body TodoLinkOut }

	// manager returns the actor when the person can manage the household
	// and the server has an app registration.
	manager := func(ctx context.Context) (recipes.Actor, error) {
		if _, err := signedInWith(ctx, canManageHousehold); err != nil {
			return recipes.Actor{}, err
		}
		if !h.Todo.Enabled() {
			return recipes.Actor{}, h.fail(ctx, "microsoft to do", mstodo.ErrOff)
		}
		return actor(ctx)
	}

	huma.Register(a, huma.Operation{
		OperationID: "get-microsoft-todo", Method: http.MethodGet, Path: todoPath,
		Summary: "The link of your household with Microsoft To Do", Description: todoDoc,
		Tags: tags, Security: signedIn, Errors: []int{http.StatusUnauthorized, http.StatusForbidden},
	}, func(ctx context.Context, _ *struct{}) (*statusOutput, error) {
		if _, err := signedInWith(ctx, canManageHousehold); err != nil {
			return nil, err
		}
		out := &statusOutput{Body: TodoStatusOut{Enabled: h.Todo.Enabled(), RedirectURI: h.Todo.RedirectURL(), Items: []TodoLinkOut{}}}
		if !out.Body.Enabled {
			return out, nil
		}
		who, _ := actor(ctx)
		status, err := h.Todo.Status(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "get microsoft to do", err)
		}
		if acc := status.Account; acc != nil {
			out.Body.Account = &TodoAccountOut{Name: acc.Name, Problem: acc.Problem, ConnectedAt: acc.ConnectedAt}
		}
		for _, l := range status.Links {
			out.Body.Items = append(out.Body.Items, todoLinkOut(l))
		}
		return out, nil
	})

	type redirectOutput struct {
		Status    int
		Location  string        `header:"Location"`
		SetCookie []http.Cookie `header:"Set-Cookie"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "connect-microsoft-todo", Method: http.MethodGet, Path: todoPath + "/connect",
		Summary:     "Connect a Microsoft account",
		Description: "Open this address in the browser. It sends the browser to Microsoft, where a person signs in and lets the server read and change the tasks of the account. After that, Microsoft sends the browser to the callback.\n\nA household has one account. A sign-in with another account ends the links of the old one.",
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusFound,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict},
	}, func(ctx context.Context, _ *struct{}) (*redirectOutput, error) {
		if _, err := manager(ctx); err != nil {
			return nil, err
		}
		raw := make([]byte, 24)
		if _, err := rand.Read(raw); err != nil {
			return nil, h.fail(ctx, "connect microsoft to do", err)
		}
		state := hex.EncodeToString(raw)
		return &redirectOutput{
			Status: http.StatusFound, Location: h.Todo.SignInURL(state),
			SetCookie: []http.Cookie{h.todoCookie(state, 600)},
		}, nil
	})

	type callbackInput struct {
		State  string `query:"state" maxLength:"256"`
		Code   string `query:"code" maxLength:"8192"`
		Error  string `query:"error" maxLength:"256" doc:"The error of Microsoft, for example access_denied"`
		Cookie string `cookie:"mealie_mstodo"`
	}
	huma.Register(a, huma.Operation{
		OperationID: "microsoft-todo-callback", Method: http.MethodGet, Path: mstodo.CallbackPath,
		Summary:     "The answer of Microsoft to a sign-in",
		Description: "Microsoft sends the browser here. The server checks the answer, keeps the account for your household and sends the browser to the page /household/microsoft-todo. When it fails, the page gets ?error= with session (nobody is signed in to Mealie, or the person cannot manage the household), state, denied, refused, unreachable or failed.\n\nThe app registration of Microsoft must have this address as a redirect URI.",
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusFound,
	}, func(ctx context.Context, in *callbackInput) (*redirectOutput, error) {
		clear := h.todoCookie("", -1)
		who, err := manager(ctx)
		if err != nil {
			// The browser shows a page of the app, and not an error as JSON.
			return &redirectOutput{Status: http.StatusFound, Location: todoPage + "?error=session", SetCookie: []http.Cookie{clear}}, nil
		}
		fail := func(err error) (*redirectOutput, error) {
			code := todoProblem(err)
			if code == "failed" {
				h.Log.ErrorContext(ctx, "the sign-in at Microsoft for Microsoft To Do failed", "error", err)
			} else {
				h.Log.WarnContext(ctx, "the sign-in at Microsoft for Microsoft To Do did not work", "reason", code, "error", err)
			}
			return &redirectOutput{Status: http.StatusFound, Location: todoPage + "?error=" + code, SetCookie: []http.Cookie{clear}}, nil
		}
		// The state shows that this browser asked for the sign-in.
		if in.Cookie == "" || subtle.ConstantTimeCompare([]byte(in.Cookie), []byte(in.State)) != 1 {
			return fail(errTodoState)
		}
		if in.Error != "" {
			if in.Error == "access_denied" || in.Error == "consent_required" {
				return fail(errTodoDenied)
			}
			return fail(errors.New("Microsoft answered " + in.Error))
		}
		if in.Code == "" {
			return fail(errTodoState)
		}
		if _, err := h.Todo.Connect(ctx, who, in.Code); err != nil {
			return fail(err)
		}
		return &redirectOutput{Status: http.StatusFound, Location: todoPage + "?connected=1", SetCookie: []http.Cookie{clear}}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "disconnect-microsoft-todo", Method: http.MethodDelete, Path: todoPath + "/account",
		Summary:     "Take the Microsoft account away",
		Description: "The links of the account end. The shopping lists and the lists of Microsoft To Do keep their items. The answer is 404 when your household has no account.",
		Tags:        tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Todo.Disconnect(ctx, who); err != nil {
			if errors.Is(err, mstodo.ErrNoAccount) {
				return nil, huma.Error404NotFound("Not found.")
			}
			return nil, h.fail(ctx, "disconnect microsoft to do", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "list-microsoft-todo-lists", Method: http.MethodGet, Path: todoPath + "/lists",
		Summary:     "The lists of Microsoft To Do of the account",
		Description: "The server asks Microsoft for the lists, in the order of Microsoft. The answer is 409 when your household has no account, or Microsoft takes the sign-in no more, and 502 when Microsoft has an error.",
		Tags:        tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusConflict, http.StatusBadGateway},
	}, func(ctx context.Context, _ *struct{}) (*struct{ Body TodoListsOut }, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		lists, err := h.Todo.TodoLists(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "list microsoft to do lists", err)
		}
		status, err := h.Todo.Status(ctx, who)
		if err != nil {
			return nil, h.fail(ctx, "list microsoft to do lists", err)
		}
		linked := map[string]bool{}
		for _, l := range status.Links {
			linked[l.TodoListID] = true
		}
		out := &struct{ Body TodoListsOut }{Body: TodoListsOut{Items: make([]TodoListOut, 0, len(lists))}}
		for _, l := range lists {
			out.Body.Items = append(out.Body.Items, TodoListOut{ID: l.ID, Name: l.Name, Default: l.Default, Shared: l.Shared, Linked: linked[l.ID]})
		}
		return out, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "create-microsoft-todo-link", Method: http.MethodPost, Path: todoPath + "/links",
		Summary:     "Link a shopping list with a list of Microsoft To Do",
		Description: "The first look starts at once. It puts the items of each list on the other one too, and the same item on the two lists stays one item. So choose a list of Microsoft To Do that is for shopping, or leave todoListId out for a new one.\n\nAfter that:\n\n- A new item on one side goes to the other side. In Mealie, an item that the list has already adds to that item.\n- A new text goes to the other side. When the text changed on the two sides, the text of Mealie stays.\n- A check on one side ticks the task off on the other side, and the other way for an open item.\n- An item that is removed in Mealie goes off the other list when it is not ticked off.\n- A task that is deleted or moved in Microsoft To Do checks the item in Mealie. A link never deletes an item in Mealie.\n\nA shopping list can have one link, and so can a list of Microsoft To Do: the answer is 409 for a second one. It is 404 for a shopping list of another household, and 422 for a list that the account does not have.",
		Tags:        tags, Security: signedIn, DefaultStatus: http.StatusCreated,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity, http.StatusBadGateway},
	}, func(ctx context.Context, in *struct{ Body TodoLinkBody }) (*linkOutput, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		link, err := h.Todo.CreateLink(ctx, who, mstodo.LinkInput{ListID: in.Body.ListID, TodoListID: in.Body.TodoListID, NewListName: in.Body.NewListName})
		if err != nil {
			return nil, h.fail(ctx, "create microsoft to do link", err)
		}
		return &linkOutput{Body: todoLinkOut(link)}, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "delete-microsoft-todo-link", Method: http.MethodDelete, Path: todoPath + "/links/{id}",
		Summary: "End a link", Description: "The two lists keep their items. The answer is 404 for a link of another household.",
		Tags: tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, in *idPath) (*struct{}, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		if err := h.Todo.DeleteLink(ctx, who, in.ID); err != nil {
			return nil, h.fail(ctx, "delete microsoft to do link", err)
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID: "sync-microsoft-todo-link", Method: http.MethodPost, Path: todoPath + "/links/{id}/sync",
		Summary:     "Look at a link now",
		Description: "The server brings the changes of each list to the other one and waits for the end. The answer is 200 also when the look did not work: read problem and detail.",
		Tags:        tags, Security: signedIn,
		Errors: []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict},
	}, func(ctx context.Context, in *idPath) (*linkOutput, error) {
		who, err := manager(ctx)
		if err != nil {
			return nil, err
		}
		link, err := h.Todo.Sync(ctx, who, in.ID)
		if err != nil {
			return nil, h.fail(ctx, "sync microsoft to do link", err)
		}
		return &linkOutput{Body: todoLinkOut(link)}, nil
	})

	// The body is read in Resolve: Microsoft sends the validation of a new
	// subscription without a body, and Huma refuses that for a RawBody.
	huma.Register(a, huma.Operation{
		OperationID: "microsoft-todo-notifications", Method: http.MethodPost, Path: mstodo.NotifyPath,
		Summary:     "Messages of Microsoft about changed tasks",
		Description: "Microsoft calls this address when a task of a linked list changes, and the server then looks at the link. It is not for people. A message must have the secret of its subscription in clientState; one without it does nothing. The answer is 202, or 200 with the validation token as text.",
		Tags:        tags, DefaultStatus: http.StatusAccepted,
		Responses: map[string]*huma.Response{
			"200": {Description: "The validation token", Content: map[string]*huma.MediaType{"text/plain": {Schema: &huma.Schema{Type: huma.TypeString}}}},
			"202": {Description: "The server took the messages"},
		},
	}, func(ctx context.Context, in *todoNotifyInput) (*huma.StreamResponse, error) {
		if in.ValidationToken != "" {
			return &huma.StreamResponse{Body: func(hctx huma.Context) {
				hctx.SetHeader("Content-Type", "text/plain; charset=utf-8")
				hctx.SetHeader("X-Content-Type-Options", "nosniff")
				hctx.SetStatus(http.StatusOK)
				_, _ = hctx.BodyWriter().Write([]byte(in.ValidationToken))
			}}, nil
		}
		var body struct {
			Value []struct {
				SubscriptionID string `json:"subscriptionId"`
				ClientState    string `json:"clientState"`
			} `json:"value"`
		}
		// A body that is not JSON has no message.
		if h.Todo.Enabled() && json.Unmarshal(in.body, &body) == nil {
			// Microsoft puts some changes in one message. A message with
			// more is cut: the server looks at each link from time to time too.
			body.Value = body.Value[:min(len(body.Value), maxTodoChanges)]
			messages := make([]mstodo.Notification, 0, len(body.Value))
			for _, v := range body.Value {
				messages = append(messages, mstodo.Notification{SubscriptionID: v.SubscriptionID, ClientState: v.ClientState})
			}
			h.Todo.Notified(ctx, messages)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) { hctx.SetStatus(http.StatusAccepted) }}, nil
	})
}

// todoNotifyInput is a message of Microsoft about changed tasks.
type todoNotifyInput struct {
	ValidationToken string `query:"validationToken" maxLength:"4096" doc:"Microsoft sends it when the server makes a subscription, and wants it back as text"`
	body            []byte
}

// maxTodoMessage is the most of a message of Microsoft that the server
// reads. A message has an entry of some hundred bytes for each change.
const maxTodoMessage = 256 << 10

// maxTodoChanges is the most changes of one message that the server
// looks up. The address needs no sign-in, so its work has a limit.
const maxTodoChanges = 100

// Resolve reads the body, which can be absent. A body that is too long
// is cut, and then it is not JSON and has no message.
func (in *todoNotifyInput) Resolve(ctx huma.Context) []error {
	if r := ctx.BodyReader(); r != nil && in.ValidationToken == "" {
		in.body, _ = io.ReadAll(io.LimitReader(r, maxTodoMessage))
	}
	return nil
}
