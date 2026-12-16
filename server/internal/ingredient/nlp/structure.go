package nlp

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// disambiguator decides a feature for a word that is sometimes a unit and
// sometimes not, such as "clove", from the words around it.
type disambiguator struct {
	tokens []token
	plural map[int]bool
}

type disambiguationRule struct {
	before, after       int
	tokens              set
	applies             bool
	plural              *bool
	sameSegmentOnly     bool
	unambiguousAfterQty bool
}

var (
	ruleFalse = false
	rules     = map[[2]string]disambiguationRule{
		{"clove", "is_unit"}:  {20, 20, newSet("garlic"), true, nil, false, false},
		{"leaf", "is_unit"}:   {2, 2, newSet("gelatine"), true, nil, true, false},
		{"slab", "is_unit"}:   {0, 1, newSet("bacon"), false, &ruleFalse, true, false},
		{"rib", "is_unit"}:    {2, 2, newSet("celery"), true, nil, true, false},
		{"gram", "is_unit"}:   {0, 1, newSet("flour"), false, &ruleFalse, true, true},
		{"glass", "is_unit"}:  {0, 1, newSet("noodles"), false, &ruleFalse, true, false},
		{"stem", "is_unit"}:   {0, 1, newSet("ginger"), false, &ruleFalse, true, false},
		{"pound", "is_unit"}:  {0, 1, newSet("cake"), false, &ruleFalse, true, true},
		{"medium", "is_size"}: {0, 3, newSet("curry", "dry", "firm", "heat", "hot", "rare", "ripe", "roast", "strength"), false, &ruleFalse, true, false},
	}
)

func (d *disambiguator) rule(i int, feature string) *disambiguationRule {
	r, ok := rules[[2]string{pyLower(d.tokens[i].text), feature}]
	if !ok {
		return nil
	}
	if r.plural != nil && *r.plural != d.plural[i] {
		return nil
	}
	return &r
}

func (d *disambiguator) isAmbiguous(i int, feature string) bool {
	return d.rule(i, feature) != nil
}

func (d *disambiguator) doesFeatureApply(i int, feature string) bool {
	r := d.rule(i, feature)
	if r == nil {
		return true
	}
	if r.unambiguousAfterQty && i > 0 && d.tokens[i-1].featText == "!num" {
		return true
	}
	seg := d.tokens[i].segment
	lo := max(i-r.before, 0)
	hi := min(i+r.after+1, len(d.tokens))
	for j := lo; j < hi; j++ {
		if j == i {
			continue
		}
		if r.sameSegmentOnly && d.tokens[j].segment != seg {
			continue
		}
		if r.tokens.has(pyLower(d.tokens[j].text)) {
			return r.applies
		}
	}
	return !r.applies
}

// chunkNode is a leaf or a chunk in an NLTK chunk tree: its tag (a part
// of speech, or the chunk's label) and how many leaves it covers.
type chunkNode struct {
	tag    string
	leaves int
	chunk  bool
}

type chunkStage struct {
	label string
	re    *regexp.Regexp
}

// chunkParser is NLTK's RegexpParser for grammars of one rule per label.
type chunkParser []chunkStage

var tagCharRe = regexp.MustCompile(`\.`)

// tagPatternRe turns an NLTK tag pattern such as <NN.*|JJ>+ into a
// regular expression over a string of "<tag>" items.
func tagPatternRe(pattern string) string {
	pattern = strings.Join(strings.Fields(pattern), "")
	pattern = strings.ReplaceAll(pattern, "<", "(?:<(?:")
	pattern = strings.ReplaceAll(pattern, ">", ")>)")
	// An unescaped "." matches one character of a tag.
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' && i+1 < len(pattern) {
			b.WriteByte(c)
			b.WriteByte(pattern[i+1])
			i++
			continue
		}
		if c == '.' {
			b.WriteString(`[^\{\}<>]`)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func newChunkParser(stages ...[2]string) chunkParser {
	var p chunkParser
	for _, s := range stages {
		p = append(p, chunkStage{label: s[0], re: regexp.MustCompile(tagPatternRe(s[1]))})
	}
	return p
}

// parse chunks a sentence of part of speech tags. It returns the top
// level of the tree.
func (p chunkParser) parse(tags []string) []chunkNode {
	nodes := make([]chunkNode, len(tags))
	for i, t := range tags {
		nodes[i] = chunkNode{tag: t, leaves: 1}
	}
	for _, st := range p {
		var b strings.Builder
		starts := make([]int, len(nodes)+1)
		for i, n := range nodes {
			starts[i] = b.Len()
			b.WriteString("<" + n.tag + ">")
		}
		starts[len(nodes)] = b.Len()
		at := map[int]int{}
		for i, s := range starts {
			at[s] = i
		}
		matches := st.re.FindAllStringIndex(b.String(), -1)
		if len(matches) == 0 {
			continue
		}
		var next []chunkNode
		cur := 0
		for _, m := range matches {
			a, okA := at[m[0]]
			z, okZ := at[m[1]]
			if !okA || !okZ || z <= a {
				continue
			}
			next = append(next, nodes[cur:a]...)
			leaves := 0
			for _, n := range nodes[a:z] {
				leaves += n.leaves
			}
			next = append(next, chunkNode{tag: st.label, leaves: leaves, chunk: true})
			cur = z
		}
		next = append(next, nodes[cur:]...)
		nodes = next
	}
	return nodes
}

type indexedChunk struct {
	indices []int
	label   string
}

// subtreeIndices gives the leaf indices of each top level chunk with one
// of the labels.
func subtreeIndices(nodes []chunkNode, labels ...string) []indexedChunk {
	want := newSet(labels...)
	var out []indexedChunk
	leaf := 0
	for _, n := range nodes {
		if n.chunk && want.has(n.tag) {
			idx := make([]int, n.leaves)
			for k := range idx {
				idx[k] = leaf + k
			}
			out = append(out, indexedChunk{idx, n.tag})
		}
		leaf += n.leaves
	}
	return out
}

var (
	mipParser = newChunkParser(
		[2]string{"EMIP", `<NN.*|JJ.*|VB.*>+<,><NN.*|JJ.*|VB.*>+<,>?<CC><DT|NN.*|JJ.*|VB.*>*<NN.*>`},
		[2]string{"MIP", `<NN.*|JJ.*|VB.*>+<CC><DT|NN.*|JJ.*|VB.*>*<NN.*>`},
	)
	compoundParser = newChunkParser(
		[2]string{"CS_WU", `<CC><RB>?<CD|DT>+<RB>?<UNIT|SIZE>+`},
		[2]string{"CS_NU", `<CC><CD>+<NN.*|JJ.*>`},
		[2]string{"CS_HALF", `<CC><HALF>`},
	)
	exampleParser = newChunkParser(
		[2]string{"NP", `(<NN.*|JJ.*>+<,>?)*<CC|DT>?<NN.*|JJ.*>*<NN.*>`},
		[2]string{"EX", `<JJ.*>?<IN><NP>`},
	)
	dimensionalParser = newChunkParser(
		[2]string{"LENGTH", `<CD><LEN>`},
		[2]string{"PLENGTH", `<\(><LENGTH><\)>`},
		[2]string{"SLENGTH", `<SYM><LENGTH>`},
		[2]string{"DP", `<LENGTH><SLENGTH|PLENGTH>?<IN>?<DIM>*`},
	)
)

// structureFeatures are the features that come from the shape of the
// sentence: phrases with several ingredients, example phrases, sizes and
// the comma separated segments.
type structureFeatures struct {
	t           *tables
	tokens      []token
	units       set
	tokenIsUnit []bool
	candidateCC bool
	candidateIN bool
	mip         []*features
	split       []*features
	example     []*features
	dimensional []*features
	segment     []*features
	paren       []*features
}

func newStructureFeatures(t *tables, tokens []token, units set, tokenIsUnit []bool) *structureFeatures {
	s := &structureFeatures{t: t, tokens: tokens, units: units, tokenIsUnit: tokenIsUnit}
	for _, tok := range tokens {
		l := pyLower(tok.text)
		if tok.pos == "CC" && orTokens.has(l) {
			s.candidateCC = true
		}
		if tok.pos == "IN" && (l == "as" || l == "like" || l == "e.g.") {
			s.candidateIN = true
		}
	}
	s.mip = s.mipFeatures()
	s.split = s.sentenceSplitFeatures()
	s.example = s.examplePhraseFeatures()
	s.dimensional = s.dimensionalFeatures()
	s.segment = s.segmentFeatures()
	s.paren = s.parenFeatures()
	return s
}

func (s *structureFeatures) tokenFeatures(i int) *features {
	f := newFeatures()
	for _, part := range [][]*features{s.mip, s.split, s.example, s.dimensional, s.segment, s.paren} {
		f.merge(part[i])
	}
	return f
}

func ccIsNotOr(text, pos []string, indices []int) bool {
	for _, i := range indices {
		if pos[i] == "CC" {
			return !orTokens.has(pyLower(text[i]))
		}
	}
	return false
}

func (s *structureFeatures) mipFeatures() []*features {
	out := make([]*features, len(s.tokens))
	for i := range out {
		out[i] = newFeatures()
		out[i].set("mip_start", fb(false))
		out[i].set("mip_end", fb(false))
		out[i].set("within_mip", fb(false))
	}
	if !s.candidateCC {
		return out
	}
	text := make([]string, len(s.tokens))
	pos := make([]string, len(s.tokens))
	for i, t := range s.tokens {
		text[i], pos[i] = t.text, t.pos
	}
	for _, ch := range subtreeIndices(mipParser.parse(pos), "EMIP", "MIP") {
		indices := ch.indices
		if ccIsNotOr(text, pos, indices) {
			continue
		}
		first := pyLower(s.tokens[indices[0]].text)
		if s.units.has(first) || s.t.sizes.has(first) {
			indices = indices[1:]
		}
		if len(indices) == 0 {
			continue
		}
		if s.tokens[indices[0]].pos == "CC" {
			continue
		}
		clauses, boundaries := s.mipClauses(indices, ch.label)
		lens := make([]string, len(clauses))
		for k, c := range clauses {
			lens[k] = strconv.Itoa(len(c))
		}
		pattern := strings.Join(lens, "-")
		headStem := s.tokens[indices[len(indices)-1]].stem
		firstStem := s.tokens[indices[0]].stem
		clause := 0
		for k := len(indices) - 1; k >= 0; k-- {
			index := indices[k]
			f := out[index]
			f.set("mip_clause_pattern", fs(pattern))
			f.set("shared_head_stem", fs(headStem))
			f.set("shared_first_stem", fs(firstStem))
			f.set("within_mip", fb(true))
			if k == 0 {
				f.set("mip_start", fb(true))
			} else if k == len(indices)-1 {
				f.set("mip_end", fb(true))
			}
			if containsInt(boundaries, index) {
				clause--
				continue
			}
			f.set("mip_clause", fs(strconv.Itoa(clause)))
			c := clause
			if c < 0 {
				c += len(clauses)
			}
			f.set("clause_first_pos", fs(s.tokens[clauses[c][0]].pos))
		}
	}
	return out
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func (s *structureFeatures) mipClauses(indices []int, label string) ([][]int, []int) {
	var boundaries []int
	tags := make([]string, len(indices))
	for k, i := range indices {
		tags[k] = s.tokens[i].pos
	}
	find := func(tag string) {
		for k, t := range tags {
			if t == tag {
				boundaries = append(boundaries, indices[k])
				return
			}
		}
	}
	switch label {
	case "MIP":
		find("CC")
	case "EMIP":
		find(",")
		find("CC")
	}
	var clauses [][]int
	var cur []int
	for _, i := range indices {
		if containsInt(boundaries, i) {
			if len(cur) > 0 {
				clauses = append(clauses, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, i)
	}
	if len(cur) > 0 {
		clauses = append(clauses, cur)
	}
	return clauses, boundaries
}

func (s *structureFeatures) sentenceSplitFeatures() []*features {
	out := make([]*features, len(s.tokens))
	for i := range out {
		out[i] = newFeatures()
		out[i].set("after_sentence_split", fb(false))
	}
	if !s.candidateCC {
		return out
	}
	text := make([]string, len(s.tokens))
	pos := make([]string, len(s.tokens))
	for i, t := range s.tokens {
		l := pyLower(t.text)
		switch {
		case s.tokenIsUnit[t.index]:
			pos[i] = "UNIT"
		case s.t.sizes.has(l):
			pos[i] = "SIZE"
		case l == "half":
			pos[i] = "HALF"
		case strings.HasSuffix(l, "%"):
			pos[i] = "VB"
		default:
			pos[i] = t.pos
		}
		text[i] = t.featText
	}
	for _, ch := range subtreeIndices(compoundParser.parse(pos), "CS_WU", "CS_NU", "CS_HALF") {
		if ccIsNotOr(text, pos, ch.indices) {
			continue
		}
		split := ch.indices[0]
		// Python reads tokens[-1] when the split is at the start.
		bi := split - 1
		if bi < 0 {
			bi += len(s.tokens)
		}
		before := pyLower(s.tokens[bi].text)
		if split > 0 && (s.units.has(before) || s.t.sizes.has(before)) {
			continue
		}
		for _, f := range out[split:] {
			f.set("after_sentence_split", fb(true))
		}
	}
	return out
}

func (s *structureFeatures) examplePhraseFeatures() []*features {
	out := make([]*features, len(s.tokens))
	for i := range out {
		out[i] = newFeatures()
		out[i].set("example_phrase", fb(false))
	}
	if !s.candidateIN {
		return out
	}
	pos := make([]string, len(s.tokens))
	for i, t := range s.tokens {
		pos[i] = t.pos
	}
	type tp struct{ text, pos string }
	isStartIN := func(x tp) bool {
		return x.pos == "IN" && (x.text == "AS" || x.text == "LIKE" || x.text == "E.G.")
	}
	for _, ch := range subtreeIndices(exampleParser.parse(pos), "EX") {
		phrase := make([]tp, len(ch.indices))
		for k, i := range ch.indices {
			phrase[k] = tp{strings.ToUpper(s.tokens[i].text), s.tokens[i].pos}
		}
		var indices []int
		switch {
		case len(phrase) >= 2 && phrase[0] == tp{"SUCH", "JJ"} && phrase[1] == tp{"AS", "IN"}:
			indices = ch.indices
		case isStartIN(phrase[0]):
			indices = ch.indices
		case phrase[0].pos == "JJ" && len(phrase) > 1 && isStartIN(phrase[1]):
			indices = ch.indices[1:]
		}
		for _, i := range indices {
			out[i].set("example_phrase", fb(true))
		}
	}
	return out
}

func (s *structureFeatures) dimensionalFeatures() []*features {
	out := make([]*features, len(s.tokens))
	for i := range out {
		out[i] = newFeatures()
	}
	pos := make([]string, len(s.tokens))
	hasLen := false
	for i, t := range s.tokens {
		l := pyLower(t.text)
		switch {
		case s.t.lengthUnits.has(l) && t.pos != "IN":
			pos[i] = "LEN"
			hasLen = true
		case s.t.dimensions.has(l):
			pos[i] = "DIM"
		default:
			pos[i] = t.pos
		}
	}
	if !hasLen {
		return out
	}
	for _, ch := range subtreeIndices(dimensionalParser.parse(pos), "DP") {
		for _, i := range ch.indices {
			out[i].set("dimensional_phrase", fb(true))
		}
	}
	return out
}

func (s *structureFeatures) segmentFeatures() []*features {
	members := map[int][]int{}
	for _, t := range s.tokens {
		if !breaks.has(t.text) {
			members[t.segment] = append(members[t.segment], t.index)
		}
	}
	last := 0
	for k := range members {
		if k > last {
			last = k
		}
	}
	keys := make([]int, 0, len(members))
	for k := range members {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	out := make([]*features, len(s.tokens))
	for i, t := range s.tokens {
		f := newFeatures()
		out[i] = f
		f.set("segment", fs(strconv.Itoa(min(t.segment, 3))))
		f.set("segment_from_end", fs(strconv.Itoa(min(last-t.segment, 2))))
		if breaks.has(t.text) {
			f.set("segment_position", fs("SEP"))
			continue
		}
		m := members[t.segment]
		var position string
		switch {
		case len(m) == 1:
			position = "ONLY"
		case t.index == m[0]:
			position = "FIRST"
		case t.index == m[len(m)-1]:
			position = "LAST"
		default:
			position = "MID"
		}
		f.set("segment_position", fs(position))
		if len(m) > 1 {
			switch {
			case len(m) == 2:
				f.set("segment_length", fs("2"))
			case len(m) <= 4:
				f.set("segment_length", fs("3-4"))
			default:
				f.set("segment_length", fs("5+"))
			}
		}
		f.set("segment_starts_with_qty", fb(s.tokens[m[0]].featText == "!num"))
		if t.segment > 0 {
			earlier := false
			for prev := 0; prev < t.segment; prev++ {
				for _, idx := range members[prev] {
					if s.tokens[idx].featText == "!num" {
						earlier = true
						break
					}
				}
			}
			f.set("qty_in_earlier_segment", fb(earlier))
		}
	}
	return out
}

func (s *structureFeatures) parenFeatures() []*features {
	var in []int
	for _, t := range s.tokens {
		if t.parenDepth > 0 && !openBracket.has(t.text) && !closeBracket.has(t.text) {
			in = append(in, t.index)
		}
	}
	out := make([]*features, len(s.tokens))
	for i := range out {
		out[i] = newFeatures()
	}
	if len(in) == 0 {
		return out
	}
	spanOf := map[int][]int{}
	for _, span := range groupConsecutive(in) {
		for _, idx := range span {
			spanOf[idx] = span
		}
	}
	for i, t := range s.tokens {
		if span, ok := spanOf[t.index]; ok {
			out[i].set("paren_first_pos", fs(s.tokens[span[0]].pos))
		}
	}
	return out
}

// groupConsecutive splits sorted indices into runs of consecutive values.
func groupConsecutive(idx []int) [][]int {
	var out [][]int
	for i, v := range idx {
		if i == 0 || v-idx[i-1] != 1 {
			out = append(out, []int{v})
			continue
		}
		out[len(out)-1] = append(out[len(out)-1], v)
	}
	return out
}
