package ingredient

import (
	"context"
	"strings"

	"github.com/goatcheese82/mealie/server/internal/catalog"
	"github.com/goatcheese82/mealie/server/internal/ingredient/nlp"
)

// Confidence is how sure the NLP reader is of each part of a line, from 0
// to 1.
type Confidence struct {
	Average  float64
	Quantity float64
	Unit     float64
	Food     float64
	Note     float64
}

// nlpPart is an ingredient that the NLP reader found in a line: the main
// one, or an alternative such as the broth in "1 cup stock or broth".
type nlpPart struct {
	quantity       float64
	quantityConf   float64
	unit, unitText string
	unitConf       float64
	food           string
	foodConf       float64
	extraAmounts   []*nlp.Amount
	amountText     string
}

func (p nlpPart) avgConf() float64 {
	return (p.quantityConf + p.unitConf + p.foodConf) / 3
}

// customUnits are the group's units as the NLP reader takes them, built
// as Mealie builds them: plural name to name, plural abbreviation to
// abbreviation.
func (x *Index) customUnits() []nlp.CustomUnit {
	var out []nlp.CustomUnit
	for _, u := range x.unitList {
		if u.Name != "" {
			plural := u.PluralName
			if plural == "" {
				plural = u.Name
			}
			out = append(out, nlp.CustomUnit{Plural: plural, Singular: u.Name})
		}
		if u.Abbreviation != "" {
			plural := u.PluralAbbreviation
			if plural == "" {
				plural = u.Abbreviation
			}
			out = append(out, nlp.CustomUnit{Plural: plural, Singular: u.Abbreviation})
		}
	}
	return out
}

// amountQuantity is the number of an amount: the smaller end of a range,
// or the number that starts a quantity written as text.
func amountQuantity(a *nlp.Amount) (float64, float64) {
	if a.Quantity.Rat != nil {
		f, _ := a.Quantity.Rat.Float64()
		return f, a.Confidence
	}
	v, _, _, ok := quantity(a.Quantity.Text)
	if !ok {
		return 0, a.Confidence
	}
	return v, a.Confidence
}

func amountUnit(a *nlp.Amount) (name, text string) {
	if a.Unit == "" {
		return "", ""
	}
	if a.UnitKnown {
		return strings.ReplaceAll(a.Unit, "_", " "), a.UnitText
	}
	return a.Unit, a.UnitText
}

// ResolveNLP reads a line with the NLP reader, as Mealie's "nlp" parser
// does, and finds its unit and its food in the group.
func (x *Index) ResolveNLP(p *nlp.Parser, input string) (Line, error) {
	parsed, err := p.Parse(input, nlp.Options{CustomUnits: x.customUnits()})
	if err != nil {
		return Line{}, err
	}
	var parts []nlpPart
	n := max(len(parsed.Amount), len(parsed.Name))
	for i := 0; i < n; i++ {
		var item *nlp.AmountItem
		if i < len(parsed.Amount) {
			item = &parsed.Amount[i]
		}
		hasName := i < len(parsed.Name)
		if item != nil && !hasName && len(parts) > 0 {
			// An amount with no name is another measure of the main
			// ingredient, as the "(42g)" in "3 tablespoons (42g) water".
			if item.Composite != nil {
				parts[0].extraAmounts = append(parts[0].extraAmounts, item.Composite.Amounts...)
			} else {
				parts[0].extraAmounts = append(parts[0].extraAmounts, item.Amount)
			}
			continue
		}
		var part nlpPart
		if item != nil {
			a := item.Amount
			if item.Composite != nil {
				part.extraAmounts = append(part.extraAmounts, item.Composite.Amounts[1:]...)
				a = item.Composite.Amounts[0]
			}
			part.quantity, part.quantityConf = amountQuantity(a)
			part.unit, part.unitText = amountUnit(a)
			part.unitConf = a.Confidence
			part.amountText = a.Text
		}
		if hasName {
			part.food = parsed.Name[i].Text
			part.foodConf = parsed.Name[i].Confidence
		}
		parts = append(parts, part)
	}
	var extra []*nlp.Amount
	if len(parts) > 0 {
		extra = parts[0].extraAmounts
	}
	note, noteConf := nlpNote(parsed, extra)
	if len(parts) == 0 {
		parts = append(parts, nlpPart{})
	}
	primary := parts[0]
	var confs []float64
	if primary.quantity != 0 {
		confs = append(confs, primary.quantityConf)
	}
	if primary.unit != "" {
		confs = append(confs, primary.unitConf)
	}
	if primary.food != "" {
		confs = append(confs, primary.foodConf)
	}
	if note != "" {
		confs = append(confs, noteConf)
	}
	for _, p := range parts[1:] {
		confs = append(confs, p.avgConf())
	}
	conf := &Confidence{Quantity: primary.quantityConf, Unit: primary.unitConf, Food: primary.foodConf, Note: noteConf}
	if len(confs) > 0 {
		sum := 0.0
		for _, c := range confs {
			sum += c
		}
		conf.Average = sum / float64(len(confs))
	}
	var qty *float64
	if primary.quantity != 0 {
		q := primary.quantity
		qty = &q
	}
	line := x.ResolveParts(input, Parsed{Quantity: qty, Unit: primary.unit, UnitText: primary.unitText, Food: primary.food, Note: note})
	line.Confidence = conf
	line.Substitutions = x.alternatives(parts[1:])
	return line, nil
}

// nlpNote is Mealie's note: the size, the preparation, the comment and
// the purpose, after the other measures of the main ingredient.
func nlpNote(p *nlp.Parsed, extra []*nlp.Amount) (string, float64) {
	var parts []string
	var confs []float64
	for _, t := range []*nlp.Text{p.Size, p.Preparation, p.Comment, p.Purpose} {
		if t != nil {
			parts = append(parts, t.Text)
			confs = append(confs, t.Confidence)
		}
	}
	for _, a := range extra {
		confs = append(confs, a.Confidence)
	}
	conf := 0.0
	if len(confs) > 0 {
		for _, c := range confs {
			conf += c
		}
		conf /= float64(len(confs))
	}
	note := strings.Join(parts, ", ")
	note = strings.NewReplacer("(", "", ")", "").Replace(note)
	if len(extra) > 0 {
		texts := make([]string, len(extra))
		for i, a := range extra {
			texts[i] = a.Text
		}
		lead := "(" + strings.Join(texts, ", ") + ")"
		if note == "" {
			note = lead
		} else {
			note = lead + " " + note
		}
	}
	return note, conf
}

// alternatives turns the other ingredients of a line, as the broth in
// "stock or broth", into substitutions. An alternative with only a name
// that is a food of the group becomes that food; any other becomes a note.
func (x *Index) alternatives(parts []nlpPart) []catalog.Substitution {
	out := []catalog.Substitution{}
	for _, p := range parts {
		if p.food != "" && p.quantity == 0 && p.unit == "" && len(p.extraAmounts) == 0 {
			if f, _ := x.findFood(p.food); f != nil {
				id := f.ID
				out = append(out, catalog.Substitution{FoodID: &id, FoodName: f.Name, FoodPluralName: f.PluralName})
				continue
			}
		}
		var words []string
		for _, w := range []string{p.amountText, p.food} {
			if w != "" {
				words = append(words, w)
			}
		}
		for _, a := range p.extraAmounts {
			words = append(words, "and "+a.Text)
		}
		if text := strings.Join(words, " "); text != "" {
			out = append(out, catalog.Substitution{Note: text})
		}
	}
	return out
}

// ParseNLP reads each line with the NLP reader and finds its unit and its
// food in the group.
func (s *Service) ParseNLP(ctx context.Context, sc catalog.Scope, lines []string) ([]Line, error) {
	p, err := nlp.Load()
	if err != nil {
		return nil, err
	}
	index, err := s.Index(ctx, sc.GroupID)
	if err != nil {
		return nil, err
	}
	out := make([]Line, len(lines))
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			out[i] = Line{Input: line}
			continue
		}
		if out[i], err = index.ResolveNLP(p, line); err != nil {
			// The library fails on a few odd lines; the rules read them.
			out[i] = index.Resolve(line)
		}
	}
	return out, s.addSubstitutions(ctx, out)
}
