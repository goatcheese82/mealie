package nlp

import (
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
)

// Quantity is an amount's quantity: a number, or text where the parser
// could not read one.
type Quantity struct {
	// Rat is the number. It is nil when the quantity is text.
	Rat *big.Rat
	// Text is the quantity as text, when Rat is nil.
	Text string
}

// String writes the quantity as Python writes a Fraction, or the text.
func (q Quantity) String() string {
	if q.Rat != nil {
		return q.Rat.RatString()
	}
	return q.Text
}

func (q Quantity) isOne() bool {
	return q.Rat != nil && q.Rat.Cmp(big.NewRat(1, 1)) == 0
}

func (q Quantity) isEmptyText() bool {
	return q.Rat == nil && q.Text == ""
}

func (q Quantity) equal(o Quantity) bool {
	if (q.Rat == nil) != (o.Rat == nil) {
		return false
	}
	if q.Rat != nil {
		return q.Rat.Cmp(o.Rat) == 0
	}
	return q.Text == o.Text
}

// Amount is one quantity and unit that the parser found.
type Amount struct {
	Quantity    Quantity
	QuantityMax Quantity
	// Unit is the unit's name: the name pint gives a unit it knows, such
	// as "tablespoon" for "Tbsp", or else the unit as the sentence writes it.
	Unit string
	// UnitKnown is true when Unit is a unit pint knows.
	UnitKnown bool
	// UnitText is the unit as the sentence writes it, in the plural
	// when the quantity is not one.
	UnitText      string
	Text          string
	Confidence    float64
	StartingIndex int

	Approximate        bool
	Singular           bool
	Range              bool
	Multiplier         bool
	PreparedIngredient bool
}

// CompositeAmount is two amounts that make one, as "1 lb 2 oz".
type CompositeAmount struct {
	Amounts       []*Amount
	Join          string
	Subtractive   bool
	Text          string
	Confidence    float64
	StartingIndex int
}

// AmountItem is an Amount or a CompositeAmount.
type AmountItem struct {
	Amount    *Amount
	Composite *CompositeAmount
}

func (a AmountItem) startingIndex() int {
	if a.Composite != nil {
		return a.Composite.StartingIndex
	}
	return a.Amount.StartingIndex
}

func newComposite(amounts []*Amount, join string, subtractive bool) *CompositeAmount {
	c := &CompositeAmount{Amounts: amounts, Join: join, Subtractive: subtractive}
	texts := make([]string, len(amounts))
	confs := make([]float64, len(amounts))
	c.StartingIndex = amounts[0].StartingIndex
	for i, a := range amounts {
		texts[i] = a.Text
		confs[i] = a.Confidence
		c.StartingIndex = min(c.StartingIndex, a.StartingIndex)
	}
	if join == "" {
		c.Text = strings.Join(texts, " ")
	} else {
		c.Text = strings.Join(texts, join)
	}
	c.Confidence = pyRound6(statisticsMean(confs))
	return c
}

// statisticsMean is Python's statistics.mean, which adds exactly.
func statisticsMean(xs []float64) float64 {
	sum := new(big.Rat)
	for _, x := range xs {
		sum.Add(sum, new(big.Rat).SetFloat64(x))
	}
	sum.Quo(sum, big.NewRat(int64(len(xs)), 1))
	f, _ := sum.Float64()
	return f
}

// toFrac is the parser's to_frac.
func toFrac(tok string) (*big.Rat, error) {
	if isFraction(tok) {
		total := new(big.Rat)
		for _, part := range strings.Split(tok, "#") {
			if part == "" {
				continue
			}
			r, ok := pyFraction(strings.ReplaceAll(part, "$", "/"))
			if !ok {
				return nil, fmt.Errorf("invalid fraction %q", part)
			}
			total.Add(total, r)
		}
		return total, nil
	}
	r, ok := pyFraction(tok)
	if !ok {
		return nil, fmt.Errorf("invalid literal for Fraction: %q", tok)
	}
	return r, nil
}

var intermediateFracUnicode = map[string]string{
	"#1$8": "⅛", "#3$8": "⅜", "#5$8": "⅝", "#7$8": "⅞", "#1$6": "⅙", "#5$6": "⅚", "#1$5": "⅕", "#2$5": "⅖",
	"#3$5": "⅗", "#4$5": "⅘", "#1$4": "¼", "#3$4": "¾", "#1$3": "⅓", "#2$3": "⅔", "#1$2": "½",
}

// intermediateFractionToUnicode turns "1#1$2" back into "1½".
func intermediateFractionToUnicode(tok string) string {
	out := reSub(intermediateFractionRe, tok, func(m *matchT) string {
		integer, frac := group(m, 1), group(m, 2)
		if u, ok := intermediateFracUnicode[frac]; ok {
			return integer + u
		}
		return integer + strings.ReplaceAll(strings.ReplaceAll(frac, "#", " "), "$", "/")
	})
	return pyStrip(out)
}

// pluraliseUnits turns known singular units back to their plurals.
func (t *tables) pluraliseUnits(s string, custom map[string]string) string {
	re := t.re["PLURAL_UNIT_PATTERN"]
	s = reSub(re, s, func(m *matchT) string {
		w := m.String()
		if p, ok := t.unitsRindex[w]; ok {
			return p
		}
		return w
	})
	return reSub(re, s, func(m *matchT) string {
		w := m.String()
		if p, ok := custom[w]; ok {
			return p
		}
		return w
	})
}

var pintNameRe = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_]*$`)

// pintName is the name pint gives a unit name, as get_name does.
func (t *tables) pintName(name string) (string, bool) {
	if name == "dimensionless" {
		return "", true
	}
	if u, ok := t.pintUnits[name]; ok {
		return u, true
	}
	type cand struct{ prefix, unit, suffix string }
	var cands []cand
	seen := map[cand]bool{}
	for _, suf := range t.pintSuffixes {
		for _, pre := range t.pintPrefixes {
			if !strings.HasPrefix(name, pre[0]) || !strings.HasSuffix(name, suf[0]) {
				continue
			}
			n := name[len(pre[0]):]
			if suf[0] != "" {
				if len(n) < len(suf[0]) {
					continue
				}
				n = n[:len(n)-len(suf[0])]
				if runeLen(n) == 1 {
					continue
				}
			}
			if u, ok := t.pintUnits[n]; ok {
				c := cand{pre[1], u, suf[1]}
				if !seen[c] {
					seen[c] = true
					cands = append(cands, c)
				}
			}
		}
	}
	var kept []cand
	drop := map[cand]bool{}
	for _, c := range cands {
		if c.prefix != "" {
			drop[cand{"", c.prefix + c.unit, ""}] = true
		}
	}
	for _, c := range cands {
		if !drop[c] {
			kept = append(kept, c)
		}
	}
	if len(kept) == 0 {
		return "", false
	}
	return kept[0].prefix + kept[0].unit, true
}

// pintUnit is the text of str(UREG(unit).units), or false where pint
// cannot read the unit. It reads names, numbers, "per" and "%", which is
// all that the parser's unit text holds.
func (t *tables) pintUnit(unit string) (string, bool) {
	unit = strings.ReplaceAll(unit, "%", " percent ")
	words := pySplit(unit)
	powers := map[string]int{}
	sign := 1
	for k, w := range words {
		if w == "per" {
			// "a per b" is a / b: "per" needs a term on each side.
			if k == 0 || k == len(words)-1 || words[k+1] == "per" {
				return "", false
			}
			sign = -1
			continue
		}
		if isFloat(w) && pyFloatRe.MatchString(asciiDigits(w)) {
			sign = 1
			continue
		}
		if !pintNameRe.MatchString(w) {
			return "", false
		}
		n, ok := t.pintName(w)
		if !ok {
			return "", false
		}
		if n != "" {
			powers[n] += sign
		}
		sign = 1
	}
	var num, den []string
	for n, p := range powers {
		switch {
		case p > 0:
			num = append(num, n)
		case p < 0:
			den = append(den, n)
		}
	}
	if len(num) == 0 && len(den) == 0 {
		return "dimensionless", true
	}
	sort.Strings(num)
	sort.Strings(den)
	write := func(n string, p int) string {
		if p == 1 {
			return n
		}
		return fmt.Sprintf("%s ** %d", n, p)
	}
	parts := make([]string, len(num))
	for i, n := range num {
		parts[i] = write(n, powers[n])
	}
	out := strings.Join(parts, " * ")
	if out == "" {
		out = "1"
	}
	for _, n := range den {
		out += " / " + write(n, -powers[n])
	}
	return out, true
}

// convertToPintUnit is the parser's convert_to_pint_unit for the US
// customary volume units that Mealie uses.
func (t *tables) convertToPintUnit(unit, system string) (string, bool) {
	if strings.Contains(unit, "-") || strings.Contains(unit, `"`) || strings.Contains(unit, "'") {
		return unit, false
	}
	original := unit
	if t.misinterpreted.has(pyLower(unit)) {
		return original, false
	}
	for _, r := range t.unitReplace {
		unit = reSub(r.re, unit, func(*matchT) string { return r.replacement })
	}
	unit = pyLower(unit)
	if alts, ok := t.volumetricAlts[unit]; ok && system != "us_customary" {
		if alt := alts[system]; alt != "" {
			unit = alt
		}
	}
	if unit == "" {
		return original, false
	}
	name, ok := t.pintUnit(unit)
	if !ok {
		return original, false
	}
	return name, true
}

type amountArgs struct {
	quantity, unit, text string
	confidence           float64
	start                int
	approximate          bool
	singular             bool
	prepared             bool
}

// newAmount is the parser's ingredient_amount_factory.
func (pp *postprocessor) newAmount(a amountArgs) (*Amount, error) {
	t := pp.t
	out := &Amount{StartingIndex: a.start, Approximate: a.approximate, Singular: a.singular, PreparedIngredient: a.prepared}
	quantity := a.quantity
	if strings.HasSuffix(quantity, "x") {
		out.Multiplier = true
		quantity = strings.TrimSuffix(quantity, "x")
	}
	switch {
	case isRange(quantity):
		var lo, hi *big.Rat
		for _, part := range strings.Split(quantity, "-") {
			r, err := toFrac(part)
			if err != nil {
				return nil, err
			}
			if lo == nil || r.Cmp(lo) < 0 {
				lo = r
			}
			if hi == nil || r.Cmp(hi) > 0 {
				hi = r
			}
		}
		out.Quantity, out.QuantityMax, out.Range = Quantity{Rat: lo}, Quantity{Rat: hi}, true
	case isFloat(quantity) || isFraction(quantity):
		r, err := toFrac(quantity)
		if err != nil {
			return nil, err
		}
		out.Quantity, out.QuantityMax = Quantity{Rat: r}, Quantity{Rat: r}
	default:
		out.Quantity, out.QuantityMax = Quantity{Text: quantity}, Quantity{Text: quantity}
	}
	out.Unit = a.unit
	if !pp.stringUnits {
		out.Unit, out.UnitKnown = t.convertToPintUnit(a.unit, pp.volumetricSystem)
	}
	text := a.text
	plural := (!out.Range && !out.Quantity.isOne() && !out.Quantity.isEmptyText()) ||
		(out.Range && !out.QuantityMax.isOne() && !out.QuantityMax.isEmptyText())
	out.UnitText = a.unit
	if plural {
		text = t.pluraliseUnits(text, pp.customUnits)
		out.UnitText = t.pluraliseUnits(a.unit, pp.customUnits)
		if !out.UnitKnown {
			out.Unit = t.pluraliseUnits(out.Unit, pp.customUnits)
		}
	}
	text = intermediateFractionToUnicode(pyStrip(text))
	out.Text = strings.ReplaceAll(text, "- ", "-")
	out.Confidence = pyRound6(a.confidence)
	return out, nil
}
