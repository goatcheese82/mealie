package shopping

import (
	"slices"
	"strings"

	"github.com/google/uuid"
)

// noteSeparator is between the notes of items that became one item.
const noteSeparator = " | "

// Part is the part of an item that comes from a recipe.
type Part struct {
	RecipeID uuid.UUID
	// Quantity is for one batch of the recipe, in the unit of the item.
	Quantity float64
	// Scale is how many batches of the recipe are on the list.
	Scale float64
	// Note is the note of the line in the recipe.
	Note string
}

// line is an item while a change works on the list.
type line struct {
	ID       uuid.UUID
	Position int32
	Checked  bool
	Quantity float64
	UnitID   *uuid.UUID
	FoodID   *uuid.UUID
	LabelID  *uuid.UUID
	Note     string
	Parts    []Part

	// dirty is true when the row must be written, and parts when its parts must be.
	dirty, parts bool
	// gone is true when the row must be deleted. fresh is true for a row
	// that is not in the database yet.
	gone, fresh bool
}

// sheet is the items of one list while a change works on them.
type sheet struct {
	lines []*line
	// measures has the units of the group that have a standard measure.
	measures map[uuid.UUID]Measure
	// newID makes the id of a new item.
	newID func() uuid.UUID
}

func equalID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// factors says how to bring two units together. ok is false when the
// units are different and cannot convert. sizeA and sizeB are 1 for the
// same unit.
func (s *sheet) factors(a, b *uuid.UUID) (sizeA, sizeB float64, ok bool) {
	if equalID(a, b) {
		return 1, 1, true
	}
	if a == nil || b == nil {
		return 0, 0, false
	}
	ma, okA := s.measures[*a]
	mb, okB := s.measures[*b]
	if !okA || !okB {
		return 0, 0, false
	}
	return sizes(ma, mb)
}

// canMerge reports whether two items can become one item: the two are
// not checked, are the same food (or have the same note when they have no
// food), and have the same unit or units that convert.
func (s *sheet) canMerge(a, b *line) bool {
	if a.Checked || b.Checked || a.gone || b.gone || !equalID(a.FoodID, b.FoodID) {
		return false
	}
	if a.FoodID == nil && !strings.EqualFold(strings.TrimSpace(a.Note), strings.TrimSpace(b.Note)) {
		return false
	}
	_, _, ok := s.factors(a.UnitID, b.UnitID)
	return ok
}

// joinNotes gives the notes of the two, each one time.
func joinNotes(to, from string) string {
	parts := []string{}
	for _, p := range append(strings.Split(to, noteSeparator), strings.Split(from, noteSeparator)...) {
		p = strings.TrimSpace(p)
		if p == "" || slices.ContainsFunc(parts, func(have string) bool { return strings.EqualFold(have, p) }) {
			continue
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, noteSeparator)
}

// mode says what two parts of the same recipe are when their items merge.
type mode int

const (
	// guess is for items that are on the list already. Parts with the same
	// quantity are the same line of the recipe, put on the list two times.
	guess mode = iota
	// moreBatches is for a recipe that a person puts on the list now: its
	// batches add to the batches that the list has of the recipe.
	moreBatches
	// sameBatch is for two lines of one batch of a recipe: the quantities add.
	sameBatch
)

// merge puts from into to. The caller makes sure that canMerge is true.
func (s *sheet) merge(to, from *line, how mode) {
	sizeTo, sizeFrom, _ := s.factors(to.UnitID, from.UnitID)
	total := to.Quantity*sizeTo + from.Quantity*sizeFrom
	// The result is in the larger unit, or in the smaller one when that
	// gives less than 1 of the larger unit. The unit of to wins a tie.
	larger, smaller, largerID, smallerID := sizeTo, sizeFrom, to.UnitID, from.UnitID
	if sizeFrom > sizeTo {
		larger, smaller, largerID, smallerID = sizeFrom, sizeTo, from.UnitID, to.UnitID
	}
	size, unit := larger, largerID
	if total > 0 && total/larger < 1 {
		size, unit = smaller, smallerID
	}

	parts := make([]Part, 0, len(to.Parts)+len(from.Parts))
	for _, p := range to.Parts {
		p.Quantity = round(p.Quantity * sizeTo / size)
		parts = append(parts, p)
	}
	for _, p := range from.Parts {
		p.Quantity = round(p.Quantity * sizeFrom / size)
		i := slices.IndexFunc(parts, func(have Part) bool { return have.RecipeID == p.RecipeID })
		if i < 0 {
			parts = append(parts, p)
			continue
		}
		have := &parts[i]
		amount := have.Quantity*have.Scale + p.Quantity*p.Scale
		if how == moreBatches || (how == guess && same(have.Quantity, p.Quantity)) {
			// The same line of the recipe a second time: more batches.
			have.Scale = round(have.Scale + p.Scale)
		} else {
			// Two lines of the recipe: the same batches, more for each batch.
			have.Scale = max(have.Scale, p.Scale)
		}
		have.Quantity = round(amount / have.Scale)
		have.Note = joinNotes(have.Note, p.Note)
	}

	to.Quantity = round(total / size)
	to.UnitID = unit
	to.Note = joinNotes(to.Note, from.Note)
	if to.LabelID == nil {
		to.LabelID = from.LabelID
	}
	to.Parts = parts
	to.dirty, to.parts = true, true
	from.gone = true
}

func (s *sheet) nextPosition() int32 {
	next := int32(0)
	for _, l := range s.lines {
		if !l.gone && l.Position >= next {
			next = l.Position + 1
		}
	}
	return next
}

// add puts a new item on the list: into an item that it can merge with,
// or at the end. It returns the item that has it now.
func (s *sheet) add(in line, how mode) *line {
	in.Checked, in.gone = false, false
	for _, have := range s.lines {
		if s.canMerge(have, &in) {
			s.merge(have, &in, how)
			return have
		}
	}
	in.ID = s.newID()
	in.Position = s.nextPosition()
	in.fresh, in.dirty, in.parts = true, true, len(in.Parts) > 0
	s.lines = append(s.lines, &in)
	return &in
}

// settle merges an item that changed into the first other item that it
// can merge with. It returns the item that has it now.
func (s *sheet) settle(l *line) *line {
	for _, have := range s.lines {
		if have != l && s.canMerge(have, l) {
			s.merge(have, l, guess)
			return have
		}
	}
	return l
}

// setUnit changes the unit of an item. The parts from recipes follow when
// the units convert.
func (s *sheet) setUnit(l *line, unit *uuid.UUID) {
	if equalID(l.UnitID, unit) {
		return
	}
	if sizeOld, sizeNew, ok := s.factors(l.UnitID, unit); ok {
		for i := range l.Parts {
			l.Parts[i].Quantity = round(l.Parts[i].Quantity * sizeOld / sizeNew)
		}
		l.parts = l.parts || len(l.Parts) > 0
	}
	l.UnitID = unit
	l.dirty = true
}

// removeRecipe takes batches of a recipe off the list. With batches of 0
// or less it takes all of them. Checked items stay as they are: a person
// has them already.
func (s *sheet) removeRecipe(recipeID uuid.UUID, batches float64) {
	for _, l := range s.lines {
		if l.Checked || l.gone {
			continue
		}
		i := slices.IndexFunc(l.Parts, func(p Part) bool { return p.RecipeID == recipeID })
		if i < 0 {
			continue
		}
		part := &l.Parts[i]
		take := part.Scale
		if batches > 0 && batches < take {
			take = batches
		}
		l.Quantity = round(max(0, l.Quantity-take*part.Quantity))
		part.Scale = round(part.Scale - take)
		if part.Scale <= tiny {
			l.Parts = slices.Delete(l.Parts, i, i+1)
		}
		l.dirty, l.parts = true, true
		// An item that only the recipe put on the list goes with it.
		if len(l.Parts) == 0 && l.Quantity <= tiny {
			l.gone = true
		}
	}
}

// recipes gives the batches of each recipe that the list has: the most
// batches that an item that is not checked has of it. A recipe that only
// checked items have is in the answer with 0.
func (s *sheet) recipes() map[uuid.UUID]float64 {
	out := map[uuid.UUID]float64{}
	for _, l := range s.lines {
		if l.gone {
			continue
		}
		for _, p := range l.Parts {
			scale := p.Scale
			if l.Checked {
				scale = 0
			}
			out[p.RecipeID] = max(out[p.RecipeID], scale)
		}
	}
	return out
}

// reorder gives the items of ids the places that they have now, in the
// order of ids. An id that the list does not have is ignored: another
// person removed the item.
func (s *sheet) reorder(ids []uuid.UUID) {
	var moved []*line
	for _, id := range ids {
		i := slices.IndexFunc(s.lines, func(l *line) bool { return l.ID == id && !l.gone })
		if i >= 0 {
			moved = append(moved, s.lines[i])
		}
	}
	places := make([]int32, len(moved))
	for i, l := range moved {
		places[i] = l.Position
	}
	slices.Sort(places)
	// Items can have the same position after an import: make each place one of a kind.
	for i := 1; i < len(places); i++ {
		if places[i] <= places[i-1] {
			places[i] = places[i-1] + 1
		}
	}
	for i, l := range moved {
		if l.Position != places[i] {
			l.Position = places[i]
			l.dirty = true
		}
	}
}
