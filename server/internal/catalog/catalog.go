// Package catalog manages the reference data that recipes use: tags,
// categories, tools, labels, units and foods. A group shares all of it.
package catalog

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/store"
)

var (
	// ErrNotFound means the item does not exist in the caller's group.
	ErrNotFound = errors.New("catalog: not found")
	// ErrNameTaken means another item in the group has the same name.
	ErrNameTaken = errors.New("catalog: name is already in use")
	// ErrBadReference means the input names an item that is not in the group.
	ErrBadReference = errors.New("catalog: referenced item does not exist")
	// ErrBadCursor means the page cursor is not one this server made.
	ErrBadCursor = errors.New("catalog: invalid cursor")
	// ErrSameItem means a merge names one item as both sides, or a food
	// names itself as its substitute.
	ErrSameItem = errors.New("catalog: the two items are the same")
	// ErrBadLocale means there is no seed data for the locale.
	ErrBadLocale = errors.New("catalog: unknown seed locale")
)

// Scope is the tenant of a request. It always comes from the signed-in user.
type Scope struct {
	GroupID     uuid.UUID
	HouseholdID uuid.UUID
}

// Service reads and writes reference data.
type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

// NewService returns a Service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: store.New(pool)}
}

func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.q.WithTx(tx)) })
}

// PageQuery selects one page of a list.
type PageQuery struct {
	// Q is search text. Empty lists everything.
	Q string
	// Limit is the page size.
	Limit int
	// Cursor is the NextCursor of the previous page. Empty starts at the top.
	Cursor string
}

// Page is one page of a list.
type Page[T any] struct {
	Items []T
	// NextCursor is empty on the last page.
	NextCursor string
}

// cursor is the sort key of the last row of a page.
type cursor struct {
	Rank int32     `json:"r"`
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
}

// keyset holds the query arguments every list shares.
type keyset struct {
	q, pattern string
	after      cursor
	limit      int32
}

// DefaultLimit is the page size when a query gives none.
const DefaultLimit = 50

func (pq *PageQuery) keyset() (keyset, error) {
	if pq.Limit <= 0 {
		pq.Limit = DefaultLimit
	}
	k := keyset{q: strings.TrimSpace(pq.Q), after: cursor{Rank: -1}, limit: int32(pq.Limit) + 1}
	k.pattern = escapeLike(k.q)
	if pq.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(pq.Cursor)
		if err != nil {
			return keyset{}, ErrBadCursor
		}
		if err := json.Unmarshal(raw, &k.after); err != nil {
			return keyset{}, ErrBadCursor
		}
	}
	return k, nil
}

// escapeLike makes s match itself in a LIKE pattern.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// page turns limit+1 rows into a page. key gives the sort key of a row.
func page[R, T any](rows []R, limit int, key func(R) cursor, conv func(R) T) Page[T] {
	out := Page[T]{Items: make([]T, 0, min(len(rows), limit))}
	if len(rows) > limit {
		rows = rows[:limit]
		raw, _ := json.Marshal(key(rows[limit-1]))
		out.NextCursor = base64.RawURLEncoding.EncodeToString(raw)
	}
	for _, r := range rows {
		out.Items = append(out.Items, conv(r))
	}
	return out
}

// mapErr turns database errors into the package's errors.
func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrNameTaken
		case "23503":
			return ErrBadReference
		}
	}
	return err
}

func deleted(n int64, err error) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// cleanList trims the entries and drops empty and repeated ones.
func cleanList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if key := strings.ToLower(s); s != "" && !seen[key] {
			seen[key] = true
			out = append(out, s)
		}
	}
	return out
}
