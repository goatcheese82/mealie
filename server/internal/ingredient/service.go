package ingredient

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/recipes"
	"github.com/goatcheese82/mealie/server/internal/store"
)

const (
	// MaxLines is the largest number of lines in one request.
	MaxLines = 500
	// MaxLineLength is the largest number of bytes in one line.
	MaxLineLength = 2048
)

// Service reads ingredient lines for a group.
type Service struct {
	q *store.Queries
}

// NewService returns a Service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{q: store.New(pool)}
}

// Index loads the units and the foods of the group.
func (s *Service) Index(ctx context.Context, groupID uuid.UUID) (*Index, error) {
	unitRows, err := s.q.ListParserUnits(ctx, groupID)
	if err != nil {
		return nil, err
	}
	foodRows, err := s.q.ListParserFoods(ctx, groupID)
	if err != nil {
		return nil, err
	}
	units := make([]UnitEntry, len(unitRows))
	for i, r := range unitRows {
		units[i] = UnitEntry{Aliases: r.Aliases, Unit: recipes.Unit{
			ID: r.ID, Name: r.Name, PluralName: r.PluralName, Abbreviation: r.Abbreviation,
			PluralAbbreviation: r.PluralAbbreviation, UseAbbreviation: r.UseAbbreviation, Fraction: r.Fraction,
		}}
	}
	foods := make([]FoodEntry, len(foodRows))
	for i, r := range foodRows {
		foods[i] = FoodEntry{Aliases: r.Aliases, Food: recipes.Food{
			ID: r.ID, Name: r.Name, PluralName: r.PluralName, LabelID: r.LabelID,
		}}
	}
	return NewIndex(units, foods), nil
}

// Parse reads each line and finds its unit and its food in the group. The
// answer has one item for each line, in the same order.
func (s *Service) Parse(ctx context.Context, sc catalog.Scope, lines []string) ([]Line, error) {
	return s.resolve(ctx, sc, lines, nil)
}

// ParseParts finds the unit and the food of each line in the group, for
// lines that something other than the rules read into their parts.
// parts has one item for each line.
func (s *Service) ParseParts(ctx context.Context, sc catalog.Scope, lines []string, parts []Parsed) ([]Line, error) {
	if len(parts) != len(lines) {
		return nil, fmt.Errorf("ingredient: %d parts for %d lines", len(parts), len(lines))
	}
	return s.resolve(ctx, sc, lines, parts)
}

func (s *Service) resolve(ctx context.Context, sc catalog.Scope, lines []string, parts []Parsed) ([]Line, error) {
	index, err := s.Index(ctx, sc.GroupID)
	if err != nil {
		return nil, err
	}
	out := make([]Line, len(lines))
	for i, line := range lines {
		if parts != nil {
			out[i] = index.ResolveParts(line, parts[i])
		} else {
			out[i] = index.Resolve(line)
		}
	}
	return out, s.addSubstitutions(ctx, out)
}

// addSubstitutions gives each food in the answer its substitutions, as it
// has in a recipe.
func (s *Service) addSubstitutions(ctx context.Context, out []Line) error {
	var foodIDs []uuid.UUID
	seen := map[uuid.UUID]bool{}
	for i := range out {
		if f := out[i].Food; f != nil && !seen[f.ID] {
			seen[f.ID] = true
			foodIDs = append(foodIDs, f.ID)
		}
	}
	subs, err := catalog.FoodSubstitutions(ctx, s.q, foodIDs)
	if err != nil {
		return err
	}
	for i := range out {
		if f := out[i].Food; f != nil {
			f.Substitutions = subs[f.ID]
		}
	}
	return nil
}
