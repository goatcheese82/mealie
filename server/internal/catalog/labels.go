package catalog

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/store"
)

// DefaultLabelColor is the color of a label that has none.
const DefaultLabelColor = "#959595"

// ListLabels returns a page of the group's labels.
func (s *Service) ListLabels(ctx context.Context, sc Scope, pq PageQuery) (Page[store.Label], error) {
	k, err := pq.keyset()
	if err != nil {
		return Page[store.Label]{}, err
	}
	rows, err := s.q.ListLabels(ctx, store.ListLabelsParams{
		GroupID: sc.GroupID, Q: k.q, Pattern: k.pattern,
		AfterRank: k.after.Rank, AfterName: k.after.Name, AfterID: k.after.ID, Lim: k.limit,
	})
	if err != nil {
		return Page[store.Label]{}, err
	}
	return page(rows, pq.Limit,
		func(r store.ListLabelsRow) cursor { return cursor{Rank: r.Rank, Name: r.SortName, ID: r.ID} },
		func(r store.ListLabelsRow) store.Label {
			return store.Label{ID: r.ID, GroupID: r.GroupID, Name: r.Name, Color: r.Color, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
		}), nil
}

// GetLabel returns one label of the group.
func (s *Service) GetLabel(ctx context.Context, sc Scope, id uuid.UUID) (store.Label, error) {
	l, err := s.q.GetLabel(ctx, store.GetLabelParams{ID: id, GroupID: sc.GroupID})
	return l, mapErr(err)
}

// CreateLabel adds a label to the group. An empty color gets the default.
func (s *Service) CreateLabel(ctx context.Context, sc Scope, name, color string) (store.Label, error) {
	if color == "" {
		color = DefaultLabelColor
	}
	l, err := s.q.CreateLabel(ctx, store.CreateLabelParams{GroupID: sc.GroupID, Name: strings.TrimSpace(name), Color: color})
	return l, mapErr(err)
}

// UpdateLabel changes a label's name and color.
func (s *Service) UpdateLabel(ctx context.Context, sc Scope, id uuid.UUID, name, color string) (store.Label, error) {
	if color == "" {
		color = DefaultLabelColor
	}
	l, err := s.q.UpdateLabel(ctx, store.UpdateLabelParams{ID: id, GroupID: sc.GroupID, Name: strings.TrimSpace(name), Color: color})
	return l, mapErr(err)
}

// DeleteLabel removes a label. Foods that had it keep no label.
func (s *Service) DeleteLabel(ctx context.Context, sc Scope, id uuid.UUID) error {
	return deleted(s.q.DeleteLabel(ctx, store.DeleteLabelParams{ID: id, GroupID: sc.GroupID}))
}
