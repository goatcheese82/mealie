package catalog

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/goatcheese82/mealie/server/internal/seed"
	"github.com/goatcheese82/mealie/server/internal/store"
)

// UnitInput is what a caller can set on a unit.
type UnitInput struct {
	Name               string
	PluralName         string
	Description        string
	Abbreviation       string
	PluralAbbreviation string
	UseAbbreviation    bool
	Fraction           bool
	Aliases            []string
	// StandardQuantity and StandardUnit are both set or both nil.
	StandardQuantity *float64
	StandardUnit     *string
}

func (in *UnitInput) clean() {
	in.Name = strings.TrimSpace(in.Name)
	in.PluralName = strings.TrimSpace(in.PluralName)
	in.Abbreviation = strings.TrimSpace(in.Abbreviation)
	in.PluralAbbreviation = strings.TrimSpace(in.PluralAbbreviation)
	in.Aliases = cleanList(in.Aliases)
}

// ListUnits returns a page of the group's units.
func (s *Service) ListUnits(ctx context.Context, sc Scope, pq PageQuery) (Page[store.Unit], error) {
	k, err := pq.keyset()
	if err != nil {
		return Page[store.Unit]{}, err
	}
	rows, err := s.q.ListUnits(ctx, store.ListUnitsParams{
		GroupID: sc.GroupID, Q: k.q, Pattern: k.pattern,
		AfterRank: k.after.Rank, AfterName: k.after.Name, AfterID: k.after.ID, Lim: k.limit,
	})
	if err != nil {
		return Page[store.Unit]{}, err
	}
	return page(rows, pq.Limit,
		func(r store.ListUnitsRow) cursor { return cursor{Rank: r.Rank, Name: r.SortName, ID: r.ID} },
		func(r store.ListUnitsRow) store.Unit {
			return store.Unit{
				ID: r.ID, GroupID: r.GroupID, Name: r.Name, PluralName: r.PluralName, Description: r.Description,
				Abbreviation: r.Abbreviation, PluralAbbreviation: r.PluralAbbreviation,
				UseAbbreviation: r.UseAbbreviation, Fraction: r.Fraction, Aliases: r.Aliases,
				StandardQuantity: r.StandardQuantity, StandardUnit: r.StandardUnit,
				CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
			}
		}), nil
}

// GetUnit returns one unit of the group.
func (s *Service) GetUnit(ctx context.Context, sc Scope, id uuid.UUID) (store.Unit, error) {
	u, err := s.q.GetUnit(ctx, store.GetUnitParams{ID: id, GroupID: sc.GroupID})
	return u, mapErr(err)
}

// CreateUnit adds a unit to the group. When the input has no standard
// measure and a name matches a known unit, the unit gets that standard.
func (s *Service) CreateUnit(ctx context.Context, sc Scope, in UnitInput) (store.Unit, error) {
	in.clean()
	if in.StandardQuantity == nil && in.StandardUnit == nil {
		if std, ok := seed.StandardFor(in.Name, in.PluralName, in.Abbreviation, in.PluralAbbreviation); ok {
			in.StandardQuantity, in.StandardUnit = &std.Quantity, &std.Unit
		}
	}
	u, err := s.q.CreateUnit(ctx, store.CreateUnitParams{
		GroupID: sc.GroupID, Name: in.Name, PluralName: in.PluralName, Description: in.Description,
		Abbreviation: in.Abbreviation, PluralAbbreviation: in.PluralAbbreviation,
		UseAbbreviation: in.UseAbbreviation, Fraction: in.Fraction, Aliases: in.Aliases,
		StandardQuantity: in.StandardQuantity, StandardUnit: in.StandardUnit,
	})
	return u, mapErr(err)
}

// UpdateUnit replaces a unit's fields.
func (s *Service) UpdateUnit(ctx context.Context, sc Scope, id uuid.UUID, in UnitInput) (store.Unit, error) {
	in.clean()
	u, err := s.q.UpdateUnit(ctx, store.UpdateUnitParams{
		ID: id, GroupID: sc.GroupID, Name: in.Name, PluralName: in.PluralName, Description: in.Description,
		Abbreviation: in.Abbreviation, PluralAbbreviation: in.PluralAbbreviation,
		UseAbbreviation: in.UseAbbreviation, Fraction: in.Fraction, Aliases: in.Aliases,
		StandardQuantity: in.StandardQuantity, StandardUnit: in.StandardUnit,
	})
	return u, mapErr(err)
}

// DeleteUnit removes a unit from the group.
func (s *Service) DeleteUnit(ctx context.Context, sc Scope, id uuid.UUID) error {
	return deleted(s.q.DeleteUnit(ctx, store.DeleteUnitParams{ID: id, GroupID: sc.GroupID}))
}

// SeedUnits adds the starter units of a locale. It skips names the group
// already has and returns how many it added.
func (s *Service) SeedUnits(ctx context.Context, sc Scope, locale string) (int64, error) {
	if !seed.HasLocale(locale) {
		return 0, ErrBadLocale
	}
	units, err := seed.Units(locale)
	if err != nil {
		return 0, err
	}
	rows, err := json.Marshal(units)
	if err != nil {
		return 0, err
	}
	return s.q.SeedUnits(ctx, store.SeedUnitsParams{GroupID: sc.GroupID, Rows: rows})
}
