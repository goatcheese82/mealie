package nlp

import (
	"fmt"
	"html"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/dlclark/regexp2"
	"golang.org/x/text/unicode/norm"
)

var (
	intermediateFractionRe = regexp2.MustCompile(`(\d*)(\#\d+\$\d+)`, regexp2.None)
	fullFractionRe         = regexp2.MustCompile(`\A(?:(\d*)(\#\d+\$\d+))\z`, regexp2.None)
	rangeRe                = regexp2.MustCompile(`^[\d\#\$\.]+\s*[\-][\d\#\$\.]+$`, regexp2.None)
	consecutiveSpacesRe    = regexp2.MustCompile(`\s+`, regexp2.None)
)

var (
	openBracket  = newSet("(", "[")
	closeBracket = newSet(")", "]")
	breaks       = newSet(",", ";")
	orTokens     = newSet("or", "and/or")
	punctuation  = newSet(append(strings.Split(`!"#$%&'()*+,-./:;<=>?@[\]^_`+"`{|}~", ""), "--")...)
)

// fval is a feature value: a string, or a bool.
type fval struct {
	s      string
	b      bool
	isBool bool
}

func fs(s string) fval { return fval{s: s} }
func fb(b bool) fval   { return fval{b: b, isBool: true} }

// pyString is how Python writes the value in an f-string.
func (v fval) pyString() string {
	if v.isBool {
		return pyBool(v.b)
	}
	return v.s
}

// features is an ordered feature dict.
type features struct {
	keys []string
	vals map[string]fval
}

func newFeatures() *features {
	return &features{vals: map[string]fval{}}
}

func (f *features) set(k string, v fval) {
	if _, ok := f.vals[k]; !ok {
		f.keys = append(f.keys, k)
	}
	f.vals[k] = v
}

func (f *features) get(k string) (fval, bool) {
	v, ok := f.vals[k]
	return v, ok
}

func (f *features) merge(o *features) {
	if o == nil {
		return
	}
	for _, k := range o.keys {
		f.set(k, o.vals[k])
	}
}

// strings is the features as the model reads them: "key:value" for a
// string and "key" for a true bool.
func (f *features) strings() []string {
	out := make([]string, 0, len(f.keys))
	for _, k := range f.keys {
		v := f.vals[k]
		if v.isBool {
			if v.b {
				out = append(out, k)
			}
			continue
		}
		out = append(out, k+":"+v.s)
	}
	return out
}

type token struct {
	index      int
	text       string
	featText   string
	pos        string
	segment    int
	parenDepth int
	stem       string
	shape      string
	isPunc     bool
	isDim      bool
	endsInch   bool
}

type preprocessor struct {
	t              *tables
	input          string
	sentence       string
	units          map[string]string
	flattenedUnits set
	singularCustom set
	singularised   map[int]bool
	tokens         []token
	tokenIsUnit    []bool
	structure      *structureFeatures
	disambiguator  *disambiguator
}

func newPreprocessor(t *tables, tagger *posTagger, input string, custom []CustomUnit) (*preprocessor, error) {
	if input == "" {
		return nil, fmt.Errorf("cannot pre-process empty sentence")
	}
	p := &preprocessor{t: t, input: input, singularised: map[int]bool{}}
	if custom != nil {
		p.units = make(map[string]string, len(t.units)+len(custom))
		for k, v := range t.units {
			p.units[k] = v
		}
		p.flattenedUnits = make(set, len(t.flattenedUnits)+2*len(custom))
		for k := range t.flattenedUnits {
			p.flattenedUnits[k] = struct{}{}
		}
		p.singularCustom = set{}
		for _, u := range dedupe(custom) {
			p.units[u.Plural] = u.Singular
			p.flattenedUnits[u.Plural] = struct{}{}
			p.flattenedUnits[u.Singular] = struct{}{}
			p.singularCustom[u.Singular] = struct{}{}
		}
	} else {
		p.units = t.units
		p.flattenedUnits = t.flattenedUnits
		p.singularCustom = set{}
	}
	p.sentence = p.normalise(input)
	if err := p.calculateTokens(tagger); err != nil {
		return nil, err
	}
	p.disambiguator = &disambiguator{tokens: p.tokens, plural: p.singularised}
	p.tokenIsUnit = make([]bool, len(p.tokens))
	for i := range p.tokens {
		p.tokenIsUnit[i] = p.isUnit(i)
	}
	p.structure = newStructureFeatures(t, p.tokens, p.flattenedUnits, p.tokenIsUnit)
	return p, nil
}

func (p *preprocessor) normalise(s string) string {
	t := p.t
	s = html.UnescapeString(s)
	s = reSub(t.re["CURRENCY_PATTERN"], s, func(*matchT) string { return "" })
	s = strings.ReplaceAll(s, "–", "-")
	s = strings.ReplaceAll(s, "—", " - ")
	for _, mark := range []string{"”", "“", "″"} {
		s = strings.ReplaceAll(s, mark, `"`)
	}
	for _, mark := range []string{"’", "′"} {
		s = strings.ReplaceAll(s, mark, "'")
	}
	for _, f := range t.unicodeFracs {
		s = strings.ReplaceAll(s, f[0], f[1])
	}
	s = t.combineQuantitiesSplitByAnd(s)
	s = p.identifyFractions(s)
	s = p.splitQuantityAndUnits(s)
	s = reSub(t.re["UNITS_WITH_TRAILING_PERIOD"], s, func(m *matchT) string {
		return strings.TrimSuffix(m.String(), ".")
	})
	s = t.replaceStringRange(s)
	s = p.replaceDupeUnitsRanges(s)
	s = reSub(t.re["QUANTITY_X_PATTERN"], s, func(m *matchT) string { return group(m, 1) + "x " })
	s = reSub(t.re["EXPANDED_RANGE"], s, func(m *matchT) string { return group(m, 1) + "-" + group(m, 2) })
	s = p.expandHyphenSplitNames(s)
	return pyStrip(s)
}

func (t *tables) combineQuantitiesSplitByAnd(text string) string {
	for _, m := range reFindAll(t.re["FRACTION_SPLIT_AND_PATTERN"], text) {
		whole, g2, g3 := group(m, 1), group(m, 2), group(m, 3)
		text = strings.ReplaceAll(text, whole, g2+"#"+strings.ReplaceAll(g3, "/", "$"))
	}
	return text
}

func (t *tables) replaceStringRange(text string) string {
	return reSub(t.re["STRING_RANGE_PATTERN"], text, func(m *matchT) string { return group(m, 1) + "-" + group(m, 5) })
}

// pyInt reads a string as Python's int() does; ok is false where it raises.
func pyInt(s string) (int, bool) {
	s = asciiDigits(pyStrip(s))
	if s == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.ReplaceAll(s, "_", ""))
	return n, err == nil && !strings.Contains(s, "__") && !strings.HasPrefix(s, "_") && !strings.HasSuffix(s, "_")
}

func (p *preprocessor) identifyFractions(s string) string {
	s = strings.ReplaceAll(s, "⁄", "/")
	ms := reFindAll(p.t.re["FRACTION_PARTS_PATTERN"], s)
	if len(ms) == 0 {
		return s
	}
	matches := make([]string, len(ms))
	for i, m := range ms {
		matches[i] = pyStrip(group(m, 1))
	}
	sort.SliceStable(matches, func(i, j int) bool { return runeLen(matches[i]) > runeLen(matches[j]) })
	for _, match := range matches {
		if !strings.Contains(match, " ") {
			parts := strings.Split(match, "/")
			if len(parts) == 2 {
				n, ok1 := pyInt(parts[0])
				d, ok2 := pyInt(parts[1])
				if ok1 && ok2 && n+d == 100 {
					continue
				}
			}
		}
		replacement := strings.ReplaceAll(match, "/", "$")
		if strings.Contains(replacement, " ") {
			replacement = reSub(consecutiveSpacesRe, replacement, func(*matchT) string { return "#" })
		} else {
			replacement = "#" + replacement
		}
		s = strings.ReplaceAll(s, match, replacement)
	}
	return s
}

func (p *preprocessor) splitQuantityAndUnits(s string) string {
	re := p.t.re
	two := func(sep string) func(m *matchT) string {
		return func(m *matchT) string { return group(m, 1) + sep + group(m, 2) }
	}
	s = reSub(re["QUANTITY_UNITS_PATTERN"], s, two(" "))
	s = reSub(re["UNITS_QUANTITY_PATTERN"], s, two(" "))
	if strings.Contains(s, "-") {
		s = reSub(re["UNITS_HYPHEN_QUANTITY_PATTERN"], s, two(" - "))
		s = reSub(re["STRING_QUANTITY_HYPHEN_PATTERN"], s, two(" "))
	}
	return s
}

func (t *tables) isUnitSynonym(u1, u2 string) bool {
	if !t.flattenedUnits.has(u1) || !t.flattenedUnits.has(u2) {
		return false
	}
	if v, ok := t.units[u1]; ok {
		u1 = v
	}
	if v, ok := t.units[u2]; ok {
		u2 = v
	}
	for _, syn := range t.unitSynonyms {
		if syn.has(u1) && syn.has(u2) {
			return true
		}
	}
	return false
}

func (p *preprocessor) replaceDupeUnitsRanges(s string) string {
	ms := reFindAll(p.t.re["DUPE_UNIT_RANGES_PATTERN"], s)
	for _, m := range ms {
		full, q1, u1, q2, u2 := group(m, 1), group(m, 2), group(m, 3), group(m, 4), group(m, 5)
		if u1 != u2 && !p.t.isUnitSynonym(u1, u2) {
			continue
		}
		if !p.flattenedUnits.has(u1) && !p.t.lengthUnits.has(u1) {
			continue
		}
		s = strings.ReplaceAll(s, full, q1+"-"+q2+" "+u1)
	}
	return s
}

func (p *preprocessor) expandHyphenSplitNames(s string) string {
	for _, m := range reFindAll(p.t.re["HYPHEN_SPLIT_NAME_PATTERN"], s) {
		split, suffix := group(m, 1), group(m, 2)
		replacement := split + suffix + " "
		re, err := regexp2.Compile(`\b`+split+`\s`, regexp2.None)
		if err != nil {
			continue
		}
		s = reSub(re, s, func(*matchT) string { return replacement })
	}
	return s
}

// isNumeric is the parser's is_numeric.
func (t *tables) isNumeric(tok string) bool {
	if tok == "00" {
		return false
	}
	lower := pyLower(tok)
	if t.stringNumbers.has(lower) || lower == "dozen" {
		return true
	}
	tok = strings.TrimSuffix(tok, "x")
	if isFraction(tok) {
		return true
	}
	if strings.Contains(sliceRunes(tok, 1, runeLen(tok)), "-") {
		for _, part := range strings.Split(tok, "-") {
			if !t.isNumeric(part) {
				return false
			}
		}
		return true
	}
	return isFloat(tok)
}

func isFraction(s string) bool {
	ok, _ := fullFractionRe.MatchString(s)
	return ok
}

func isRange(s string) bool {
	ok, _ := rangeRe.MatchString(s)
	return ok
}

func (p *preprocessor) calculateTokens(tagger *posTagger) error {
	raw := p.t.tokenize(p.sentence)
	tags := tagger.tag(raw)
	parenDepth, segment := 0, 0
	for i, text := range raw {
		pos := tags[i]
		numeric := p.t.isNumeric(text)
		lower := pyLower(text)
		var featText string
		if singular, ok := p.units[text]; ok && singular != "" && singular != text {
			p.singularised[i] = true
			featText = singular
			text = singular
		} else if numeric {
			featText = "!num"
		} else {
			featText = text
		}
		switch {
		case numeric:
			pos = "CD"
		case lower == "c" || lower == "g":
			pos = "NN"
		case lower == "and/or" || lower == "or" || lower == "and":
			pos = "CC"
		case lower == "e.g.":
			pos = "IN"
		case lower == "/":
			pos = "SYM"
		case lower == "in" && i > 0 && p.tokens[i-1].featText == "!num":
			pos = "NN"
		}
		tok := token{
			index:    i,
			text:     text,
			featText: featText,
			pos:      pos,
			stem:     stem(featText),
			shape:    p.t.wordShape(text),
			isPunc:   punctuation.has(featText),
			isDim:    p.t.isDimension(featText),
			endsInch: reSearch(p.t.re["INCH_SIZE_PATTERN"], featText),
		}
		if openBracket.has(featText) {
			parenDepth++
		}
		tok.segment = segment
		tok.parenDepth = parenDepth
		p.tokens = append(p.tokens, tok)
		if closeBracket.has(featText) {
			parenDepth = max(parenDepth-1, 0)
		} else if breaks.has(featText) && parenDepth == 0 {
			segment++
		}
	}
	if len(p.tokens) == 0 {
		return fmt.Errorf("no tokens in sentence")
	}
	return nil
}

func (t *tables) isDimension(tok string) bool {
	l := pyLower(tok)
	if t.dimensions.has(l) {
		return true
	}
	if strings.Contains(tok, "-") {
		parts := strings.Split(l, "-")
		if t.dimensions.has(parts[len(parts)-1]) {
			return true
		}
	}
	return false
}

func (t *tables) wordShape(tok string) string {
	normalised := removeAccents(tok)
	var b strings.Builder
	for _, r := range normalised {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteByte('x')
		case r >= 'A' && r <= 'Z':
			b.WriteByte('X')
		case r >= '0' && r <= '9':
			b.WriteByte('d')
		default:
			b.WriteRune(r)
		}
	}
	// Collapse a run of four or more of one character to three.
	rs := []rune(b.String())
	var out []rune
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && rs[j] == rs[i] {
			j++
		}
		n := j - i
		if n >= 4 && rs[i] != '\n' {
			n = 3
		}
		for k := 0; k < n; k++ {
			out = append(out, rs[i])
		}
		i = j
	}
	return string(out)
}

func removeAccents(tok string) string {
	if pyIsASCII(tok) {
		return tok
	}
	var b strings.Builder
	for _, r := range norm.NFD.String(tok) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (p *preprocessor) isUnit(i int) bool {
	if p.disambiguator.isAmbiguous(i, "is_unit") {
		return p.disambiguator.doesFeatureApply(i, "is_unit")
	}
	text := p.tokens[i].featText
	return (p.t.singularUnits.has(text) || p.singularCustom.has(text)) && !p.t.lengthUnits.has(pyLower(text))
}

func (p *preprocessor) isSize(i int) bool {
	if p.disambiguator.isAmbiguous(i, "is_size") {
		return p.disambiguator.doesFeatureApply(i, "is_size")
	}
	return p.t.sizes.has(pyLower(p.tokens[i].featText))
}

func (p *preprocessor) isLengthUnit(i int) bool {
	tok := p.tokens[i].featText
	if tok == "in" {
		return i > 0 && p.tokens[i-1].featText == "!num"
	}
	return p.t.lengthUnits.has(pyLower(tok))
}

func (p *preprocessor) follows(i int, text string) bool {
	for _, t := range p.tokens[:i] {
		if t.featText == text {
			return true
		}
	}
	return false
}

func (p *preprocessor) lengthBucket() int {
	bucket := 1
	for _, b := range []int{2, 4, 8, 12, 16, 20, 32, 64} {
		if len(p.tokens) >= b {
			bucket = b
		}
	}
	return bucket
}

func (p *preprocessor) numberType(tok string) string {
	tok = pyLower(tok)
	switch {
	case p.t.stringNumbers.has(tok) || tok == "dozen":
		return "word"
	case strings.HasSuffix(tok, "x"):
		return "multiplier"
	case strings.Contains(sliceRunes(tok, 1, runeLen(tok)), "-"):
		return "range"
	case strings.Contains(tok, "#"):
		return "fraction"
	case strings.Contains(tok, "."):
		return "decimal"
	}
	return "integer"
}

func (p *preprocessor) commonFeatures(i int) *features {
	tok := p.tokens[i]
	f := newFeatures()
	f.set("bias", fs(""))
	f.set("pos", fs(tok.pos))
	f.set("stem", fs(tok.stem))
	f.set("is_punc", fb(tok.isPunc))
	f.set("is_dimension", fb(tok.isDim))
	f.set("word_shape", fs(tok.shape))
	f.set("ends_with_inch_symbol", fb(tok.endsInch))
	f.set("is_unit", fb(p.tokenIsUnit[i]))
	f.set("is_size", fb(p.isSize(i)))
	f.set("is_in_parens", fb(tok.parenDepth > 0))
	f.set("is_after_plus", fb(p.follows(i, "plus")))
	f.set("is_after_colon", fb(p.follows(i, ":")))
	f.set("is_length_unit", fb(p.isLengthUnit(i)))
	if tok.featText != tok.stem {
		f.set("token", fs(tok.featText))
	}
	if tok.featText == "!num" {
		f.set("number_type", fs(p.numberType(tok.text)))
	}
	if tok.featText != "!num" && runeLen(tok.featText) >= 4 {
		f.set("prefix_3", fs(pyLower(firstRunes(tok.featText, 3))))
		f.set("suffix_3", fs(pyLower(lastRunes(tok.featText, 3))))
	}
	f.merge(p.structure.tokenFeatures(i))
	return f
}

var contextFeatures = newSet("after_sentence_split", "dimensional_phrase", "ends_with_inch_symbol", "example_phrase",
	"is_after_plus", "is_dimension", "is_in_parens", "is_length_unit", "is_punc", "is_size", "is_unit", "mip_end",
	"mip_start", "number_type", "pos", "stem", "within_mip", "within_mip_clause_-1", "within_mip_clause_-2",
	"within_mip_clause_0", "word_shape")

var contextOffsets = []struct {
	offset int
	prefix string
}{{-3, "prev3_"}, {-2, "prev2_"}, {-1, "prev_"}, {1, "next_"}, {2, "next2_"}, {3, "next3_"}}

// sentenceFeatures gives the features of every token, as the model reads them.
func (p *preprocessor) sentenceFeatures() []*features {
	n := len(p.tokens)
	tags := make([]string, 0, n+6)
	tags = append(tags, "<BOS>", "<BOS>", "<BOS>")
	for _, t := range p.tokens {
		tags = append(tags, t.pos)
	}
	tags = append(tags, "<EOS>", "<EOS>", "<EOS>")
	feats := make([]*features, n)
	for i := range p.tokens {
		feats[i] = p.commonFeatures(i)
	}
	orAny := false
	for _, t := range p.tokens {
		if orTokens.has(pyLower(t.featText)) {
			orAny = true
		}
	}
	whole := newFeatures()
	whole.set("sentence_length", fs(strconv.Itoa(p.lengthBucket())))
	whole.set("starts_with_qty", fb(p.tokens[0].featText == "!num"))
	whole.set("starts_with_unit", fb(p.tokenIsUnit[0]))
	whole.set("has_or", fb(orAny))
	for i, f := range feats {
		stemV, _ := f.get("stem")
		prevStem := "<BOS>"
		prevNum := false
		if i > 0 {
			ps, _ := feats[i-1].get("stem")
			prevStem = ps.s
			prevNum = ps.s == "!num"
		}
		f.set("prev_stem+stem", fs(prevStem+"+"+stemV.s))
		isUnit, _ := f.get("is_unit")
		f.set("is_unit+prev_num", fs(isUnit.pyString()+"+"+pyBool(prevNum)))
		pos, _ := f.get("pos")
		seg, _ := f.get("segment")
		f.set("pos+segment", fs(pos.s+"+"+seg.pyString()))
		if i < n-1 && stemV.s == "!num" {
			nt, _ := f.get("number_type")
			nu, _ := feats[i+1].get("is_unit")
			f.set("number_type+next_is_unit", fs(nt.pyString()+"+"+nu.pyString()))
		}
		f.set("pos_ngram_centered", fs(strings.Join(tags[i+2:i+5], "+")))
		f.merge(whole)
	}
	type kv struct {
		k string
		v fval
	}
	ctx := make([][]kv, n)
	for i, f := range feats {
		for _, k := range f.keys {
			if contextFeatures.has(k) {
				ctx[i] = append(ctx[i], kv{k, f.vals[k]})
			}
		}
	}
	for i, f := range feats {
		for _, co := range contextOffsets {
			j := i + co.offset
			if j >= 0 && j < n {
				for _, c := range ctx[j] {
					if c.k == "word_shape" && (co.offset > 1 || co.offset < -1) {
						continue
					}
					f.set(co.prefix+c.k, c.v)
				}
			}
			var ngram []string
			if co.offset < 0 {
				ngram = tags[i+co.offset+3 : i+4]
			} else {
				ngram = tags[i+3 : i+co.offset+4]
			}
			bos, eos := 0, 0
			for _, t := range ngram {
				if t == "<BOS>" {
					bos++
				} else if t == "<EOS>" {
					eos++
				}
			}
			if bos < 2 && eos < 2 {
				f.set(co.prefix+"pos_ngram", fs(strings.Join(ngram, "+")))
			}
		}
	}
	return feats
}
