// Package mstodo keeps shopping lists and lists of Microsoft To Do the
// same. A household connects one Microsoft account, and makes a link
// between a shopping list and a list of that account. The server then
// brings new items, new texts and checks from each side to the other.
//
// The server speaks with Microsoft Graph for that. A person signs in at
// Microsoft and lets the server read and change the tasks of the account.
// The server keeps the refresh token of the account and never gives it out.
package mstodo

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/ingredient"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/shopping"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Errors that the API maps to HTTP statuses.
var (
	// ErrOff means that the server has no app registration of Microsoft.
	ErrOff = errors.New("mstodo: Microsoft To Do is not set up on this server")
	// ErrNotFound means that the household does not have the link.
	ErrNotFound = errors.New("mstodo: not found")
	// ErrNoAccount means that the household has no Microsoft account.
	ErrNoAccount = errors.New("mstodo: the household has no Microsoft account")
	// ErrLinked means that the shopping list or the list of Microsoft To
	// Do has a link already.
	ErrLinked = errors.New("mstodo: the list has a link already")
	// ErrNoTodoList means that the account does not have the list.
	ErrNoTodoList = errors.New("mstodo: the account does not have that list")
	// ErrNoToken means that Microsoft gave no refresh token with a sign-in.
	ErrNoToken = errors.New("mstodo: Microsoft gave no refresh token")
)

// The paths of the API that Microsoft uses.
const (
	// CallbackPath is where Microsoft sends the browser after a sign-in.
	CallbackPath = "/api/v1/microsoft-todo/callback"
	// NotifyPath is where Microsoft tells the server about a changed task.
	NotifyPath = "/api/v1/microsoft-todo/notifications"
)

// The problems of an account and of a link.
const (
	// ProblemSignIn: Microsoft takes the sign-in no more.
	ProblemSignIn = "sign_in"
	// ProblemListGone: the list is no longer in Microsoft To Do.
	ProblemListGone = "list_gone"
	// ProblemFailed: the last look had an error. The link tries again.
	ProblemFailed = "failed"
)

// Times of the worker.
const (
	// pollEvery is how often the server asks Microsoft for the changes of
	// a list when Microsoft does not tell it. safetyEvery is how often it
	// asks when Microsoft does, in case a message is lost.
	pollEvery   = 30 * time.Second
	safetyEvery = 10 * time.Minute
	// sweepEvery is how often the worker looks for links whose time has come.
	sweepEvery = 10 * time.Second
	// localDelay and notifyDelay let some changes come together before a look.
	localDelay  = 1500 * time.Millisecond
	notifyDelay = time.Second
	// lookTimeout is the limit of one look.
	lookTimeout = 2 * time.Minute
	// renewBefore is how long before its end a subscription gets more
	// time, and subscribeRetry how long the server waits after it could
	// not make or renew one.
	renewBefore    = 24 * time.Hour
	subscribeRetry = time.Hour
	// workers is how many looks run at the same time.
	workers = 4
)

// MaxListName is the longest name of a new list of Microsoft To Do.
const MaxListName = 100

// Config is what a Service needs.
type Config struct {
	Pool        *pgxpool.Pool
	Shopping    *shopping.Service
	Ingredients *ingredient.Service
	// HTTP makes the requests to Microsoft.
	HTTP *http.Client
	// ClientID and ClientSecret are of the app registration in Microsoft
	// Entra. The feature is off when ClientID is empty.
	ClientID     string
	ClientSecret string
	// Tenant says which accounts can sign in: "common" for all accounts,
	// "consumers" for personal accounts only, or the id of a directory.
	Tenant string
	// BaseURL is the public address of the server, without a slash at the
	// end. Microsoft can tell the server about a change when it is https.
	BaseURL string
	// AuthURL and GraphURL are the addresses of Microsoft. Empty uses the
	// real ones. NotifyURL is the address that Microsoft sends its messages
	// to. Empty uses BaseURL when that is https. Tests set the three.
	AuthURL   string
	GraphURL  string
	NotifyURL string
	Log       *slog.Logger
}

// Service keeps the accounts and the links, and runs the looks.
type Service struct {
	pool        *pgxpool.Pool
	q           *store.Queries
	shopping    *shopping.Service
	ingredients *ingredient.Service
	graph       *graph
	baseURL     string
	notifyURL   string
	enabled     bool
	log         *slog.Logger

	mu sync.Mutex
	// access has the access token of each account.
	access map[uuid.UUID]tokens
	// due says when the worker looks at a link, and lists when it looks at
	// the link of a shopping list that changed.
	due   map[uuid.UUID]time.Time
	lists map[uuid.UUID]time.Time
	// busy has the links that a look works on, and again the ones that
	// need one more look after that.
	busy  map[uuid.UUID]bool
	again map[uuid.UUID]bool
	// locks has one lock for each account and each link.
	locks map[uuid.UUID]*sync.Mutex
	wake  chan struct{}
	slots chan struct{}
	wg    sync.WaitGroup
	// warned has the links whose problem is in the log already.
	warned map[uuid.UUID]bool
}

// New returns a Service. Call Run to keep the links up to date.
func New(cfg Config) *Service {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	base := strings.TrimRight(cfg.BaseURL, "/")
	notify := cfg.NotifyURL
	if notify == "" && strings.HasPrefix(base, "https://") {
		notify = base + NotifyPath
	}
	tenant := strings.TrimSpace(cfg.Tenant)
	if tenant == "" {
		tenant = "common"
	}
	orDefault := func(value, fallback string) string {
		if value = strings.TrimRight(strings.TrimSpace(value), "/"); value != "" {
			return value
		}
		return fallback
	}
	return &Service{
		pool: cfg.Pool, q: store.New(cfg.Pool), shopping: cfg.Shopping, ingredients: cfg.Ingredients,
		graph: &graph{
			http: cfg.HTTP, authURL: orDefault(cfg.AuthURL, DefaultAuthURL), graphURL: orDefault(cfg.GraphURL, DefaultGraphURL),
			tenant: tenant, clientID: strings.TrimSpace(cfg.ClientID), clientSecret: cfg.ClientSecret,
			redirectURL: base + CallbackPath,
		},
		baseURL: base, notifyURL: notify, enabled: strings.TrimSpace(cfg.ClientID) != "", log: cfg.Log,
		access: map[uuid.UUID]tokens{}, due: map[uuid.UUID]time.Time{}, lists: map[uuid.UUID]time.Time{},
		busy: map[uuid.UUID]bool{}, again: map[uuid.UUID]bool{}, locks: map[uuid.UUID]*sync.Mutex{},
		wake: make(chan struct{}, 1), slots: make(chan struct{}, workers), warned: map[uuid.UUID]bool{},
	}
}

// Enabled reports whether the server has an app registration of Microsoft.
func (s *Service) Enabled() bool { return s != nil && s.enabled }

// Push reports whether Microsoft can tell the server about a changed
// task. If not, the server asks each half minute.
func (s *Service) Push() bool { return s.notifyURL != "" }

// RedirectURL is the address that the app registration must have as its
// redirect URI.
func (s *Service) RedirectURL() string { return s.graph.redirectURL }

// SignInURL is the page of Microsoft where a person signs in. state comes
// back to the callback.
func (s *Service) SignInURL(state string) string { return s.graph.authorizeURL(state) }

// lock takes the lock of an account or a link.
func (s *Service) lock(id uuid.UUID) (unlock func()) {
	s.mu.Lock()
	m := s.locks[id]
	if m == nil {
		m = &sync.Mutex{}
		s.locks[id] = m
	}
	s.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// Account is the Microsoft account of a household.
type Account struct {
	ID uuid.UUID
	// Name is the name that Microsoft gives for the account.
	Name string
	// Problem is ProblemSignIn when a person must connect the account again.
	Problem     string
	ConnectedAt time.Time
}

// Link is a link between a shopping list and a list of Microsoft To Do.
type Link struct {
	ID           uuid.UUID
	ListID       uuid.UUID
	ListName     string
	TodoListID   string
	TodoListName string
	// SyncedAt is the last look without a problem.
	SyncedAt *time.Time
	// Problem is empty, ProblemListGone or ProblemFailed, and Detail says
	// more about a look that failed.
	Problem string
	Detail  string
	// Push is true when Microsoft tells the server about a change of this list.
	Push      bool
	CreatedAt time.Time
}

// Status is the account of a household and its links.
type Status struct {
	// Account is nil when the household has none.
	Account *Account
	Links   []Link
}

func accountOf(a store.TodoAccount) *Account {
	return &Account{ID: a.ID, Name: a.AccountName, Problem: a.Problem, ConnectedAt: a.CreatedAt}
}

func linkOf(l store.TodoLink, listName string, now time.Time) Link {
	return Link{
		ID: l.ID, ListID: l.ListID, ListName: listName, TodoListID: l.TodoListID, TodoListName: l.TodoListName,
		SyncedAt: l.SyncedAt, Problem: l.Problem, Detail: l.Detail, CreatedAt: l.CreatedAt,
		Push: l.SubscriptionID != "" && l.SubscriptionExpiresAt != nil && l.SubscriptionExpiresAt.After(now),
	}
}

// Status returns the account of the actor's household and its links by
// the names of the shopping lists.
func (s *Service) Status(ctx context.Context, a recipes.Actor) (Status, error) {
	out := Status{Links: []Link{}}
	acc, err := s.q.GetTodoAccount(ctx, a.HouseholdID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return Status{}, err
	}
	out.Account = accountOf(acc)
	rows, err := s.q.ListTodoLinks(ctx, a.HouseholdID)
	if err != nil {
		return Status{}, err
	}
	now := time.Now()
	for _, r := range rows {
		out.Links = append(out.Links, linkOf(r.TodoLink, r.ListName, now))
	}
	return out, nil
}

// Connect gives the actor's household the account of a sign-in. code is
// what Microsoft sent to the callback. A household that had another
// account loses the links of that one. The same account keeps its links.
func (s *Service) Connect(ctx context.Context, a recipes.Actor, code string) (Account, error) {
	if !s.enabled {
		return Account{}, ErrOff
	}
	t, err := s.graph.exchange(ctx, code)
	if err != nil {
		return Account{}, err
	}
	if t.Refresh == "" {
		return Account{}, ErrNoToken
	}
	var (
		acc    store.TodoAccount
		ended  []store.TodoLink
		before *store.TodoAccount
	)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockTodoAccounts(ctx, a.HouseholdID); err != nil {
			return err
		}
		old, err := q.GetTodoAccount(ctx, a.HouseholdID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		case !sameAccount(old, t):
			rows, err := q.ListTodoLinks(ctx, a.HouseholdID)
			if err != nil {
				return err
			}
			for _, r := range rows {
				ended = append(ended, r.TodoLink)
			}
			if _, err := q.DeleteTodoAccount(ctx, a.HouseholdID); err != nil {
				return err
			}
			before = &old
		}
		var userID *uuid.UUID
		if a.UserID != uuid.Nil {
			userID = &a.UserID
		}
		acc, err = q.UpsertTodoAccount(ctx, store.UpsertTodoAccountParams{
			GroupID: a.GroupID, HouseholdID: a.HouseholdID, UserID: userID,
			AccountName: t.Name, Subject: t.Subject, RefreshToken: t.Refresh,
		})
		return err
	})
	if err != nil {
		return Account{}, err
	}
	if before != nil {
		s.forget(*before, ended)
	}
	s.mu.Lock()
	s.access[acc.ID] = t
	s.mu.Unlock()
	s.nudge()
	return *accountOf(acc), nil
}

// sameAccount reports whether a sign-in is for the account that the
// household has.
func sameAccount(old store.TodoAccount, t tokens) bool {
	if old.Subject != "" && t.Subject != "" {
		return old.Subject == t.Subject
	}
	return old.AccountName != "" && strings.EqualFold(old.AccountName, t.Name)
}

// Disconnect takes the account of the actor's household away, with its
// links. The lists keep their items.
func (s *Service) Disconnect(ctx context.Context, a recipes.Actor) error {
	var (
		acc   store.TodoAccount
		ended []store.TodoLink
	)
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.LockTodoAccounts(ctx, a.HouseholdID); err != nil {
			return err
		}
		rows, err := q.ListTodoLinks(ctx, a.HouseholdID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			ended = append(ended, r.TodoLink)
		}
		acc, err = q.DeleteTodoAccount(ctx, a.HouseholdID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoAccount
	}
	if err != nil {
		return err
	}
	s.forget(acc, ended)
	return nil
}

// forget ends the subscriptions of links that are gone, and drops the
// access token of an account that is gone. Microsoft ends a subscription
// by itself after 3 days, so an error here is no problem.
func (s *Service) forget(acc store.TodoAccount, ended []store.TodoLink) {
	s.mu.Lock()
	t, ok := s.access[acc.ID]
	delete(s.access, acc.ID)
	s.mu.Unlock()
	var ids []string
	for _, l := range ended {
		if l.SubscriptionID != "" {
			ids = append(ids, l.SubscriptionID)
		}
	}
	if len(ids) == 0 {
		return
	}
	s.wg.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if !ok || time.Until(t.Expires) < time.Minute {
			var err error
			if t, err = s.graph.refresh(ctx, acc.RefreshToken); err != nil {
				return
			}
		}
		for _, id := range ids {
			if err := s.graph.unsubscribe(ctx, t.Access, id); err != nil {
				s.log.Debug("end a subscription of Microsoft To Do", "error", err)
			}
		}
	})
}

// token returns an access token for the account of a household.
func (s *Service) token(ctx context.Context, householdID uuid.UUID) (string, store.TodoAccount, error) {
	acc, err := s.q.GetTodoAccount(ctx, householdID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", store.TodoAccount{}, ErrNoAccount
	}
	if err != nil {
		return "", store.TodoAccount{}, err
	}
	// One request for a token at a time for an account: Microsoft gives a
	// new refresh token with each one.
	defer s.lock(acc.ID)()
	s.mu.Lock()
	t, ok := s.access[acc.ID]
	s.mu.Unlock()
	if ok && time.Until(t.Expires) > time.Minute {
		return t.Access, acc, nil
	}
	// Another request can have a new refresh token by now.
	if acc, err = s.q.GetTodoAccount(ctx, householdID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", store.TodoAccount{}, ErrNoAccount
		}
		return "", store.TodoAccount{}, err
	}
	if acc.Problem != "" {
		return "", acc, ErrSignIn
	}
	t, err = s.graph.refresh(ctx, acc.RefreshToken)
	if errors.Is(err, ErrSignIn) {
		s.log.WarnContext(ctx, "Microsoft does not take the sign-in of a household any more", "account", acc.ID, "error", err)
		if err := s.q.SetTodoAccountProblem(context.WithoutCancel(ctx), store.SetTodoAccountProblemParams{ID: acc.ID, Problem: ProblemSignIn}); err != nil {
			s.log.ErrorContext(ctx, "save the problem of a Microsoft account", "account", acc.ID, "error", err)
		}
		return "", acc, ErrSignIn
	}
	if err != nil {
		return "", acc, err
	}
	if t.Refresh != "" && t.Refresh != acc.RefreshToken {
		// Without the new refresh token the next request would fail, so
		// the save does not stop with the request.
		if err := s.q.SetTodoAccountToken(context.WithoutCancel(ctx), store.SetTodoAccountTokenParams{ID: acc.ID, RefreshToken: t.Refresh}); err != nil {
			return "", acc, err
		}
	}
	s.mu.Lock()
	s.access[acc.ID] = t
	s.mu.Unlock()
	return t.Access, acc, nil
}

// expire drops the access token of an account that Microsoft refused.
func (s *Service) expire(accountID uuid.UUID, err error) {
	var ge *GraphError
	if errors.As(err, &ge) && ge.Status == http.StatusUnauthorized {
		s.mu.Lock()
		delete(s.access, accountID)
		s.mu.Unlock()
	}
}

// TodoLists returns the lists of Microsoft To Do of the account of the
// actor's household.
func (s *Service) TodoLists(ctx context.Context, a recipes.Actor) ([]TodoList, error) {
	token, acc, err := s.token(ctx, a.HouseholdID)
	if err != nil {
		return nil, err
	}
	lists, err := s.graph.lists(ctx, token)
	if err != nil {
		s.expire(acc.ID, err)
		return nil, err
	}
	return lists, nil
}

// LinkInput is what a person chooses for a link.
type LinkInput struct {
	// ListID is the shopping list.
	ListID uuid.UUID
	// TodoListID is the list of Microsoft To Do. With an empty one, the
	// server makes a new list there with the name NewListName, or with
	// the name of the shopping list.
	TodoListID  string
	NewListName string
}

// CreateLink makes a link for the actor's household and starts its first
// look, which puts the items of each list on the other one too.
func (s *Service) CreateLink(ctx context.Context, a recipes.Actor, in LinkInput) (Link, error) {
	// shopping.ErrNotFound for a list of another household.
	list, err := s.shopping.Get(ctx, a, in.ListID)
	if err != nil {
		return Link{}, err
	}
	token, acc, err := s.token(ctx, a.HouseholdID)
	if err != nil {
		return Link{}, err
	}
	links, err := s.q.ListTodoLinks(ctx, a.HouseholdID)
	if err != nil {
		return Link{}, err
	}
	for _, l := range links {
		if l.TodoLink.ListID == in.ListID || (in.TodoListID != "" && l.TodoLink.TodoListID == in.TodoListID) {
			return Link{}, ErrLinked
		}
	}
	var target TodoList
	if in.TodoListID == "" {
		name := strings.TrimSpace(in.NewListName)
		if name == "" {
			name = list.Name
		}
		if r := []rune(name); len(r) > MaxListName {
			name = strings.TrimSpace(string(r[:MaxListName]))
		}
		target, err = s.graph.createList(ctx, token, name)
	} else {
		var lists []TodoList
		if lists, err = s.graph.lists(ctx, token); err == nil {
			i := slices.IndexFunc(lists, func(l TodoList) bool { return l.ID == in.TodoListID })
			if i < 0 {
				return Link{}, ErrNoTodoList
			}
			target = lists[i]
		}
	}
	if err != nil {
		s.expire(acc.ID, err)
		return Link{}, err
	}
	row, err := s.q.CreateTodoLink(ctx, store.CreateTodoLinkParams{
		AccountID: acc.ID, TodoListID: target.ID, TodoListName: target.Name, ListID: in.ListID, HouseholdID: a.HouseholdID,
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Link{}, shopping.ErrNotFound
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return Link{}, ErrLinked
	case errors.As(err, &pgErr) && pgErr.Code == "23503":
		// The account went away in the meantime.
		return Link{}, ErrNoAccount
	case err != nil:
		return Link{}, err
	}
	s.kick(row.ID, 0)
	return linkOf(row, list.Name, time.Now()), nil
}

// DeleteLink ends a link of the actor's household. The two lists keep
// their items.
func (s *Service) DeleteLink(ctx context.Context, a recipes.Actor, id uuid.UUID) error {
	row, err := s.q.DeleteTodoLink(ctx, store.DeleteTodoLinkParams{ID: id, HouseholdID: a.HouseholdID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if row.SubscriptionID != "" {
		s.wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			token, _, err := s.token(ctx, row.HouseholdID)
			if err == nil {
				err = s.graph.unsubscribe(ctx, token, row.SubscriptionID)
			}
			if err != nil {
				s.log.Debug("end a subscription of Microsoft To Do", "error", err)
			}
		})
	}
	return nil
}

// Sync looks at a link of the actor's household now, and returns the link
// as it is after the look. Problem says whether the look worked.
func (s *Service) Sync(ctx context.Context, a recipes.Actor, id uuid.UUID) (Link, error) {
	if _, err := s.q.GetTodoLink(ctx, store.GetTodoLinkParams{ID: id, HouseholdID: a.HouseholdID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Link{}, ErrNotFound
		}
		return Link{}, err
	}
	s.look(ctx, id)
	row, err := s.q.GetTodoLink(ctx, store.GetTodoLinkParams{ID: id, HouseholdID: a.HouseholdID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	if err != nil {
		return Link{}, err
	}
	return linkOf(row.TodoLink, row.ListName, time.Now()), nil
}

// Notification is one message of Microsoft about a changed task.
type Notification struct {
	SubscriptionID string
	// ClientState is the secret that the server gave to the subscription.
	ClientState string
}

// Notified takes the messages of Microsoft and plans a look at each link
// that has a changed task. A message without the secret of its link is
// from somebody else and does nothing.
func (s *Service) Notified(ctx context.Context, messages []Notification) {
	seen := map[string]bool{}
	for _, m := range messages {
		if m.SubscriptionID == "" || seen[m.SubscriptionID] {
			continue
		}
		seen[m.SubscriptionID] = true
		row, err := s.q.GetTodoLinkBySubscription(ctx, m.SubscriptionID)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				s.log.ErrorContext(ctx, "find the link of a message of Microsoft", "error", err)
			}
			continue
		}
		if subtle.ConstantTimeCompare([]byte(row.SubscriptionSecret), []byte(m.ClientState)) != 1 {
			s.log.WarnContext(ctx, "a message about a list of Microsoft To Do has the wrong secret", "link", row.ID)
			continue
		}
		s.kick(row.ID, notifyDelay)
	}
}

// ListChanged plans a look at the link of a shopping list whose items
// changed. It is the listener of shopping.Service.OnChange.
func (s *Service) ListChanged(listID uuid.UUID) {
	if !s.enabled {
		return
	}
	s.mu.Lock()
	if _, ok := s.lists[listID]; !ok {
		s.lists[listID] = time.Now().Add(localDelay)
	}
	s.mu.Unlock()
}

// kick plans a look at a link after a delay.
func (s *Service) kick(linkID uuid.UUID, delay time.Duration) {
	at := time.Now().Add(delay)
	s.mu.Lock()
	if old, ok := s.due[linkID]; !ok || at.Before(old) {
		s.due[linkID] = at
	}
	s.mu.Unlock()
	if delay == 0 {
		s.nudge()
	}
}

// nudge wakes the worker now.
func (s *Service) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run keeps the links up to date until ctx ends: it looks at a link when
// its shopping list changed, when Microsoft says that a task changed, and
// from time to time. It returns when the looks that run have ended.
func (s *Service) Run(ctx context.Context) {
	if !s.enabled {
		return
	}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	var swept time.Time
	for {
		select {
		case <-ctx.Done():
			s.wg.Wait()
			return
		case <-tick.C:
		case <-s.wake:
			swept = time.Time{}
		}
		now := time.Now()
		for _, id := range s.dueLinks(ctx, now) {
			s.start(ctx, id)
		}
		if now.Sub(swept) >= sweepEvery {
			swept = now
			if err := s.sweep(ctx, now); err != nil && ctx.Err() == nil {
				s.log.ErrorContext(ctx, "look for the links with Microsoft To Do whose time has come", "error", err)
			}
		}
	}
}

// dueLinks takes the links whose planned time has come.
func (s *Service) dueLinks(ctx context.Context, now time.Time) []uuid.UUID {
	var ids, lists []uuid.UUID
	s.mu.Lock()
	for id, at := range s.due {
		if !at.After(now) {
			ids = append(ids, id)
			delete(s.due, id)
		}
	}
	for id, at := range s.lists {
		if !at.After(now) {
			lists = append(lists, id)
			delete(s.lists, id)
		}
	}
	s.mu.Unlock()
	for _, listID := range lists {
		id, err := s.q.GetTodoLinkIDByList(ctx, listID)
		if err == nil && !slices.Contains(ids, id) {
			ids = append(ids, id)
		} else if err != nil && !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "find the link of a shopping list", "error", err)
		}
	}
	return ids
}

// sweep plans a look at each link whose time has come.
func (s *Service) sweep(ctx context.Context, now time.Time) error {
	rows, err := s.q.ListTodoLinksForSync(ctx)
	if err != nil {
		return err
	}
	for _, r := range rows {
		l := r.TodoLink
		// These two wait for a person.
		if r.AccountProblem != "" || l.Problem == ProblemListGone {
			continue
		}
		every := pollEvery
		if s.Push() && l.SubscriptionID != "" && l.SubscriptionExpiresAt != nil && l.SubscriptionExpiresAt.After(now) {
			every = safetyEvery
		}
		age := every
		if l.CheckedAt != nil {
			age = now.Sub(*l.CheckedAt)
		}
		// A shopping list with a change that the link did not hear of.
		missed := l.ListSeenAt == nil || !l.ListSeenAt.Equal(r.ListUpdatedAt)
		if age >= every || (missed && age >= pollEvery) || (s.subscriptionDue(l, now) && age >= time.Minute) {
			s.start(ctx, l.ID)
		}
	}
	return nil
}

// start runs a look at a link in the background. A link that a look
// works on gets one more look after that.
func (s *Service) start(ctx context.Context, id uuid.UUID) {
	s.mu.Lock()
	if s.busy[id] {
		s.again[id] = true
		s.mu.Unlock()
		return
	}
	s.busy[id] = true
	s.mu.Unlock()
	s.wg.Go(func() {
		for {
			select {
			case s.slots <- struct{}{}:
				s.look(ctx, id)
				<-s.slots
			case <-ctx.Done():
			}
			s.mu.Lock()
			more := s.again[id] && ctx.Err() == nil
			delete(s.again, id)
			if !more {
				delete(s.busy, id)
			}
			s.mu.Unlock()
			if !more {
				return
			}
		}
	})
}

// look looks at one link and writes down how it ended.
func (s *Service) look(ctx context.Context, id uuid.UUID) {
	defer s.lock(id)()
	ctx, cancel := context.WithTimeout(ctx, lookTimeout)
	defer cancel()
	row, err := s.q.GetTodoLinkForSync(ctx, id)
	if err != nil {
		// A link that a person ended has no row.
		if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "read a link with Microsoft To Do", "link", id, "error", err)
		}
		return
	}
	link := row.TodoLink
	result := store.SetTodoLinkResultParams{ID: id, DeltaLink: link.DeltaLink, ListSeenAt: link.ListSeenAt}
	err = s.sync(ctx, row, &result)
	switch {
	case err == nil:
		s.mu.Lock()
		was := s.warned[id]
		delete(s.warned, id)
		s.mu.Unlock()
		if was {
			s.log.InfoContext(ctx, "a link with Microsoft To Do works again", "link", id)
		}
	case errors.Is(err, ErrSignIn), errors.Is(err, ErrNoAccount):
		// The account has the problem, and the page says so.
		return
	case ctx.Err() != nil && errors.Is(err, context.Canceled):
		// The server stops.
		return
	default:
		result.KeepState = true
		result.Problem, result.Detail = ProblemFailed, detail(err)
		if notFound(err) && errors.Is(err, errList) {
			result.Problem, result.Detail = ProblemListGone, ""
		}
		s.mu.Lock()
		was := s.warned[id]
		s.warned[id] = true
		s.mu.Unlock()
		if !was {
			s.log.WarnContext(ctx, "a link with Microsoft To Do waits. It tries again", "link", id, "problem", result.Problem, "error", err)
		}
	}
	if err := s.q.SetTodoLinkResult(context.WithoutCancel(ctx), result); err != nil {
		s.log.ErrorContext(ctx, "save the result of a look at a link with Microsoft To Do", "link", id, "error", err)
	}
}

// errList marks an error of the request for the changes of the list
// itself. A 404 there means that the list is gone.
var errList = errors.New("mstodo: the list of Microsoft To Do")

// detail is the text of an error for the page of the links. An error of
// the server itself stays in the log.
func detail(err error) string {
	var ge *GraphError
	switch {
	case errors.As(err, &ge):
		return firstLine(ge.Error())
	case errors.Is(err, ErrUnreachable), errors.Is(err, context.DeadlineExceeded):
		return "Microsoft did not answer."
	case errors.Is(err, shopping.ErrTooManyItems):
		return "The shopping list has the most items it can have."
	}
	return "The server had an error."
}

// sync brings the changes of each list of a link to the other one. It
// writes the state for the next look into result.
func (s *Service) sync(ctx context.Context, row store.GetTodoLinkForSyncRow, result *store.SetTodoLinkResultParams) error {
	link, acc := row.TodoLink, row.TodoAccount
	token, _, err := s.token(ctx, link.HouseholdID)
	if err != nil {
		return err
	}
	s.keepSubscription(ctx, token, link, time.Now())
	ch, err := s.graph.changes(ctx, token, link.TodoListID, link.DeltaLink)
	if err != nil {
		s.expire(acc.ID, err)
		return errors.Join(errList, err)
	}
	stored, err := s.q.ListTodoPairs(ctx, link.ID)
	if err != nil {
		return err
	}
	pairs := make([]*pair, len(stored))
	for i, p := range stored {
		pairs[i] = &pair{TaskID: p.TaskID, ItemID: p.ItemID, ItemText: p.ItemText, TaskText: p.TaskText, Done: p.Done}
	}
	before, err := json.Marshal(pairs)
	if err != nil {
		return err
	}
	actor := recipes.Actor{GroupID: link.GroupID, HouseholdID: link.HouseholdID}
	l := &look{
		todo: &graphTodo{g: s.graph, token: token, listID: link.TodoListID, from: &resource{
			WebURL: s.baseURL + "/shopping/" + link.ListID.String(), ApplicationName: "Mealie", DisplayName: "Mealie",
		}},
		local: &shoppingLocal{s: s, a: actor, listID: link.ListID},
		pairs: pairs,
	}
	runErr := l.run(ctx, ch)
	s.expire(acc.ID, runErr)
	// The pairs are right also after an error: they say what the look did.
	slices.SortFunc(l.pairs, func(a, b *pair) int { return strings.Compare(a.TaskID, b.TaskID) })
	after, err := json.Marshal(l.pairs)
	if err != nil {
		return err
	}
	if string(after) != string(before) {
		err := pgx.BeginFunc(context.WithoutCancel(ctx), s.pool, func(tx pgx.Tx) error {
			q := s.q.WithTx(tx)
			if err := q.DeleteTodoPairs(ctx, link.ID); err != nil {
				return err
			}
			if len(l.pairs) == 0 {
				return nil
			}
			return q.InsertTodoPairs(ctx, store.InsertTodoPairsParams{LinkID: link.ID, Rows: after})
		})
		if err != nil {
			return err
		}
	}
	if runErr != nil {
		return runErr
	}
	seen := l.list.UpdatedAt
	result.DeltaLink, result.ListSeenAt = ch.Next, &seen
	return nil
}

// subscriptionDue reports whether a link needs a new subscription or more
// time for the one it has, and the server did not try a short time ago.
func (s *Service) subscriptionDue(link store.TodoLink, now time.Time) bool {
	if !s.Push() {
		return false
	}
	live := link.SubscriptionID != "" && link.SubscriptionExpiresAt != nil && link.SubscriptionExpiresAt.After(now)
	if live && link.SubscriptionExpiresAt.Sub(now) > renewBefore {
		return false
	}
	return link.SubscriptionTriedAt == nil || now.Sub(*link.SubscriptionTriedAt) >= subscribeRetry
}

// keepSubscription makes the subscription of a link, or gives it more
// time. Without one the link still works: the server then asks more often.
func (s *Service) keepSubscription(ctx context.Context, token string, link store.TodoLink, now time.Time) {
	if !s.subscriptionDue(link, now) {
		return
	}
	save := store.SetTodoLinkSubscriptionParams{
		ID: link.ID, SubscriptionID: link.SubscriptionID, SubscriptionSecret: link.SubscriptionSecret,
		SubscriptionExpiresAt: link.SubscriptionExpiresAt,
	}
	live := link.SubscriptionID != "" && link.SubscriptionExpiresAt != nil && link.SubscriptionExpiresAt.After(now)
	var err error
	if live {
		var expires time.Time
		if expires, err = s.graph.renew(ctx, token, link.SubscriptionID, now); err == nil {
			save.SubscriptionExpiresAt = &expires
		}
	}
	if !live || notFound(err) {
		secret := make([]byte, 32)
		if _, err = rand.Read(secret); err == nil {
			var (
				subID   string
				expires time.Time
			)
			save.SubscriptionID, save.SubscriptionSecret, save.SubscriptionExpiresAt = "", "", nil
			if subID, expires, err = s.graph.subscribe(ctx, token, link.TodoListID, s.notifyURL, hex.EncodeToString(secret), now); err == nil {
				save.SubscriptionID, save.SubscriptionSecret, save.SubscriptionExpiresAt = subID, hex.EncodeToString(secret), &expires
			}
		}
	}
	if err != nil {
		s.log.WarnContext(ctx, "Microsoft gave no subscription for a list of Microsoft To Do, so the server asks for its changes each half minute",
			"link", link.ID, "error", err)
	}
	if err := s.q.SetTodoLinkSubscription(context.WithoutCancel(ctx), save); err != nil {
		s.log.ErrorContext(ctx, "save the subscription of a link with Microsoft To Do", "link", link.ID, "error", err)
	}
}

// graphTodo is a list of Microsoft To Do for a look.
type graphTodo struct {
	g      *graph
	token  string
	listID string
	from   *resource
}

func (t *graphTodo) get(ctx context.Context, id string) (Task, error) {
	return t.g.task(ctx, t.token, t.listID, id)
}

func (t *graphTodo) add(ctx context.Context, title string) (Task, error) {
	return t.g.addTask(ctx, t.token, t.listID, title, t.from)
}

func (t *graphTodo) rename(ctx context.Context, id, title string) (Task, error) {
	return t.g.updateTask(ctx, t.token, t.listID, id, &title, nil)
}

func (t *graphTodo) setDone(ctx context.Context, id string, done bool) error {
	_, err := t.g.updateTask(ctx, t.token, t.listID, id, nil, &done)
	return err
}

func (t *graphTodo) remove(ctx context.Context, id string) error {
	return t.g.deleteTask(ctx, t.token, t.listID, id)
}

// shoppingLocal is a shopping list for a look.
type shoppingLocal struct {
	s      *Service
	a      recipes.Actor
	listID uuid.UUID
}

func (l *shoppingLocal) list(ctx context.Context) (shopping.List, error) {
	return l.s.shopping.Get(ctx, l.a, l.listID)
}

// read gives the item for each text. When the reader fails, each text is
// the note of its item.
func (l *shoppingLocal) read(ctx context.Context, texts []string) ([]shopping.ItemInput, error) {
	lines, err := l.s.ingredients.ParseNLP(ctx, catalog.Scope{GroupID: l.a.GroupID, HouseholdID: l.a.HouseholdID}, texts)
	if err != nil && ctx.Err() != nil {
		return nil, err
	}
	if err != nil || len(lines) != len(texts) {
		l.s.log.WarnContext(ctx, "the ingredient reader did not read the tasks of Microsoft To Do", "error", err)
		lines = make([]ingredient.Line, len(texts))
	}
	out := make([]shopping.ItemInput, len(texts))
	for i, text := range texts {
		out[i] = itemFor(lines[i], text)
	}
	return out, nil
}

func (l *shoppingLocal) add(ctx context.Context, in shopping.ItemInput) (shopping.List, error) {
	return l.s.shopping.AddItems(ctx, l.a, l.listID, []shopping.ItemInput{in})
}

func (l *shoppingLocal) change(ctx context.Context, item shopping.Item, in shopping.ItemInput) (shopping.List, error) {
	in.LabelID = item.OwnLabelID
	return l.s.shopping.UpdateItem(ctx, l.a, l.listID, item.ID, in, item.Checked)
}

func (l *shoppingLocal) check(ctx context.Context, itemID uuid.UUID, checked bool) (shopping.List, error) {
	return l.s.shopping.SetChecked(ctx, l.a, l.listID, []uuid.UUID{itemID}, checked)
}
