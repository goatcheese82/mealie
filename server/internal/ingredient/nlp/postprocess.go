package nlp

import (
	"slices"
	"sort"
	"strings"
)

// Text is a part of the ingredient, such as its name or a comment.
type Text struct {
	Text          string
	Confidence    float64
	StartingIndex int
}

// Parsed is what the parser found in one ingredient sentence.
type Parsed struct {
	Sentence    string
	Name        []Text
	Size        *Text
	Amount      []AmountItem
	Preparation *Text
	Comment     *Text
	Purpose     *Text
}

type labelledToken struct {
	index  int
	text   string
	pos    string
	label  string
	score  float64
	plural bool
}

type postprocessor struct {
	t                *tables
	sentence         string
	tokens           []*labelledToken
	customUnits      map[string]string // singular: plural
	stringUnits      bool
	volumetricSystem string
	consumed         []int
}

func (pp *postprocessor) isConsumed(i int) bool {
	return slices.Contains(pp.consumed, i)
}

func (pp *postprocessor) consume(idx ...int) {
	pp.consumed = append(pp.consumed, idx...)
}

func (pp *postprocessor) parse() (*Parsed, error) {
	amounts, err := pp.postprocessAmounts()
	if err != nil {
		return nil, err
	}
	p := &Parsed{Sentence: pp.sentence, Amount: amounts}
	p.Name = pp.postprocessNames()
	p.Size = pp.postprocess("SIZE")
	p.Preparation = pp.postprocess("PREP")
	p.Comment = pp.postprocess("COMMENT")
	p.Purpose = pp.postprocess("PURPOSE")
	p.markPrepared()
	return p, nil
}

// markPrepared is ParsedIngredient.__post_init__: an amount on the far
// side of a preparation from the name is for the prepared ingredient.
func (p *Parsed) markPrepared() {
	if len(p.Name) == 0 || p.Preparation == nil {
		return
	}
	first, last := p.Name[0].StartingIndex, p.Name[0].StartingIndex
	for _, n := range p.Name {
		first = min(first, n.StartingIndex)
		last = max(last, n.StartingIndex)
	}
	prep := p.Preparation.StartingIndex
	for _, a := range p.Amount {
		s := a.startingIndex()
		if (s < prep && prep < first) || (last < prep && prep < s) {
			if a.Composite != nil {
				for _, c := range a.Composite.Amounts {
					c.PreparedIngredient = true
				}
			} else {
				a.Amount.PreparedIngredient = true
			}
		}
	}
}

func (pp *postprocessor) postprocess(label string) *Text {
	var idx []int
	allPunc := true
	for i, t := range pp.tokens {
		if (t.label == label || t.label == "PUNC") && !pp.isConsumed(i) {
			idx = append(idx, i)
			if t.label != "PUNC" {
				allPunc = false
			}
		}
	}
	if len(idx) == 0 || allPunc {
		return nil
	}
	return pp.postprocessIndices(idx, label)
}

func (pp *postprocessor) postprocessNames() []Text {
	var nameIdx []int
	allPunc := true
	for i, t := range pp.tokens {
		if (strings.Contains(t.label, "NAME") || t.label == "PUNC") && !pp.isConsumed(i) {
			nameIdx = append(nameIdx, i)
			if t.label != "PUNC" {
				allPunc = false
			}
		}
	}
	if len(nameIdx) == 0 || allPunc {
		return []Text{}
	}
	labels := make([]string, len(nameIdx))
	for k, i := range nameIdx {
		labels[k] = pp.tokens[i].label
	}
	groups := groupNameLabels(labels)
	names := pp.constructNames(groups, nameIdx)
	return pp.convertNameIndices(nameIdx, names)
}

type labelAt struct {
	idx   int
	label string
}

func groupNameLabels(labels []string) [][]labelAt {
	var groups [][]labelAt
	var cur []labelAt
	prev := ""
	for i, l := range labels {
		switch {
		case l == "NAME_SEP":
			if len(cur) > 0 {
				groups = append(groups, cur)
			}
			cur = nil
		case strings.HasPrefix(l, "B_"):
			if len(cur) > 0 {
				groups = append(groups, cur)
			}
			cur = []labelAt{{i, l}}
		case l == "NAME_MOD" || l == "NAME_VAR":
			if prev == l {
				cur = append(cur, labelAt{i, l})
			} else {
				if len(cur) > 0 {
					groups = append(groups, cur)
				}
				cur = []labelAt{{i, l}}
			}
		default:
			cur = append(cur, labelAt{i, l})
		}
		prev = l
	}
	if len(cur) > 0 {
		groups = append(groups, cur)
	}
	return groups
}

func groupLabel(g []labelAt) string {
	for _, la := range g {
		if la.label != "PUNC" {
			parts := strings.Split(la.label, "_")
			return parts[len(parts)-1]
		}
	}
	return ""
}

func (pp *postprocessor) constructNames(groups [][]labelAt, nameIdx []int) [][]int {
	var names [][]int
	var last []int
	lastUsed := false
	concat := func(a, b []int) []int { return append(append([]int(nil), a...), b...) }
	for k := len(groups) - 1; k >= 0; k-- {
		g := groups[k]
		idx := make([]int, len(g))
		for n, la := range g {
			idx[n] = la.idx
		}
		switch groupLabel(g) {
		case "TOK":
			if last != nil && !lastUsed {
				names = append(names, last)
			}
			last = idx
			lastUsed = false
		case "VAR":
			if last != nil {
				names = append(names, concat(idx, last))
				lastUsed = true
			} else {
				names = append(names, idx)
			}
		case "MOD":
			if last != nil && !lastUsed {
				names = append(names, last)
				lastUsed = true
			}
			for n, name := range names {
				if !pp.isMixturePhrase(name, nameIdx) {
					names[n] = concat(idx, name)
				}
			}
		}
	}
	if last != nil && !lastUsed {
		names = append(names, last)
	}
	slices.Reverse(names)
	return names
}

func (pp *postprocessor) isMixturePhrase(phrase []int, nameIdx []int) bool {
	if len(phrase) < 2 {
		return false
	}
	a, b := pp.tokens[nameIdx[phrase[0]]].text, pp.tokens[nameIdx[phrase[1]]].text
	return a == "a" && (b == "mixture" || b == "mix" || b == "combination")
}

func (pp *postprocessor) lastNonPuncPos(idx []int) string {
	for k := len(idx) - 1; k >= 0; k-- {
		if pp.tokens[idx[k]].label == "PUNC" {
			continue
		}
		return pp.tokens[idx[k]].pos
	}
	return ""
}

func (pp *postprocessor) convertNameIndices(nameIdx []int, groups [][]int) []Text {
	mergeNext := false
	var mergeIdx []int
	var merged [][]int
	for _, g := range groups {
		tokIdx := make([]int, len(g))
		for n, i := range g {
			tokIdx[n] = nameIdx[i]
		}
		if mergeNext && len(mergeIdx) > 0 {
			tokIdx = append(append([]int(nil), mergeIdx...), tokIdx...)
		}
		switch pp.lastNonPuncPos(tokIdx) {
		case "DT", "IN", "JJ":
			mergeNext = true
			mergeIdx = tokIdx
			continue
		}
		merged = append(merged, tokIdx)
		mergeNext = false
		mergeIdx = nil
	}
	if mergeNext && len(mergeIdx) > 0 {
		merged = append(merged, mergeIdx)
	}
	names := []Text{}
	for _, idx := range merged {
		it := pp.postprocessIndices(idx, "NAME")
		if it == nil {
			continue
		}
		var dupes []int
		for n, nm := range names {
			if nm.Text == it.Text {
				dupes = append(dupes, n)
			}
		}
		if len(dupes) > 0 {
			objs := make([]Text, 0, len(dupes)+1)
			for _, d := range dupes {
				objs = append(objs, names[d])
			}
			names[dupes[0]] = mergeTexts(append(objs, *it))
			continue
		}
		names = append(names, *it)
	}
	return names
}

func mergeTexts(objs []Text) Text {
	sort.SliceStable(objs, func(a, b int) bool { return objs[a].StartingIndex < objs[b].StartingIndex })
	same := true
	texts := make([]string, len(objs))
	confs := make([]float64, len(objs))
	start := objs[0].StartingIndex
	for i, o := range objs {
		texts[i] = o.Text
		confs[i] = o.Confidence
		if o.Text != objs[0].Text {
			same = false
		}
		start = min(start, o.StartingIndex)
	}
	text := objs[0].Text
	if !same {
		text = strings.Join(texts, " ")
	}
	return Text{Text: text, Confidence: pyRound6(pyMean(confs)), StartingIndex: start}
}

func (pp *postprocessor) postprocessIndices(labelIdx []int, label string) *Text {
	var nameParts [][]string
	var parts []string
	var confs []float64
	start := labelIdx[len(labelIdx)-1]
	for _, idx := range groupConsecutive(labelIdx) {
		idx = pp.removeInvalidIndices(idx)
		allPunc := true
		for _, i := range idx {
			if pp.tokens[i].label != "PUNC" {
				allPunc = false
			}
		}
		if allPunc {
			continue
		}
		var groupTokens []string
		for _, i := range idx {
			tok := pp.tokens[i]
			switch {
			case reSearch(intermediateFractionRe, tok.text):
				groupTokens = append(groupTokens, intermediateFractionToUnicode(tok.text))
			case tok.plural:
				groupTokens = append(groupTokens, pp.t.pluraliseUnits(tok.text, pp.customUnits))
			default:
				groupTokens = append(groupTokens, tok.text)
			}
		}
		joined := strings.Join(groupTokens, " ")
		if pp.t.stopWords.has(pyLower(joined)) {
			continue
		}
		pp.consume(idx...)
		if label == "NAME" {
			nameParts = append(nameParts, groupTokens)
			for _, i := range idx {
				confs = append(confs, pp.tokens[i].score)
			}
		} else {
			parts = append(parts, joined)
			scores := make([]float64, len(idx))
			for n, i := range idx {
				scores[n] = pp.tokens[i].score
			}
			confs = append(confs, pyMean(scores))
		}
		start = min(start, idx[0])
	}
	var keep []int
	if label == "NAME" {
		keep = removeBoundaryDuplicates(nameParts)
		var flat []string
		for _, g := range nameParts {
			flat = append(flat, g...)
		}
		parts = make([]string, len(keep))
		for n, k := range keep {
			parts[n] = flat[k]
		}
	} else {
		keep = removeAdjacentDuplicates(parts)
		kept := make([]string, len(keep))
		for n, k := range keep {
			kept[n] = parts[k]
		}
		parts = kept
	}
	keptConfs := make([]float64, len(keep))
	for n, k := range keep {
		keptConfs[n] = confs[k]
	}
	if len(parts) == 0 {
		return nil
	}
	var text string
	if label == "NAME" {
		text = strings.Join(parts, " ")
	} else {
		text = parts[0]
		for _, part := range parts[1:] {
			if strings.HasPrefix(part, "(") || strings.HasPrefix(part, "[") {
				text += " " + part
			} else {
				text += ", " + part
			}
		}
	}
	text = fixPunctuation(text)
	return &Text{Text: text, Confidence: pyRound6(pyMean(keptConfs)), StartingIndex: start}
}

var (
	leadingInvalid  = newSet(")", "]", "}", ",", ":", ";", "-", ".", "!", "?", "*", "&", "/", "--")
	trailingInvalid = newSet("[", "(", "{", ",", ":", ";", "-", "&", "/", "*", "--", "+")
)

func (pp *postprocessor) removeInvalidIndices(idx []int) []int {
	for len(idx) > 1 && leadingInvalid.has(pp.tokens[idx[0]].text) {
		idx = idx[1:]
	}
	for len(idx) > 1 && trailingInvalid.has(pp.tokens[idx[len(idx)-1]].text) {
		idx = idx[:len(idx)-1]
	}
	var remove []int
	tokName := ""
	stack := map[string][]int{}
	var stackOrder []string
	for k, i := range idx {
		tok := pp.tokens[i].text
		switch tok {
		case "(", ")":
			tokName = "PAREN"
		case "[", "]":
			tokName = "SQUARE"
		}
		switch tok {
		case "(", "[":
			if _, ok := stack[tokName]; !ok {
				stackOrder = append(stackOrder, tokName)
			}
			stack[tokName] = append(stack[tokName], k)
		case ")", "]":
			if _, ok := stack[tokName]; !ok {
				stackOrder = append(stackOrder, tokName)
				stack[tokName] = nil
			}
			if len(stack[tokName]) == 0 {
				remove = append(remove, k)
			} else {
				stack[tokName] = stack[tokName][:len(stack[tokName])-1]
			}
		}
	}
	for _, name := range stackOrder {
		remove = append(remove, stack[name]...)
	}
	out := make([]int, 0, len(idx))
	for k, i := range idx {
		if !slices.Contains(remove, k) {
			out = append(out, i)
		}
	}
	return out
}

func fixPunctuation(text string) string {
	if text == "" {
		return text
	}
	text = strings.ReplaceAll(text, "( ", "(")
	text = strings.ReplaceAll(text, " )", ")")
	text = strings.ReplaceAll(text, " / ", "/")
	for _, p := range []string{",", ":", ";", ".", "!", "?", "*"} {
		text = strings.ReplaceAll(text, " "+p, p)
	}
	return pyStrip(text)
}

func removeAdjacentDuplicates(parts []string) []int {
	var keep []int
	for i := range parts {
		next := ""
		if i+1 < len(parts) {
			next = parts[i+1]
		}
		if parts[i] != next {
			keep = append(keep, i)
		}
	}
	return keep
}

func removeBoundaryDuplicates(groups [][]string) []int {
	var discard []int
	counter := 0
	indices := make([][]int, len(groups))
	for g, grp := range groups {
		for range grp {
			indices[g] = append(indices[g], counter)
			counter++
		}
	}
	for g := 0; g+1 < len(groups); g++ {
		if groups[g][len(groups[g])-1] == groups[g+1][0] {
			discard = append(discard, indices[g][len(indices[g])-1])
		}
	}
	var keep []int
	for _, idx := range indices {
		for _, i := range idx {
			if !slices.Contains(discard, i) {
				keep = append(keep, i)
			}
		}
	}
	return keep
}

func (pp *postprocessor) unconsumed() []*labelledToken {
	if len(pp.consumed) == 0 {
		return pp.tokens
	}
	var out []*labelledToken
	for _, t := range pp.tokens {
		if !pp.isConsumed(t.index) {
			out = append(out, t)
		}
	}
	return out
}

func (pp *postprocessor) postprocessAmounts() ([]AmountItem, error) {
	pp.convertStringNumberQty()
	var amounts []AmountItem
	cu, err := pp.containerUnitPattern(pp.unconsumed())
	if err != nil {
		return nil, err
	}
	for _, a := range cu {
		amounts = append(amounts, AmountItem{Amount: a})
	}
	comp, err := pp.compositeAmountsPattern(pp.unconsumed())
	if err != nil {
		return nil, err
	}
	for _, c := range comp {
		amounts = append(amounts, AmountItem{Composite: c})
	}
	fb, err := pp.fallbackPattern(pp.unconsumed())
	if err != nil {
		return nil, err
	}
	for _, a := range fb {
		amounts = append(amounts, AmountItem{Amount: a})
	}
	sort.SliceStable(amounts, func(a, b int) bool { return amounts[a].startingIndex() < amounts[b].startingIndex() })
	if amounts == nil {
		amounts = []AmountItem{}
	}
	return amounts, nil
}

func (pp *postprocessor) convertStringNumberQty() {
	for _, t := range pp.tokens {
		if t.label == "QTY" {
			text := t.text
			for _, r := range pp.t.numberRegexes {
				text = reSub(r.re, text, func(*matchT) string { return r.replacement })
			}
			// Python writes to self.tokens[t.index], which is t itself here.
			pp.tokens[t.index].text = text
		}
	}
	var qtyIdx []int
	for _, t := range pp.tokens {
		if t.label == "QTY" {
			qtyIdx = append(qtyIdx, t.index)
		}
	}
	var remove []int
	for _, g := range groupConsecutive(qtyIdx) {
		if len(g) == 1 {
			continue
		}
		texts := make([]string, len(g))
		scores := make([]float64, len(g))
		for n, i := range g {
			texts[n] = pp.tokens[i].text
			scores[n] = pp.tokens[i].score
		}
		fragment := strings.Join(texts, " ")
		for _, f := range []func(string) string{pp.t.combineQuantitiesSplitByAnd, pp.t.replaceStringRange} {
			if rep := f(fragment); rep != fragment {
				pp.tokens[g[0]].score = pyMean(scores)
				pp.tokens[g[0]].text = rep
				remove = append(remove, g[1:]...)
				break
			}
		}
	}
	if len(remove) > 0 {
		var kept []*labelledToken
		for _, t := range pp.tokens {
			if !slices.Contains(remove, t.index) {
				kept = append(kept, t)
			}
		}
		pp.tokens = kept
	}
}

// matchPattern finds the label pattern in the tokens' labels. It returns
// positions in tokens.
func matchPattern(tokens []*labelledToken, pattern []string, ignoreOther bool) [][]int {
	plabels := newSet(pattern...)
	present := set{}
	for _, t := range tokens {
		present[t.label] = struct{}{}
	}
	for l := range plabels {
		if !present.has(l) {
			return nil
		}
	}
	var lbls []string
	var idx []int
	for i, t := range tokens {
		if !ignoreOther || plabels.has(t.label) {
			lbls = append(lbls, t.label)
			idx = append(idx, i)
		}
	}
	n := len(pattern)
	if n > len(lbls) {
		return nil
	}
	var matches [][]int
	for i := 0; i < len(lbls); i++ {
		if lbls[i] == pattern[0] && i+n <= len(lbls) && slices.Equal(lbls[i:i+n], pattern) {
			matches = append(matches, append([]int(nil), idx[i:i+n]...))
			i += n - 1
		}
	}
	return matches
}

var endUnits = newSet("bag", "block", "bottle", "box", "bucket", "can", "carton", "container", "envelope", "jar",
	"loaf", "package", "packet", "piece", "sachet", "slice", "tin")

func (pp *postprocessor) containerUnitPattern(tokens []*labelledToken) ([]*Amount, error) {
	patterns := [][]string{
		{"QTY", "QTY", "UNIT", "QTY", "UNIT", "QTY", "UNIT", "UNIT"},
		{"QTY", "QTY", "UNIT", "QTY", "UNIT", "UNIT"},
		{"QTY", "QTY", "UNIT", "UNIT"},
		{"QTY", "UNIT", "UNIT"},
	}
	var amounts []*Amount
	for pn, pattern := range patterns {
		for _, match := range matchPattern(tokens, pattern, true) {
			used := false
			for _, i := range match {
				if pp.isConsumed(tokens[i].index) {
					used = true
				}
			}
			if used {
				continue
			}
			lastI := match[len(match)-1]
			if pn == 3 && tokens[lastI].plural {
				continue
			}
			// Python reads tokens[-1] when the index is -1.
			at := func(i int) string {
				if i < 0 {
					i += len(tokens)
				}
				return tokens[i].text
			}
			var opening, closing string
			hasOpening, hasClosing := match[1] > 0, lastI > 0
			if hasOpening {
				opening = at(match[1] - 1)
			}
			if hasClosing {
				closing = at(lastI - 1)
			}
			parenthesized := hasOpening && hasClosing && ((opening == "(" && closing == ")") || (opening == "[" && closing == "]"))
			if !endUnits.has(tokens[lastI].text) && !parenthesized {
				continue
			}
			texts := make([]string, len(match))
			scores := make([]float64, len(match))
			for n, i := range match {
				texts[n] = tokens[i].text
				scores[n] = tokens[i].score
				pp.consume(tokens[i].index)
			}
			var first *Amount
			var err error
			if pn == 3 {
				unit := texts[len(texts)-1]
				texts = texts[:len(texts)-1]
				conf := scores[len(scores)-1]
				scores = scores[:len(scores)-1]
				first, err = pp.newAmount(amountArgs{quantity: "1", unit: unit, text: "1 " + unit, confidence: conf,
					start: tokens[match[0]].index, approximate: pp.isApproximate(match[0], tokens)})
				if err != nil {
					return nil, err
				}
				amounts = append(amounts, first)
				match = match[:len(match)-1]
			} else {
				quantity, unit := texts[0], texts[len(texts)-1]
				texts = texts[1 : len(texts)-1]
				conf := pyMean([]float64{scores[0], scores[len(scores)-1]})
				scores = scores[1 : len(scores)-1]
				first, err = pp.newAmount(amountArgs{quantity: quantity, unit: unit, text: pyStrip(quantity + " " + unit),
					confidence: conf, start: tokens[match[0]].index, approximate: pp.isApproximate(match[0], tokens)})
				if err != nil {
					return nil, err
				}
				amounts = append(amounts, first)
				match = match[1 : len(match)-1]
			}
			for i := 0; i+1 < len(texts); i += 2 {
				quantity, unit := texts[i], texts[i+1]
				a, err := pp.newAmount(amountArgs{quantity: quantity, unit: unit, text: pyStrip(quantity + " " + unit),
					confidence: pyMean(scores[i : i+1]), start: tokens[match[i]].index, singular: true, approximate: first.Approximate})
				if err != nil {
					return nil, err
				}
				amounts = append(amounts, a)
			}
		}
	}
	for _, a := range amounts[min(1, len(amounts)):] {
		if equivalentAmounts(amounts[0], a) {
			a.Singular = false
		}
	}
	return amounts, nil
}

// equivalentAmounts says whether two amounts are the same. The library
// also asks pint to compare amounts in different units; here only the
// same unit counts.
func equivalentAmounts(a, b *Amount) bool {
	return a.Quantity.equal(b.Quantity) && a.QuantityMax.equal(b.QuantityMax) && a.Unit == b.Unit && a.UnitKnown == b.UnitKnown
}

type compositePattern struct {
	name           string
	pattern        []string
	conjunction    string
	conjIndex      int
	start1, start2 int
	join           string
	subtractive    bool
}

var allCompositePatterns = []compositePattern{
	{"ptfloz", []string{"QTY", "UNIT", "QTY", "UNIT", "UNIT"}, "", -1, 0, 2, "", false},
	{"lboz", []string{"QTY", "UNIT", "QTY", "UNIT"}, "", -1, 0, 2, "", false},
	{"plus", []string{"QTY", "UNIT", "COMMENT", "QTY", "UNIT"}, "plus", 2, 0, 3, " plus ", false},
	{"plus_punc", []string{"QTY", "UNIT", "PUNC", "QTY", "UNIT"}, "+", 2, 0, 3, " + ", false},
	{"plus_punc_comment", []string{"QTY", "UNIT", "PUNC", "COMMENT", "QTY", "UNIT"}, "plus", 3, 0, 4, " plus ", false},
	{"and", []string{"QTY", "UNIT", "COMMENT", "QTY", "UNIT"}, "and", 2, 0, 3, " and ", false},
	{"minus", []string{"QTY", "UNIT", "COMMENT", "QTY", "UNIT"}, "minus", 2, 0, 3, " minus ", true},
	{"less", []string{"QTY", "UNIT", "COMMENT", "QTY", "UNIT"}, "less", 2, 0, 3, " minus ", true},
}

func (pp *postprocessor) compositeAmountsPattern(tokens []*labelledToken) ([]*CompositeAmount, error) {
	var out []*CompositeAmount
	firstUnits := newSet("lb", "pound", "pt", "pint")
	lastUnits := newSet("oz", "ounce")
	for _, cp := range allCompositePatterns {
		for _, match := range matchPattern(tokens, cp.pattern, false) {
			if cp.name == "ptfloz" || cp.name == "lboz" {
				if !firstUnits.has(tokens[match[cp.start1+1]].text) || !lastUnits.has(tokens[match[len(match)-1]].text) {
					continue
				}
			} else if pyLower(tokens[match[cp.conjIndex]].text) != cp.conjunction {
				continue
			}
			ms1 := match[cp.start1]
			q1, u1 := tokens[ms1].text, tokens[match[cp.start1+1]].text
			s1 := pyMean([]float64{tokens[ms1].score, tokens[match[cp.start1+1]].score})
			a1, err := pp.newAmount(amountArgs{quantity: q1, unit: u1, text: pyStrip(q1 + " " + u1), confidence: s1, start: tokens[ms1].index})
			if err != nil {
				return nil, err
			}
			ms2 := match[cp.start2]
			q2 := tokens[ms2].text
			var units []string
			for _, i := range match[cp.start2+1:] {
				units = append(units, tokens[i].text)
			}
			u2 := strings.Join(units, " ")
			var s2s []float64
			for _, i := range match[cp.start2:] {
				s2s = append(s2s, tokens[i].score)
			}
			a2, err := pp.newAmount(amountArgs{quantity: q2, unit: u2, text: pyStrip(q2 + " " + u2), confidence: pyMean(s2s), start: tokens[ms2].index})
			if err != nil {
				return nil, err
			}
			prepared := pp.isPrepared(ms1, tokens) || pp.isPrepared(ms2, tokens)
			approximate := pp.isApproximate(ms1, tokens) || pp.isApproximate(ms2, tokens)
			singular := pp.isSingular(ms1+1, tokens) || pp.isSingular(match[len(match)-1], tokens)
			if pp.isSingularAndApproximate(ms1, tokens) || pp.isSingularAndApproximate(ms2, tokens) {
				approximate, singular = true, true
			}
			for _, a := range []*Amount{a1, a2} {
				if approximate {
					a.Approximate = true
				}
				if singular {
					a.Singular = true
				}
				if prepared {
					a.PreparedIngredient = true
				}
			}
			out = append(out, newComposite([]*Amount{a1, a2}, cp.join, cp.subtractive))
			for _, i := range match {
				pp.consume(tokens[i].index)
			}
		}
	}
	return out, nil
}

type partialAmount struct {
	quantity          string
	unit              []string
	confidence        []float64
	start             int
	relatedToPrevious bool
	approximate       bool
	singular          bool
	prepared          bool
	implicitQuantity  bool
}

var relatedPrefixes = newSet("(", "/", "[")

func (pp *postprocessor) fallbackPattern(tokens []*labelledToken) ([]*Amount, error) {
	var amounts []*partialAmount
	related := map[int]bool{}
	for _, t := range tokens {
		if relatedPrefixes.has(t.text) {
			related[t.index+1] = true
		}
	}
	for i, tok := range tokens {
		switch tok.label {
		case "QTY":
			var prev *labelledToken
			if i > 0 {
				prev = tokens[i-1]
			}
			if prev != nil && tok.text == "dozen" && prev.label == "QTY" {
				last := amounts[len(amounts)-1]
				last.quantity += " dozen"
				last.confidence = append(last.confidence, tok.score)
			} else {
				afterMult := prev != nil && prev.label == "QTY" && strings.HasSuffix(prev.text, "x")
				amounts = append(amounts, &partialAmount{quantity: tok.text, confidence: []float64{tok.score},
					start: tok.index, relatedToPrevious: afterMult || related[tok.index]})
			}
		case "UNIT":
			if len(amounts) == 0 {
				implicit := false
				quantity := ""
				indefinite := false
				for _, t := range tokens[:i] {
					if pp.t.indefinite.has(pyLower(t.text)) {
						indefinite = true
					}
				}
				if !tok.plural && !indefinite {
					quantity = "1"
					implicit = true
				}
				amounts = append(amounts, &partialAmount{quantity: quantity, confidence: []float64{tok.score},
					start: tok.index, implicitQuantity: implicit})
			}
			cur := amounts[len(amounts)-1]
			text := tok.text
			if tok.plural && cur.implicitQuantity {
				cur.quantity = ""
				cur.implicitQuantity = false
				text = pp.t.pluraliseUnits(tok.text, pp.customUnits)
			} else if tok.plural && cur.quantity == "" {
				text = pp.t.pluraliseUnits(tok.text, pp.customUnits)
			}
			cur.unit = append(cur.unit, text)
			cur.confidence = append(cur.confidence, tok.score)
		default:
			continue
		}
		cur := amounts[len(amounts)-1]
		if pp.isApproximate(i, tokens) {
			cur.approximate = true
		}
		if pp.isSingular(i, tokens) {
			cur.singular = true
		}
		if pp.isSingularAndApproximate(i, tokens) {
			cur.approximate = true
			cur.singular = true
		}
		if pp.isPrepared(i, tokens) {
			cur.prepared = true
		}
	}
	amounts = distributeRelatedFlags(amounts)
	out := make([]*Amount, 0, len(amounts))
	for _, a := range amounts {
		unit := strings.Join(a.unit, " ")
		text := pyStrip(a.quantity + " " + unit)
		am, err := pp.newAmount(amountArgs{quantity: a.quantity, unit: unit, text: text, confidence: pyMean(a.confidence),
			start: a.start, approximate: a.approximate, singular: a.singular, prepared: a.prepared})
		if err != nil {
			return nil, err
		}
		out = append(out, am)
	}
	return out, nil
}

func lowerTexts(tokens []*labelledToken) []string {
	out := make([]string, len(tokens))
	for i, t := range tokens {
		out[i] = pyLower(t.text)
	}
	return out
}

func (pp *postprocessor) isApproximateSuffix(tokens []*labelledToken) bool {
	l := lowerTexts(tokens)
	for _, s := range pp.t.approxSuffixes {
		if slices.Equal(l, s) {
			return true
		}
	}
	return false
}

func (pp *postprocessor) isApproximate(i int, tokens []*labelledToken) bool {
	t := tokens[i]
	switch {
	case t.label == "QTY" && i > 0 && pp.t.approxPrefixes.has(pyLower(tokens[i-1].text)):
		pp.consume(tokens[i-1].index)
		return true
	case t.label == "QTY" && i > 1 && tokens[i-1].text == "." && pp.t.approxPrefixes.has(pyLower(tokens[i-2].text)):
		pp.consume(tokens[i-1].index, tokens[i-2].index)
		return true
	case t.label == "UNIT" && i > 0 && pp.t.approxPrefixes.has(pyLower(tokens[i-1].text)):
		pp.consume(tokens[i-1].index)
		return true
	case (t.label == "UNIT" || t.label == "QTY") && i < len(tokens)-2 && pp.isApproximateSuffix(tokens[i+1:i+3]):
		pp.consume(tokens[i+1].index, tokens[i+2].index)
		return true
	}
	return false
}

func (pp *postprocessor) isSingular(i int, tokens []*labelledToken) bool {
	if i == len(tokens)-1 {
		return false
	}
	if tokens[i].label == "UNIT" && pp.t.singularTokens.has(pyLower(tokens[i+1].text)) {
		pp.consume(tokens[i+1].index)
		return true
	}
	if i == len(tokens)-2 {
		return false
	}
	if tokens[i].label == "UNIT" && (tokens[i+1].text == ")" || tokens[i+1].text == "]") && pp.t.singularTokens.has(pyLower(tokens[i+2].text)) {
		pp.consume(tokens[i+2].index)
		return true
	}
	return false
}

func (pp *postprocessor) isSingularAndApproximate(i int, tokens []*labelledToken) bool {
	t := tokens[i]
	if t.label == "QTY" && i > 1 && pp.t.approxPrefixes.has(pyLower(tokens[i-1].text)) && pp.t.singularTokens.has(pyLower(tokens[i-2].text)) {
		pp.consume(tokens[i-1].index, tokens[i-2].index)
		return true
	}
	if t.label == "UNIT" && i < len(tokens)-3 && pp.isApproximateSuffix(tokens[i+1:i+3]) && pp.t.singularTokens.has(pyLower(tokens[i+3].text)) {
		pp.consume(tokens[i+1].index, tokens[i+2].index, tokens[i+3].index)
		return true
	}
	return false
}

func (pp *postprocessor) isPrepared(i int, tokens []*labelledToken) bool {
	if i < 2 || tokens[i].label != "QTY" {
		return false
	}
	for _, pattern := range pp.t.preparedTokens {
		if slices.Equal(lowerTexts(tokens[i-2:i]), pattern) {
			pp.consume(tokens[i-1].index, tokens[i-2].index)
			return true
		}
		if i > 2 && pp.t.approxPrefixes.has(pyLower(tokens[i-1].text)) && slices.Equal(lowerTexts(tokens[i-3:i-1]), pattern) {
			pp.consume(tokens[i-2].index, tokens[i-3].index)
			return true
		}
	}
	return false
}

func distributeRelatedFlags(amounts []*partialAmount) []*partialAmount {
	var grouped [][]*partialAmount
	for _, a := range amounts {
		if len(grouped) > 0 && a.relatedToPrevious {
			grouped[len(grouped)-1] = append(grouped[len(grouped)-1], a)
		} else {
			grouped = append(grouped, []*partialAmount{a})
		}
	}
	var out []*partialAmount
	for _, g := range grouped {
		var approx, sing, prep bool
		for _, a := range g {
			approx = approx || a.approximate
			sing = sing || a.singular
			prep = prep || a.prepared
		}
		for _, a := range g {
			if approx {
				a.approximate = true
			}
			if sing {
				a.singular = true
			}
			if prep {
				a.prepared = true
			}
		}
		afterMult := false
		for _, a := range g {
			if afterMult {
				a.singular = true
				continue
			}
			if strings.HasSuffix(a.quantity, "x") {
				afterMult = true
			}
		}
		out = append(out, g...)
	}
	return out
}
