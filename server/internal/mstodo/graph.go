package mstodo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The addresses of Microsoft.
const (
	// DefaultAuthURL is where people sign in and where the server gets tokens.
	DefaultAuthURL = "https://login.microsoftonline.com"
	// DefaultGraphURL is Microsoft Graph, which has the lists of Microsoft To Do.
	DefaultGraphURL = "https://graph.microsoft.com/v1.0"
)

// scopes is what the server asks of an account: to read and change its
// tasks, and to do so when the person is away.
const scopes = "openid profile offline_access Tasks.ReadWrite"

const (
	// maxAnswer is the most bytes that the server reads of one answer.
	maxAnswer = 8 << 20
	// maxPages is the most pages of one list of answers. A page has up to
	// some hundred tasks.
	maxPages = 200
	// subscriptionLife is how long a subscription lasts. Microsoft allows
	// 4230 minutes for tasks.
	subscriptionLife = 4200 * time.Minute
)

// ErrSignIn means that Microsoft takes the sign-in of the account no
// more. A person must connect the account again.
var ErrSignIn = errors.New("mstodo: Microsoft does not take the sign-in of the account any more")

// ErrUnreachable means that no answer came from Microsoft.
var ErrUnreachable = errors.New("mstodo: Microsoft did not answer")

// GraphError is an answer of Microsoft that is not a success.
type GraphError struct {
	Status int
	// Code and Message are the error as Microsoft writes it.
	Code    string
	Message string
}

func (e *GraphError) Error() string {
	text := fmt.Sprintf("Microsoft answered with status %d", e.Status)
	if e.Code != "" {
		text += " (" + e.Code + ")"
	}
	if e.Message != "" {
		text += ": " + e.Message
	}
	return text
}

// notFound reports whether err says that Microsoft does not have the thing.
func notFound(err error) bool {
	var ge *GraphError
	return errors.As(err, &ge) && ge.Status == http.StatusNotFound
}

// Task is a task of a list of Microsoft To Do, as a link sees it.
type Task struct {
	ID    string
	Title string
	Done  bool
}

// TodoList is a list of Microsoft To Do.
type TodoList struct {
	ID   string
	Name string
	// Default is true for the list "Tasks", which every account has.
	Default bool
	// Shared is true when other people see the list too.
	Shared bool
}

// change is a task in an answer with changes. A part that the answer does
// not have is nil: it is as it was.
type change struct {
	ID    string
	Title *string
	Done  *bool
}

// changes are the tasks of a list that are new or different after the
// last look.
type changes struct {
	Tasks []change
	// Removed are the ids of the tasks that are gone from the list.
	Removed []string
	// Full is true when Tasks has every task of the list: a task that is
	// not in it is gone.
	Full bool
	// Next is the address for the next look.
	Next string
}

// tokens is what Microsoft gives for a sign-in.
type tokens struct {
	Access string
	// Refresh is empty when Microsoft gave no new refresh token.
	Refresh string
	Expires time.Time
	// Name is the name of the account, and Subject the id that Microsoft
	// gives for it. Only a new sign-in has them.
	Name    string
	Subject string
}

// graph speaks with Microsoft.
type graph struct {
	http         *http.Client
	authURL      string
	graphURL     string
	tenant       string
	clientID     string
	clientSecret string
	redirectURL  string
}

// authorizeURL is the page of Microsoft where a person signs in and lets
// the server use the tasks.
func (g *graph) authorizeURL(state string) string {
	q := url.Values{
		"client_id":     {g.clientID},
		"response_type": {"code"},
		"response_mode": {"query"},
		"redirect_uri":  {g.redirectURL},
		"scope":         {scopes},
		"state":         {state},
		// A person with more than one account chooses the one with the lists.
		"prompt": {"select_account"},
	}
	return g.authURL + "/" + url.PathEscape(g.tenant) + "/oauth2/v2.0/authorize?" + q.Encode()
}

// exchange turns the code of a sign-in into tokens.
func (g *graph) exchange(ctx context.Context, code string) (tokens, error) {
	return g.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {g.redirectURL}})
}

// refresh gets a new access token. The error is ErrSignIn when Microsoft
// does not take the refresh token.
func (g *graph) refresh(ctx context.Context, refreshToken string) (tokens, error) {
	return g.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}, "scope": {scopes}})
}

func (g *graph) token(ctx context.Context, form url.Values) (tokens, error) {
	form.Set("client_id", g.clientID)
	form.Set("client_secret", g.clientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.authURL+"/"+url.PathEscape(g.tenant)+"/oauth2/v2.0/token", strings.NewReader(form.Encode()))
	if err != nil {
		return tokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := g.http.Do(req)
	if err != nil {
		return tokens{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return tokens{}, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		IDToken      string `json:"id_token"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
	}
	// An answer that is not JSON has no token, and the status says the rest.
	_ = json.Unmarshal(data, &body)
	if res.StatusCode != http.StatusOK || body.AccessToken == "" {
		// The refresh token is too old, or the person took the access away.
		if body.Error == "invalid_grant" || body.Error == "interaction_required" {
			return tokens{}, fmt.Errorf("%w: %s", ErrSignIn, firstLine(body.Description))
		}
		return tokens{}, &GraphError{Status: res.StatusCode, Code: body.Error, Message: firstLine(body.Description)}
	}
	if body.ExpiresIn <= 0 {
		body.ExpiresIn = 300
	}
	name, subject := account(body.IDToken)
	return tokens{
		Access: body.AccessToken, Refresh: body.RefreshToken,
		Expires: time.Now().Add(time.Duration(body.ExpiresIn) * time.Second), Name: name, Subject: subject,
	}, nil
}

// firstLine is the first line of an error text of Microsoft. The other
// lines have ids of the request.
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.TrimSpace(line)
	if len(line) > 300 {
		line = line[:300]
	}
	return line
}

// account reads the name and the id of the account from the ID token.
// The token comes from Microsoft over TLS in the answer to the server's
// own request, so the server does not check its signature.
func account(idToken string) (name, subject string) {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return "", ""
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", ""
	}
	var claims struct {
		Username string `json:"preferred_username"`
		Email    string `json:"email"`
		Name     string `json:"name"`
		ObjectID string `json:"oid"`
		Subject  string `json:"sub"`
	}
	if json.Unmarshal(data, &claims) != nil {
		return "", ""
	}
	clip := func(text string) string {
		text = strings.TrimSpace(text)
		if len(text) > 200 {
			text = text[:200]
		}
		return text
	}
	for _, text := range []string{claims.Username, claims.Email, claims.Name} {
		if name = clip(text); name != "" {
			break
		}
	}
	if subject = clip(claims.ObjectID); subject == "" {
		subject = clip(claims.Subject)
	}
	return name, subject
}

// call sends one request to Microsoft Graph. rawURL is a path below the
// address of Graph, or a whole address that Graph gave. out gets the JSON
// of the answer when it is not nil.
func (g *graph) call(ctx context.Context, token, method, rawURL string, in, out any) error {
	if strings.HasPrefix(rawURL, "/") {
		rawURL = g.graphURL + rawURL
	} else if !strings.HasPrefix(rawURL, g.graphURL+"/") {
		// The token goes only to Microsoft Graph.
		return fmt.Errorf("mstodo: %q is not an address of Microsoft Graph", rawURL)
	}
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := g.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var problem struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(data, &problem)
		return &GraphError{Status: res.StatusCode, Code: problem.Error.Code, Message: firstLine(problem.Error.Message)}
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("mstodo: the answer of Microsoft Graph is not JSON: %w", err)
	}
	return nil
}

type listJSON struct {
	ID        string `json:"id"`
	Name      string `json:"displayName"`
	WellKnown string `json:"wellknownListName"`
	Shared    bool   `json:"isShared"`
}

func (l listJSON) list() TodoList {
	return TodoList{ID: l.ID, Name: l.Name, Default: l.WellKnown == "defaultList", Shared: l.Shared}
}

// lists returns the lists of Microsoft To Do of the account.
func (g *graph) lists(ctx context.Context, token string) ([]TodoList, error) {
	out := []TodoList{}
	next := "/me/todo/lists"
	for page := 0; next != "" && page < maxPages; page++ {
		var body struct {
			Value []listJSON `json:"value"`
			Next  string     `json:"@odata.nextLink"`
		}
		if err := g.call(ctx, token, http.MethodGet, next, nil, &body); err != nil {
			return nil, err
		}
		for _, l := range body.Value {
			if l.ID != "" {
				out = append(out, l.list())
			}
		}
		next = body.Next
	}
	return out, nil
}

// createList makes a list in Microsoft To Do.
func (g *graph) createList(ctx context.Context, token, name string) (TodoList, error) {
	var body listJSON
	if err := g.call(ctx, token, http.MethodPost, "/me/todo/lists", map[string]string{"displayName": name}, &body); err != nil {
		return TodoList{}, err
	}
	if body.ID == "" {
		return TodoList{}, errors.New("mstodo: Microsoft made a list and gave no id for it")
	}
	return body.list(), nil
}

func tasksPath(listID string) string {
	return "/me/todo/lists/" + url.PathEscape(listID) + "/tasks"
}

type taskJSON struct {
	ID      string           `json:"id"`
	Title   *string          `json:"title"`
	Status  *string          `json:"status"`
	Removed *json.RawMessage `json:"@removed"`
}

func (t taskJSON) task() Task {
	out := Task{ID: t.ID}
	if t.Title != nil {
		out.Title = *t.Title
	}
	out.Done = t.Status != nil && *t.Status == statusDone
	return out
}

// The states of a task that the link writes.
const (
	statusDone = "completed"
	statusOpen = "notStarted"
)

// changes returns the tasks of a list that are new or different after
// the look that gave deltaLink. With an empty deltaLink, and when
// Microsoft does not know the link any more, it returns all tasks.
func (g *graph) changes(ctx context.Context, token, listID, deltaLink string) (changes, error) {
	out, err := g.changesFrom(ctx, token, listID, deltaLink)
	var ge *GraphError
	// 410: the state of the last look is too old. Microsoft has also
	// answered 400 with a code that names the sync state.
	if deltaLink != "" && errors.As(err, &ge) &&
		(ge.Status == http.StatusGone || (ge.Status == http.StatusBadRequest && strings.Contains(strings.ToLower(ge.Code), "sync"))) {
		return g.changesFrom(ctx, token, listID, "")
	}
	return out, err
}

func (g *graph) changesFrom(ctx context.Context, token, listID, deltaLink string) (changes, error) {
	out := changes{Full: deltaLink == ""}
	next := deltaLink
	if next == "" {
		next = tasksPath(listID) + "/delta"
	}
	for page := 0; page < maxPages; page++ {
		var body struct {
			Value []taskJSON `json:"value"`
			Next  string     `json:"@odata.nextLink"`
			Delta string     `json:"@odata.deltaLink"`
		}
		if err := g.call(ctx, token, http.MethodGet, next, nil, &body); err != nil {
			return changes{}, err
		}
		for _, t := range body.Value {
			switch {
			case t.ID == "":
			case t.Removed != nil:
				out.Removed = append(out.Removed, t.ID)
			default:
				c := change{ID: t.ID, Title: t.Title}
				if t.Status != nil {
					done := *t.Status == statusDone
					c.Done = &done
				}
				out.Tasks = append(out.Tasks, c)
			}
		}
		if body.Delta != "" {
			out.Next = body.Delta
			return out, nil
		}
		if body.Next == "" {
			return changes{}, errors.New("mstodo: Microsoft gave the changes of a list without an address for the next look")
		}
		next = body.Next
	}
	return changes{}, errors.New("mstodo: the list of Microsoft To Do has too many pages of changes")
}

// task returns one task.
func (g *graph) task(ctx context.Context, token, listID, taskID string) (Task, error) {
	var body taskJSON
	if err := g.call(ctx, token, http.MethodGet, tasksPath(listID)+"/"+url.PathEscape(taskID), nil, &body); err != nil {
		return Task{}, err
	}
	return body.task(), nil
}

// resource is the link of a task to the place that it comes from.
type resource struct {
	WebURL          string `json:"webUrl"`
	ApplicationName string `json:"applicationName"`
	DisplayName     string `json:"displayName"`
}

// addTask puts a task on a list. from is shown with the task in Microsoft
// To Do as the place that it comes from; nil leaves it out.
func (g *graph) addTask(ctx context.Context, token, listID, title string, from *resource) (Task, error) {
	in := map[string]any{"title": title}
	if from != nil {
		in["linkedResources"] = []resource{*from}
	}
	var body taskJSON
	if err := g.call(ctx, token, http.MethodPost, tasksPath(listID), in, &body); err != nil {
		return Task{}, err
	}
	if body.ID == "" {
		return Task{}, errors.New("mstodo: Microsoft made a task and gave no id for it")
	}
	out := body.task()
	if body.Title == nil {
		out.Title = title
	}
	return out, nil
}

// updateTask gives a task a new title or a new state, and returns the
// task as Microsoft has it then.
func (g *graph) updateTask(ctx context.Context, token, listID, taskID string, title *string, done *bool) (Task, error) {
	in := map[string]any{}
	if title != nil {
		in["title"] = *title
	}
	if done != nil {
		in["status"] = statusOpen
		if *done {
			in["status"] = statusDone
		}
	}
	var body taskJSON
	if err := g.call(ctx, token, http.MethodPatch, tasksPath(listID)+"/"+url.PathEscape(taskID), in, &body); err != nil {
		return Task{}, err
	}
	out := body.task()
	out.ID = taskID
	if body.Title == nil && title != nil {
		out.Title = *title
	}
	if body.Status == nil && done != nil {
		out.Done = *done
	}
	return out, nil
}

// deleteTask takes a task off a list. A task that is gone already is no error.
func (g *graph) deleteTask(ctx context.Context, token, listID, taskID string) error {
	err := g.call(ctx, token, http.MethodDelete, tasksPath(listID)+"/"+url.PathEscape(taskID), nil, nil)
	if notFound(err) {
		return nil
	}
	return err
}

type subscriptionJSON struct {
	ID      string    `json:"id"`
	Expires time.Time `json:"expirationDateTime"`
}

// subscribe asks Microsoft to send a message to notifyURL when a task of
// the list changes. secret comes back in each message.
func (g *graph) subscribe(ctx context.Context, token, listID, notifyURL, secret string, now time.Time) (id string, expires time.Time, err error) {
	want := now.Add(subscriptionLife).UTC().Truncate(time.Second)
	var body subscriptionJSON
	err = g.call(ctx, token, http.MethodPost, "/subscriptions", map[string]any{
		"changeType":         "created,updated,deleted",
		"notificationUrl":    notifyURL,
		"resource":           tasksPath(listID),
		"expirationDateTime": want.Format(time.RFC3339),
		"clientState":        secret,
	}, &body)
	if err != nil {
		return "", time.Time{}, err
	}
	if body.ID == "" {
		return "", time.Time{}, errors.New("mstodo: Microsoft made a subscription and gave no id for it")
	}
	if body.Expires.IsZero() {
		body.Expires = want
	}
	return body.ID, body.Expires, nil
}

// renew makes a subscription last longer.
func (g *graph) renew(ctx context.Context, token, subscriptionID string, now time.Time) (time.Time, error) {
	want := now.Add(subscriptionLife).UTC().Truncate(time.Second)
	var body subscriptionJSON
	err := g.call(ctx, token, http.MethodPatch, "/subscriptions/"+url.PathEscape(subscriptionID),
		map[string]string{"expirationDateTime": want.Format(time.RFC3339)}, &body)
	if err != nil {
		return time.Time{}, err
	}
	if body.Expires.IsZero() {
		body.Expires = want
	}
	return body.Expires, nil
}

// unsubscribe ends a subscription. One that is gone already is no error.
func (g *graph) unsubscribe(ctx context.Context, token, subscriptionID string) error {
	err := g.call(ctx, token, http.MethodDelete, "/subscriptions/"+url.PathEscape(subscriptionID), nil, nil)
	if notFound(err) {
		return nil
	}
	return err
}
