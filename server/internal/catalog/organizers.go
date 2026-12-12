package catalog

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/slug"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// Kind is a type of organizer.
type Kind string

// The organizer kinds.
const (
	Tags       Kind = "tag"
	Categories Kind = "category"
	Tools      Kind = "tool"
)

// Organizer is a tag, category or tool. Its fields match the store rows.
type Organizer struct {
	ID        uuid.UUID
	GroupID   uuid.UUID
	Name      string
	Slug      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Tool is a tool and whether the caller's household has it.
type Tool struct {
	Organizer
	OnHand bool
}

// ListOrganizers returns a page of tags or categories.
func (s *Service) ListOrganizers(ctx context.Context, kind Kind, sc Scope, pq PageQuery) (Page[Organizer], error) {
	k, err := pq.keyset()
	if err != nil {
		return Page[Organizer]{}, err
	}
	args := store.ListTagsParams{
		GroupID: sc.GroupID, Q: k.q, Pattern: k.pattern,
		AfterRank: k.after.Rank, AfterName: k.after.Name, AfterID: k.after.ID, Lim: k.limit,
	}
	var rows []store.ListTagsRow
	switch kind {
	case Tags:
		rows, err = s.q.ListTags(ctx, args)
	case Categories:
		var cats []store.ListCategoriesRow
		cats, err = s.q.ListCategories(ctx, store.ListCategoriesParams(args))
		for _, c := range cats {
			rows = append(rows, store.ListTagsRow(c))
		}
	default:
		return Page[Organizer]{}, fmt.Errorf("catalog: list %q is not supported", kind)
	}
	if err != nil {
		return Page[Organizer]{}, err
	}
	return page(rows, pq.Limit,
		func(r store.ListTagsRow) cursor { return cursor{Rank: r.Rank, Name: r.SortName, ID: r.ID} },
		func(r store.ListTagsRow) Organizer {
			return Organizer{ID: r.ID, GroupID: r.GroupID, Name: r.Name, Slug: r.Slug, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
		}), nil
}

// GetOrganizer returns one tag, category or tool of the group.
func (s *Service) GetOrganizer(ctx context.Context, kind Kind, sc Scope, id uuid.UUID) (Organizer, error) {
	switch kind {
	case Tags:
		t, err := s.q.GetTag(ctx, store.GetTagParams{ID: id, GroupID: sc.GroupID})
		return Organizer(t), mapErr(err)
	case Categories:
		c, err := s.q.GetCategory(ctx, store.GetCategoryParams{ID: id, GroupID: sc.GroupID})
		return Organizer(c), mapErr(err)
	case Tools:
		t, err := s.GetTool(ctx, sc, id)
		return t.Organizer, err
	}
	return Organizer{}, fmt.Errorf("catalog: unknown kind %q", kind)
}

// CreateOrganizer adds a tag, category or tool to the group.
func (s *Service) CreateOrganizer(ctx context.Context, kind Kind, sc Scope, name string) (Organizer, error) {
	name = strings.TrimSpace(name)
	args := store.CreateTagParams{GroupID: sc.GroupID, Name: name, Slug: slug.Make(name, string(kind))}
	switch kind {
	case Tags:
		t, err := s.q.CreateTag(ctx, args)
		return Organizer(t), mapErr(err)
	case Categories:
		c, err := s.q.CreateCategory(ctx, store.CreateCategoryParams(args))
		return Organizer(c), mapErr(err)
	case Tools:
		t, err := s.q.CreateTool(ctx, store.CreateToolParams(args))
		return Organizer(t), mapErr(err)
	}
	return Organizer{}, fmt.Errorf("catalog: unknown kind %q", kind)
}

// UpdateOrganizer renames a tag, category or tool. The slug follows the name.
func (s *Service) UpdateOrganizer(ctx context.Context, kind Kind, sc Scope, id uuid.UUID, name string) (Organizer, error) {
	name = strings.TrimSpace(name)
	args := store.UpdateTagParams{ID: id, GroupID: sc.GroupID, Name: name, Slug: slug.Make(name, string(kind))}
	switch kind {
	case Tags:
		t, err := s.q.UpdateTag(ctx, args)
		return Organizer(t), mapErr(err)
	case Categories:
		c, err := s.q.UpdateCategory(ctx, store.UpdateCategoryParams(args))
		return Organizer(c), mapErr(err)
	case Tools:
		t, err := s.q.UpdateTool(ctx, store.UpdateToolParams(args))
		return Organizer(t), mapErr(err)
	}
	return Organizer{}, fmt.Errorf("catalog: unknown kind %q", kind)
}

// DeleteOrganizer removes a tag, category or tool from the group.
func (s *Service) DeleteOrganizer(ctx context.Context, kind Kind, sc Scope, id uuid.UUID) error {
	switch kind {
	case Tags:
		return deleted(s.q.DeleteTag(ctx, store.DeleteTagParams{ID: id, GroupID: sc.GroupID}))
	case Categories:
		return deleted(s.q.DeleteCategory(ctx, store.DeleteCategoryParams{ID: id, GroupID: sc.GroupID}))
	case Tools:
		return deleted(s.q.DeleteTool(ctx, store.DeleteToolParams{ID: id, GroupID: sc.GroupID}))
	}
	return fmt.Errorf("catalog: unknown kind %q", kind)
}

// ListTools returns a page of tools with the household's on-hand flag.
func (s *Service) ListTools(ctx context.Context, sc Scope, pq PageQuery) (Page[Tool], error) {
	k, err := pq.keyset()
	if err != nil {
		return Page[Tool]{}, err
	}
	rows, err := s.q.ListTools(ctx, store.ListToolsParams{
		GroupID: sc.GroupID, HouseholdID: sc.HouseholdID, Q: k.q, Pattern: k.pattern,
		AfterRank: k.after.Rank, AfterName: k.after.Name, AfterID: k.after.ID, Lim: k.limit,
	})
	if err != nil {
		return Page[Tool]{}, err
	}
	return page(rows, pq.Limit,
		func(r store.ListToolsRow) cursor { return cursor{Rank: r.Rank, Name: r.SortName, ID: r.ID} },
		func(r store.ListToolsRow) Tool {
			return Tool{
				Organizer: Organizer{ID: r.ID, GroupID: r.GroupID, Name: r.Name, Slug: r.Slug, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt},
				OnHand:    r.OnHand,
			}
		}), nil
}

// GetTool returns one tool with the household's on-hand flag.
func (s *Service) GetTool(ctx context.Context, sc Scope, id uuid.UUID) (Tool, error) {
	row, err := s.q.GetTool(ctx, store.GetToolParams{ID: id, GroupID: sc.GroupID, HouseholdID: sc.HouseholdID})
	if err != nil {
		return Tool{}, mapErr(err)
	}
	return Tool{Organizer: Organizer(row.Tool), OnHand: row.OnHand}, nil
}

// SetToolOnHand records whether the caller's household has the tool.
func (s *Service) SetToolOnHand(ctx context.Context, sc Scope, id uuid.UUID, onHand bool) (Tool, error) {
	if _, err := s.GetTool(ctx, sc, id); err != nil {
		return Tool{}, err
	}
	var err error
	if onHand {
		err = s.q.SetToolOnHand(ctx, store.SetToolOnHandParams{HouseholdID: sc.HouseholdID, ToolID: id, GroupID: sc.GroupID})
	} else {
		err = s.q.UnsetToolOnHand(ctx, store.UnsetToolOnHandParams{HouseholdID: sc.HouseholdID, ToolID: id})
	}
	if err != nil {
		return Tool{}, mapErr(err)
	}
	return s.GetTool(ctx, sc, id)
}
