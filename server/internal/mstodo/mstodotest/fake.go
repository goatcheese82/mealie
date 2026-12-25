// Package mstodotest has a stand-in for Microsoft for tests: the sign-in
// with its tokens, and the part of Microsoft Graph that has the lists of
// Microsoft To Do.
package mstodotest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Task is a task of a list of the stand-in.
type Task struct {
	ID    string
	Title string
	Done  bool
	// Linked is the address of the linkedResources of the task.
	Linked string
}

type task struct {
	Task
	// seq is the number of the last change of the task.
	seq int
}

type list struct {
	id, name string
	tasks    []*task
	// removed has the number of the change that took each task away.
	removed map[string]int
}

// Subscription is a subscription that the server made.
type Subscription struct {
	ID          string
	ListID      string
	NotifyURL   string
	ClientState string
	Expires     time.Time
}

// Fake is the stand-in. Its fields with a capital letter are settings: set
// them before the test asks.
type Fake struct {
	// URL is the address of the stand-in. The address of Graph is URL + "/v1.0".
	URL string
	// Account is the name of the account of each new sign-in, and Subject its id.
	Account string
	Subject string
	// PageSize is how many tasks one page of changes has.
	PageSize int
	// Fail makes each request to Graph answer with this status. 0 is off.
	Fail int
	// Revoked makes the sign-in refuse each refresh token.
	Revoked bool
	// NoSubscriptions makes Graph refuse each new subscription.
	NoSubscriptions bool

	mu     sync.Mutex
	srv    *httptest.Server
	seq    int
	nextID int
	lists  []*list
	subs   []Subscription
	// refresh is the refresh token that the sign-in takes, and access the
	// access token that Graph takes.
	refresh string
	access  string
	// Calls counts the requests to Graph, and Tokens the requests for a token.
	calls  int
	tokens int
	// gone makes the next look at the changes answer 410 one time.
	gone bool
}

// New starts the stand-in. It has the list "Tasks".
func New(t *testing.T) *Fake {
	f := &Fake{Account: "ben@example.com", Subject: "subject-1", PageSize: 100}
	f.lists = []*list{{id: "tasks", name: "Tasks", removed: map[string]int{}}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	f.URL = f.srv.URL
	t.Cleanup(f.srv.Close)
	return f
}

// GraphURL is the address of Graph of the stand-in.
func (f *Fake) GraphURL() string { return f.URL + "/v1.0" }

// Lock runs fn while no request works on the stand-in.
func (f *Fake) Lock(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn()
}

// Calls returns how many requests Graph got.
func (f *Fake) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// TokenCalls returns how many requests for a token the sign-in got.
func (f *Fake) TokenCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokens
}

// ExpireDelta makes the next look at the changes of a list answer that
// its state is too old.
func (f *Fake) ExpireDelta() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gone = true
}

// ExpireAccess makes Graph refuse the access token that the server has.
func (f *Fake) ExpireAccess() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.access = ""
}

func (f *Fake) find(listID string) *list {
	for _, l := range f.lists {
		if l.id == listID {
			return l
		}
	}
	return nil
}

func (f *Fake) newID(prefix string) string {
	f.nextID++
	return prefix + "-" + strconv.Itoa(f.nextID)
}

// AddList makes a list, as a person does in Microsoft To Do.
func (f *Fake) AddList(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	l := &list{id: f.newID("list"), name: name, removed: map[string]int{}}
	f.lists = append(f.lists, l)
	return l.id
}

// DeleteList takes a list away.
func (f *Fake) DeleteList(listID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists = slices.DeleteFunc(f.lists, func(l *list) bool { return l.id == listID })
}

// ListID returns the id of the list with a name, or "".
func (f *Fake) ListID(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, l := range f.lists {
		if l.name == name {
			return l.id
		}
	}
	return ""
}

// Add puts a task on a list, as a person does, and returns its id.
func (f *Fake) Add(listID, title string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.add(f.find(listID), title, "").ID
}

func (f *Fake) add(l *list, title, linked string) *task {
	f.seq++
	t := &task{Task: Task{ID: f.newID("task"), Title: title, Linked: linked}, seq: f.seq}
	l.tasks = append(l.tasks, t)
	return t
}

func (l *list) task(id string) *task {
	for _, t := range l.tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// Rename gives a task a new title, as a person does.
func (f *Fake) Rename(listID, taskID, title string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	t := f.find(listID).task(taskID)
	t.Title, t.seq = title, f.seq
}

// SetDone ticks a task off or opens it again, as a person does.
func (f *Fake) SetDone(listID, taskID string, done bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	t := f.find(listID).task(taskID)
	t.Done, t.seq = done, f.seq
}

// Delete takes a task off a list, as a person does.
func (f *Fake) Delete(listID, taskID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.remove(f.find(listID), taskID)
}

func (f *Fake) remove(l *list, taskID string) bool {
	if l.task(taskID) == nil {
		return false
	}
	f.seq++
	l.tasks = slices.DeleteFunc(l.tasks, func(t *task) bool { return t.ID == taskID })
	l.removed[taskID] = f.seq
	return true
}

// Tasks returns the tasks of a list in their order.
func (f *Fake) Tasks(listID string) []Task {
	f.mu.Lock()
	defer f.mu.Unlock()
	l := f.find(listID)
	if l == nil {
		return nil
	}
	out := make([]Task, len(l.tasks))
	for i, t := range l.tasks {
		out[i] = t.Task
	}
	return out
}

// Text gives the tasks of a list as text, by title: "[x] bread, milk".
func (f *Fake) Text(listID string) string {
	tasks := f.Tasks(listID)
	parts := make([]string, len(tasks))
	for i, t := range tasks {
		parts[i] = t.Title
		if t.Done {
			parts[i] = "[x] " + t.Title
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

// TaskID returns the id of the task with a title, or "".
func (f *Fake) TaskID(listID, title string) string {
	for _, t := range f.Tasks(listID) {
		if t.Title == title {
			return t.ID
		}
	}
	return ""
}

// Subscriptions returns the subscriptions that the server has.
func (f *Fake) Subscriptions() []Subscription {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.subs)
}

// Notify sends the message of a changed task to the address of each
// subscription of a list, as Microsoft does. It returns the statuses of
// the answers.
func (f *Fake) Notify(listID string) []int {
	var out []int
	for _, s := range f.Subscriptions() {
		if s.ListID != listID {
			continue
		}
		body := fmt.Sprintf(`{"value":[{"subscriptionId":%q,"clientState":%q,"changeType":"updated","resource":"me/todo/lists/%s/tasks"}]}`,
			s.ID, s.ClientState, listID)
		res, err := http.Post(s.NotifyURL, "application/json", strings.NewReader(body))
		if err != nil {
			out = append(out, 0)
			continue
		}
		res.Body.Close()
		out = append(out, res.StatusCode)
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func graphError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": "The stand-in says " + code + ".\nrequest-id: 1"}})
}

func (f *Fake) serve(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/oauth2/v2.0/token") {
		f.token(w, r)
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, "/v1.0")
	if !ok {
		http.NotFound(w, r)
		return
	}
	f.mu.Lock()
	f.calls++
	fail, access := f.Fail, f.access
	f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+access || access == "" {
		graphError(w, http.StatusUnauthorized, "InvalidAuthenticationToken")
		return
	}
	if fail != 0 {
		graphError(w, fail, "serviceNotAvailable")
		return
	}
	var body map[string]any
	if r.Body != nil {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i := range parts {
		parts[i], _ = url.PathUnescape(parts[i])
	}
	switch {
	case len(parts) == 3 && parts[0] == "me" && parts[1] == "todo" && parts[2] == "lists":
		f.serveLists(w, r, body)
	case len(parts) >= 5 && parts[0] == "me" && parts[1] == "todo" && parts[2] == "lists" && parts[4] == "tasks":
		f.serveTasks(w, r, parts[3], parts[5:], body)
	case parts[0] == "subscriptions":
		f.serveSubscriptions(w, r, parts[1:], body)
	default:
		graphError(w, http.StatusNotFound, "BadRequest")
	}
}

// token is the sign-in. The code "good" is a sign-in that worked.
func (f *Fake) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens++
	if r.PostForm.Get("client_id") != "client" || r.PostForm.Get("client_secret") != "secret" {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client", "error_description": "AADSTS7000215: Invalid client secret."})
		return
	}
	answer := map[string]any{"token_type": "Bearer", "expires_in": 3600}
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		if r.PostForm.Get("code") != "good" || !strings.HasSuffix(r.PostForm.Get("redirect_uri"), "/api/v1/microsoft-todo/callback") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "AADSTS70008: The code has expired.\r\nTrace ID: 1"})
			return
		}
		claims, _ := json.Marshal(map[string]string{"preferred_username": f.Account, "oid": f.Subject})
		answer["id_token"] = "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".sig"
	case "refresh_token":
		if f.Revoked || r.PostForm.Get("refresh_token") != f.refresh || f.refresh == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "AADSTS70000: The refresh token has expired."})
			return
		}
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}
	// Each answer has a new refresh token, and the old one works no more.
	f.refresh, f.access = f.newID("refresh"), f.newID("access")
	answer["refresh_token"], answer["access_token"] = f.refresh, f.access
	writeJSON(w, http.StatusOK, answer)
}

func (f *Fake) serveLists(w http.ResponseWriter, r *http.Request, body map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	one := func(l *list) map[string]any {
		name := "none"
		if l.id == "tasks" {
			name = "defaultList"
		}
		return map[string]any{"id": l.id, "displayName": l.name, "wellknownListName": name, "isShared": false, "isOwner": true}
	}
	switch r.Method {
	case http.MethodGet:
		value := []map[string]any{}
		for _, l := range f.lists {
			value = append(value, one(l))
		}
		writeJSON(w, http.StatusOK, map[string]any{"value": value})
	case http.MethodPost:
		name, _ := body["displayName"].(string)
		if strings.TrimSpace(name) == "" {
			graphError(w, http.StatusBadRequest, "invalidRequest")
			return
		}
		l := &list{id: f.newID("list"), name: name, removed: map[string]int{}}
		f.lists = append(f.lists, l)
		writeJSON(w, http.StatusCreated, one(l))
	default:
		graphError(w, http.StatusMethodNotAllowed, "BadRequest")
	}
}

func taskJSON(t *task) map[string]any {
	status := "notStarted"
	if t.Done {
		status = "completed"
	}
	return map[string]any{"id": t.ID, "title": t.Title, "status": status, "importance": "normal"}
}

func (f *Fake) serveTasks(w http.ResponseWriter, r *http.Request, listID string, rest []string, body map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l := f.find(listID)
	if l == nil {
		graphError(w, http.StatusNotFound, "ErrorItemNotFound")
		return
	}
	switch {
	case len(rest) == 0 && r.Method == http.MethodPost:
		title, _ := body["title"].(string)
		if strings.TrimSpace(title) == "" || len([]rune(title)) > 255 {
			graphError(w, http.StatusBadRequest, "invalidRequest")
			return
		}
		linked := ""
		if resources, _ := body["linkedResources"].([]any); len(resources) > 0 {
			first, _ := resources[0].(map[string]any)
			linked, _ = first["webUrl"].(string)
		}
		// Microsoft takes the spaces at the ends away.
		writeJSON(w, http.StatusCreated, taskJSON(f.add(l, strings.TrimSpace(title), linked)))
	case len(rest) == 1 && rest[0] == "delta" && r.Method == http.MethodGet:
		f.delta(w, r, l)
	case len(rest) == 1:
		t := l.task(rest[0])
		if t == nil {
			graphError(w, http.StatusNotFound, "ErrorItemNotFound")
			return
		}
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, taskJSON(t))
		case http.MethodPatch:
			f.seq++
			t.seq = f.seq
			if title, ok := body["title"].(string); ok {
				t.Title = strings.TrimSpace(title)
			}
			if status, ok := body["status"].(string); ok {
				t.Done = status == "completed"
			}
			writeJSON(w, http.StatusOK, taskJSON(t))
		case http.MethodDelete:
			f.remove(l, t.ID)
			w.WriteHeader(http.StatusNoContent)
		default:
			graphError(w, http.StatusMethodNotAllowed, "BadRequest")
		}
	default:
		graphError(w, http.StatusNotFound, "BadRequest")
	}
}

// delta answers with the tasks that changed after the number in "since",
// in pages of PageSize. Without "since" it answers with all tasks.
func (f *Fake) delta(w http.ResponseWriter, r *http.Request, l *list) {
	q := r.URL.Query()
	if f.gone && q.Has("since") {
		f.gone = false
		graphError(w, http.StatusGone, "SyncStateNotFound")
		return
	}
	since, _ := strconv.Atoi(q.Get("since"))
	skip, _ := strconv.Atoi(q.Get("skip"))
	// until keeps the pages of one look together.
	until, err := strconv.Atoi(q.Get("until"))
	if err != nil {
		until = f.seq
	}
	var value []map[string]any
	for _, t := range l.tasks {
		if t.seq > since && t.seq <= until {
			value = append(value, taskJSON(t))
		}
	}
	if q.Has("since") {
		for id, seq := range l.removed {
			if seq > since && seq <= until {
				value = append(value, map[string]any{"id": id, "@removed": map[string]string{"reason": "deleted"}})
			}
		}
	}
	slices.SortFunc(value, func(a, b map[string]any) int { return strings.Compare(a["id"].(string), b["id"].(string)) })
	base := f.URL + "/v1.0/me/todo/lists/" + url.PathEscape(l.id) + "/tasks/delta"
	answer := map[string]any{}
	if end := skip + f.PageSize; end < len(value) {
		next := url.Values{"skip": {strconv.Itoa(end)}, "until": {strconv.Itoa(until)}}
		if q.Has("since") {
			next.Set("since", strconv.Itoa(since))
		}
		answer["value"], answer["@odata.nextLink"] = value[skip:end], base+"?"+next.Encode()
	} else {
		if skip > len(value) {
			skip = len(value)
		}
		answer["value"], answer["@odata.deltaLink"] = value[skip:], base+"?since="+strconv.Itoa(until)
	}
	if answer["value"] == nil {
		answer["value"] = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, answer)
}

func (f *Fake) serveSubscriptions(w http.ResponseWriter, r *http.Request, rest []string, body map[string]any) {
	switch {
	case len(rest) == 0 && r.Method == http.MethodPost:
		f.mu.Lock()
		refuse := f.NoSubscriptions
		f.mu.Unlock()
		notifyURL, _ := body["notificationUrl"].(string)
		resource, _ := body["resource"].(string)
		state, _ := body["clientState"].(string)
		expires, err := time.Parse(time.RFC3339, fmt.Sprint(body["expirationDateTime"]))
		listID := strings.TrimSuffix(strings.TrimPrefix(resource, "/me/todo/lists/"), "/tasks")
		if refuse || err != nil || listID == resource || time.Until(expires) > 4230*time.Minute {
			graphError(w, http.StatusBadRequest, "InvalidRequest")
			return
		}
		// Microsoft asks the address for the token before it answers.
		res, err := http.Post(notifyURL+"?validationToken="+url.QueryEscape("token <1>"), "text/plain", nil)
		if err != nil {
			graphError(w, http.StatusBadRequest, "ValidationError")
			return
		}
		echo, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusOK || string(echo) != "token <1>" || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") {
			graphError(w, http.StatusBadRequest, "ValidationError")
			return
		}
		f.mu.Lock()
		s := Subscription{ID: f.newID("sub"), ListID: listID, NotifyURL: notifyURL, ClientState: state, Expires: expires}
		f.subs = append(f.subs, s)
		f.mu.Unlock()
		writeJSON(w, http.StatusCreated, map[string]any{"id": s.ID, "expirationDateTime": expires.Format(time.RFC3339)})
	case len(rest) == 1:
		f.mu.Lock()
		defer f.mu.Unlock()
		i := slices.IndexFunc(f.subs, func(s Subscription) bool { return s.ID == rest[0] })
		if i < 0 {
			graphError(w, http.StatusNotFound, "ResourceNotFound")
			return
		}
		switch r.Method {
		case http.MethodPatch:
			expires, err := time.Parse(time.RFC3339, fmt.Sprint(body["expirationDateTime"]))
			if err != nil {
				graphError(w, http.StatusBadRequest, "InvalidRequest")
				return
			}
			f.subs[i].Expires = expires
			writeJSON(w, http.StatusOK, map[string]any{"id": f.subs[i].ID, "expirationDateTime": expires.Format(time.RFC3339)})
		case http.MethodDelete:
			f.subs = slices.Delete(f.subs, i, i+1)
			w.WriteHeader(http.StatusNoContent)
		default:
			graphError(w, http.StatusMethodNotAllowed, "BadRequest")
		}
	default:
		graphError(w, http.StatusNotFound, "BadRequest")
	}
}
