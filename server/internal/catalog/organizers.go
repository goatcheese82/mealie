package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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

// Organizer is a tag, category or tool.
type Organizer struct {
	ID        uuid.UUID
	GroupID   uuid.UUID
	Name      string
	Slug      string
	CreatedAt time.Time
	UpdatedAt time.Time
	// RecipeCount is the number of recipes in the group that use it.
	RecipeCount int64
}

// organizerRow has the fields of the store rows for tags, categories and tools.
type organizerRow struct {
	ID        uuid.UUID
	GroupID   uuid.UUID
	Name      string
	Slug      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (r organizerRow) organizer(recipes int64) Organizer {
	return Organizer{
		ID: r.ID, GroupID: r.GroupID, Name: r.Name, Slug: r.Slug,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, RecipeCount: recipes,
	}
}

// counted adds the recipe count to a row that a query returned.
func (s *Service) counted(ctx context.Context, kind Kind, row organizerRow, err error) (Organizer, error) {
	if err != nil {
		return Organizer{}, mapErr(err)
	}
	var n int64
	switch kind {
	case Tags:
		n, err = s.q.CountTagRecipes(ctx, row.ID)
	case Categories:
		n, err = s.q.CountCategoryRecipes(ctx, row.ID)
	case Tools:
		n, err = s.q.CountToolRecipes(ctx, row.ID)
	}
	return row.organizer(n), err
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
			return Organizer{
				ID: r.ID, GroupID: r.GroupID, Name: r.Name, Slug: r.Slug,
				CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, RecipeCount: r.RecipeCount,
			}
		}), nil
}

// GetOrganizer returns one tag, category or tool of the group.
func (s *Service) GetOrganizer(ctx context.Context, kind Kind, sc Scope, id uuid.UUID) (Organizer, error) {
	switch kind {
	case Tags:
		t, err := s.q.GetTag(ctx, store.GetTagParams{ID: id, GroupID: sc.GroupID})
		return s.counted(ctx, kind, organizerRow(t), err)
	case Categories:
		c, err := s.q.GetCategory(ctx, store.GetCategoryParams{ID: id, GroupID: sc.GroupID})
		return s.counted(ctx, kind, organizerRow(c), err)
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
		return organizerRow(t).organizer(0), mapErr(err)
	case Categories:
		c, err := s.q.CreateCategory(ctx, store.CreateCategoryParams(args))
		return organizerRow(c).organizer(0), mapErr(err)
	case Tools:
		t, err := s.q.CreateTool(ctx, store.CreateToolParams(args))
		return organizerRow(t).organizer(0), mapErr(err)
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
		return s.counted(ctx, kind, organizerRow(t), err)
	case Categories:
		c, err := s.q.UpdateCategory(ctx, store.UpdateCategoryParams(args))
		return s.counted(ctx, kind, organizerRow(c), err)
	case Tools:
		t, err := s.q.UpdateTool(ctx, store.UpdateToolParams(args))
		return s.counted(ctx, kind, organizerRow(t), err)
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
				Organizer: Organizer{
					ID: r.ID, GroupID: r.GroupID, Name: r.Name, Slug: r.Slug,
					CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, RecipeCount: r.RecipeCount,
				},
				OnHand: r.OnHand,
			}
		}), nil
}

// GetTool returns one tool with the household's on-hand flag.
func (s *Service) GetTool(ctx context.Context, sc Scope, id uuid.UUID) (Tool, error) {
	row, err := s.q.GetTool(ctx, store.GetToolParams{ID: id, GroupID: sc.GroupID, HouseholdID: sc.HouseholdID})
	if err != nil {
		return Tool{}, mapErr(err)
	}
	o, err := s.counted(ctx, Tools, organizerRow(row.Tool), nil)
	return Tool{Organizer: o, OnHand: row.OnHand}, err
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

// organizerTables names the table of each kind. The names are fixed text,
// so they are safe to put into SQL.
var organizerTables = map[Kind]string{Tags: "tags", Categories: "categories", Tools: "tools"}

// MaxOrganizerName is the longest name of a tag, category or tool.
const MaxOrganizerName = 128

// EnsureOrganizers returns the ids of the tags, categories or tools with
// these names, in the order of the names. With create, a name that the
// group does not have becomes a new one. Without it, the name is skipped.
//
// Two names are the same when they give the same slug, so "Quick Dinner"
// finds "quick dinner". A name without a letter or a digit that a slug
// can hold is skipped, because it cannot be told apart from other such names.
func (s *Service) EnsureOrganizers(ctx context.Context, kind Kind, sc Scope, names []string, create bool) ([]uuid.UUID, error) {
	table, ok := organizerTables[kind]
	if !ok {
		return nil, fmt.Errorf("catalog: unknown kind %q", kind)
	}
	type row struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	const none = "-"
	rows, slugs, seen := []row{}, []string{}, map[string]bool{}
	for _, name := range names {
		name = strings.Join(strings.Fields(name), " ")
		if name == "" || len(name) > MaxOrganizerName {
			continue
		}
		sl := slug.Make(name, none)
		if sl == none || seen[sl] {
			continue
		}
		seen[sl] = true
		rows, slugs = append(rows, row{Name: name, Slug: sl}), append(slugs, sl)
	}
	if len(rows) == 0 {
		return []uuid.UUID{}, nil
	}
	if create {
		doc, err := json.Marshal(rows)
		if err != nil {
			return nil, err
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO `+table+` (group_id, name, slug)
			SELECT $1, n.name, n.slug FROM jsonb_to_recordset($2::jsonb) AS n(name text, slug text)
			ON CONFLICT (group_id, slug) DO NOTHING`, sc.GroupID, doc); err != nil {
			return nil, err
		}
	}
	found, err := s.pool.Query(ctx, `SELECT id, slug FROM `+table+` WHERE group_id = $1 AND slug = ANY($2::text[])`, sc.GroupID, slugs)
	if err != nil {
		return nil, err
	}
	bySlug := map[string]uuid.UUID{}
	var id uuid.UUID
	var sl string
	if _, err := pgx.ForEachRow(found, []any{&id, &sl}, func() error {
		bySlug[sl] = id
		return nil
	}); err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(slugs))
	for _, sl := range slugs {
		if id, ok := bySlug[sl]; ok {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
