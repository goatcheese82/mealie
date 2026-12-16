package nlp

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
)

// crf is the parser's trained conditional random field, with the Viterbi
// decoding and the marginals that ingredient-parser-nlp computes in NumPy.
type crf struct {
	labels      []string
	labelIdx    map[string]int
	emission    map[string][]float64 // feature: quantized weight per label
	transitions [][]float64          // quantized, previous label by label
	dqTrans     [][]float32
	scale       float32
	zeroOffset  float32
	mask        [][]bool

	bName, iName, nameSep, nameVar, nameMod int
	constraintsPossible                     bool
}

var prohibited = map[string][]string{
	"B_NAME_TOK": {"NAME_MOD", "NAME_VAR"},
	"I_NAME_TOK": {"NAME_MOD"},
	"NAME_MOD":   {"PURPOSE", "I_NAME_TOK", "UNIT", "QTY"},
	"NAME_SEP":   {"PURPOSE", "I_NAME_TOK", "NAME_SEP"},
	"NAME_VAR":   {"COMMENT", "PURPOSE", "I_NAME_TOK", "NAME_MOD", "UNIT", "QTY"},
	"QTY":        {"PURPOSE", "NAME_SEP"},
	"PURPOSE":    {"SIZE", "I_NAME_TOK", "B_NAME_TOK", "NAME_SEP", "NAME_MOD", "PREP", "UNIT", "NAME_VAR", "QTY"},
}

var (
	crfOnce sync.Once
	crfVal  *crf
	crfErr  error
)

func loadCRF() (*crf, error) {
	crfOnce.Do(func() {
		crfVal, crfErr = buildCRF()
	})
	return crfVal, crfErr
}

func buildCRF() (*crf, error) {
	var raw struct {
		Attributes  map[string]int     `json:"attributes"`
		Labels      map[string]int     `json:"labels"`
		State       map[string]float64 `json:"state_features"`
		Transitions map[string]float64 `json:"transitions"`
		Scale       float64            `json:"quantization_scale"`
		ZeroOffset  float64            `json:"quantization_zero_offset"`
	}
	if err := readGz("model.en.json.gz", &raw); err != nil {
		return nil, fmt.Errorf("nlp model: %w", err)
	}
	n := len(raw.Labels)
	m := &crf{
		labels:     make([]string, n),
		labelIdx:   raw.Labels,
		emission:   make(map[string][]float64, len(raw.Attributes)),
		scale:      float32(raw.Scale),
		zeroOffset: float32(raw.ZeroOffset),
	}
	for l, i := range raw.Labels {
		m.labels[i] = l
	}
	for feat, w := range raw.State {
		f, l, ok := strings.Cut(feat, "\x1f")
		if !ok {
			return nil, fmt.Errorf("nlp model: bad state feature %q", feat)
		}
		row := m.emission[f]
		if row == nil {
			row = make([]float64, n)
			m.emission[f] = row
		}
		row[raw.Labels[l]] = w
	}
	m.transitions = make([][]float64, n)
	m.dqTrans = make([][]float32, n)
	m.mask = make([][]bool, n)
	for i := range m.transitions {
		m.transitions[i] = make([]float64, n)
		m.dqTrans[i] = make([]float32, n)
		m.mask[i] = make([]bool, n)
	}
	for feat, w := range raw.Transitions {
		a, b, _ := strings.Cut(feat, "\x1f")
		m.transitions[raw.Labels[a]][raw.Labels[b]] = w
	}
	for i := range m.transitions {
		for j := range m.transitions[i] {
			m.dqTrans[i][j] = m.dequantize(m.transitions[i][j])
		}
	}
	m.constraintsPossible = true
	for _, p := range []struct {
		name string
		dst  *int
	}{{"B_NAME_TOK", &m.bName}, {"I_NAME_TOK", &m.iName}, {"NAME_SEP", &m.nameSep}, {"NAME_VAR", &m.nameVar}, {"NAME_MOD", &m.nameMod}} {
		i, ok := m.labelIdx[p.name]
		if !ok {
			m.constraintsPossible = false
			continue
		}
		*p.dst = i
	}
	if m.constraintsPossible {
		for prev, cur := range prohibited {
			for _, c := range cur {
				m.mask[m.labelIdx[prev]][m.labelIdx[c]] = true
			}
		}
	}
	return m, nil
}

// dequantize is (float32(w) - zero_offset) / scale in float32, as NumPy
// computes it.
func (m *crf) dequantize(w float64) float32 {
	return (float32(w) - m.zeroOffset) / m.scale
}

// npLogAddExp is NumPy's logaddexp.
func npLogAddExp(x, y float64) float64 {
	if x == y {
		return x + math.Ln2
	}
	tmp := x - y
	if tmp > 0 {
		return x + math.Log1p(math.Exp(-tmp))
	} else if tmp <= 0 {
		return y + math.Log1p(math.Exp(tmp))
	}
	return tmp
}

type sequence struct {
	labels    []string
	scores    []float64
	marginals [][]float64
}

// predict decodes the best label sequence for the token features.
func (m *crf) predict(feats [][]string, constrain bool) *sequence {
	n := len(m.labels)
	T := len(feats)
	state := make([][]float64, T)
	for t, fset := range feats {
		row := make([]float64, n)
		for _, f := range fset {
			if w, ok := m.emission[f]; ok {
				for j := range row {
					row[j] += w[j]
				}
			}
		}
		state[t] = row
	}
	constrain = constrain && m.constraintsPossible
	hasB := make([][]bool, T)
	hasStart := make([][]bool, T)
	lattice := make([][]float64, T)
	back := make([][]int, T)
	for t := range lattice {
		hasB[t] = make([]bool, n)
		hasStart[t] = make([]bool, n)
		lattice[t] = make([]float64, n)
		back[t] = make([]int, n)
	}
	copy(lattice[0], state[0])
	if constrain {
		lattice[0][m.iName] = math.Inf(-1)
		lattice[0][m.nameSep] = math.Inf(-1)
		hasB[0][m.bName] = true
		hasStart[0][m.bName] = true
		hasStart[0][m.nameMod] = true
		hasStart[0][m.nameVar] = true
	}
	cand := make([][]float64, n)
	for i := range cand {
		cand[i] = make([]float64, n)
	}
	for t := 1; t < T; t++ {
		for i := 0; i < n; i++ {
			for j := 0; j < n; j++ {
				v := lattice[t-1][i] + m.transitions[i][j] + state[t][j]
				if constrain {
					if m.mask[i][j] ||
						(j == m.iName && !hasB[t-1][i]) ||
						(j == m.nameSep && !hasStart[t-1][i]) {
						v = math.Inf(-1)
					}
				}
				cand[i][j] = v
			}
		}
		for j := 0; j < n; j++ {
			best := 0
			for i := 1; i < n; i++ {
				if cand[i][j] > cand[best][j] {
					best = i
				}
			}
			lattice[t][j] = cand[best][j]
			back[t][j] = best
		}
		if constrain {
			for j := 0; j < n; j++ {
				hasB[t][j] = hasB[t-1][back[t][j]]
				hasStart[t][j] = hasStart[t-1][back[t][j]]
			}
			hasB[t][m.bName] = true
			hasB[t][m.nameSep] = false
			hasStart[t][m.bName] = true
			hasStart[t][m.nameMod] = true
			hasStart[t][m.nameVar] = true
		}
	}
	idx := make([]int, T)
	best := 0
	for j := 1; j < n; j++ {
		if lattice[T-1][j] > lattice[T-1][best] {
			best = j
		}
	}
	idx[T-1] = best
	for t := T - 2; t >= 0; t-- {
		idx[t] = back[t+1][idx[t+1]]
	}
	seq := &sequence{labels: make([]string, T), scores: make([]float64, T)}
	seq.marginals = m.marginals(state)
	for t, j := range idx {
		seq.labels[t] = m.labels[j]
		seq.scores[t] = seq.marginals[t][j]
	}
	return seq
}

func (m *crf) marginals(state [][]float64) [][]float64 {
	n := len(m.labels)
	T := len(state)
	dq := make([][]float32, T)
	for t := range state {
		dq[t] = make([]float32, n)
		for j := range state[t] {
			dq[t][j] = m.dequantize(state[t][j])
		}
	}
	alpha := make([][]float64, T)
	beta := make([][]float64, T)
	for t := range alpha {
		alpha[t] = make([]float64, n)
		beta[t] = make([]float64, n)
	}
	for j := 0; j < n; j++ {
		alpha[0][j] = float64(dq[0][j])
	}
	for t := 1; t < T; t++ {
		for j := 0; j < n; j++ {
			acc := alpha[t-1][0] + float64(m.dqTrans[0][j])
			for i := 1; i < n; i++ {
				acc = npLogAddExp(acc, alpha[t-1][i]+float64(m.dqTrans[i][j]))
			}
			alpha[t][j] = acc + float64(dq[t][j])
		}
	}
	for t := T - 2; t >= 0; t-- {
		for i := 0; i < n; i++ {
			term := func(j int) float64 {
				return float64(m.dqTrans[i][j]+dq[t+1][j]) + beta[t+1][j]
			}
			acc := term(0)
			for j := 1; j < n; j++ {
				acc = npLogAddExp(acc, term(j))
			}
			beta[t][i] = acc
		}
	}
	logZ := alpha[T-1][0]
	for j := 1; j < n; j++ {
		logZ = npLogAddExp(logZ, alpha[T-1][j])
	}
	out := make([][]float64, T)
	for t := range out {
		out[t] = make([]float64, n)
		for j := 0; j < n; j++ {
			out[t][j] = math.Exp(alpha[t][j] + beta[t][j] - logZ)
		}
	}
	return out
}

func (s *sequence) marginal(m *crf, label string, t int) float64 {
	return s.marginals[t][m.labelIdx[label]]
}

// tag labels a sentence from its token features, as tag_from_features.
func (m *crf) tag(feats [][]string, expectName bool) ([]string, []float64) {
	seq := m.predict(feats, true)
	anyName := false
	for _, l := range seq.labels {
		if strings.Contains(l, "NAME") {
			anyName = true
		}
	}
	_, combined := m.labelIdx["NAME"]
	_, hasB := m.labelIdx["B_NAME_TOK"]
	trainedCombined := combined && !hasB
	if expectName && !anyName && !trainedCombined {
		m.guessName(seq)
	}
	m.fixInvalidSequence(seq)
	return seq.labels, seq.scores
}

func (m *crf) guessName(seq *sequence) {
	type cand struct {
		score float64
		label string
	}
	cands := map[int]cand{}
	var keys []int
	for i := range seq.labels {
		var best cand
		for k, l := range []string{"B_NAME_TOK", "I_NAME_TOK", "NAME_VAR", "NAME_MOD", "NAME_SEP"} {
			s := seq.marginal(m, l, i)
			if k == 0 || s > best.score {
				best = cand{s, l}
			}
		}
		if best.score > 0.15 {
			cands[i] = best
			keys = append(keys, i)
		}
	}
	if len(keys) == 0 {
		return
	}
	groups := groupConsecutive(keys)
	longest := groups[0]
	for _, g := range groups[1:] {
		if len(g) > len(longest) {
			longest = g
		}
	}
	for _, i := range longest {
		seq.labels[i] = cands[i].label
		seq.scores[i] = cands[i].score
	}
}

func indicesOf(labels []string, pred func(string) bool) []int {
	var out []int
	for i, l := range labels {
		if pred(l) {
			out = append(out, i)
		}
	}
	return out
}

func is(label string) func(string) bool {
	return func(l string) bool { return l == label }
}

func (m *crf) fixInvalidSequence(seq *sequence) {
	varGroups := groupConsecutive(indicesOf(seq.labels, is("NAME_VAR")))
	if len(varGroups) == 1 {
		m.fixSingleNameVarGroup(seq)
	} else if len(varGroups) > 1 {
		for k := 0; k+1 < len(varGroups); k++ {
			last := varGroups[len(varGroups)-1][len(varGroups[len(varGroups)-1])-1]
			hasB := false
			for _, l := range seq.labels[last:] {
				if l == "B_NAME_TOK" {
					hasB = true
				}
			}
			if !hasB {
				m.fixTrailingNameVarGroup(seq)
			}
		}
	}
	// The NAME_MOD checks only log in the library.
}

type altSeq struct {
	labels []string
	scores []float64
}

func (s *sequence) alt() altSeq {
	return altSeq{append([]string(nil), s.labels...), append([]float64(nil), s.scores...)}
}

func (m *crf) setAlt(a altSeq, seq *sequence, i int, label string) {
	a.labels[i] = label
	a.scores[i] = seq.marginal(m, label, i)
}

// pickBest keeps the alternative with the highest total score; the first
// one wins a tie, as Python's stable sort does.
func pickBest(seq *sequence, alts []altSeq) {
	if len(alts) == 0 {
		return
	}
	best := 0
	bestSum := pySum(alts[0].scores)
	for k := 1; k < len(alts); k++ {
		if s := pySum(alts[k].scores); s > bestSum {
			best, bestSum = k, s
		}
	}
	seq.labels = alts[best].labels
	seq.scores = alts[best].scores
}

func (m *crf) fixSingleNameVarGroup(seq *sequence) {
	var alts []altSeq
	labels := seq.labels
	for _, g := range groupConsecutive(indicesOf(labels, is("NAME_VAR"))) {
		a := seq.alt()
		for k, idx := range g {
			if k == 0 {
				m.setAlt(a, seq, idx, "B_NAME_TOK")
			} else {
				m.setAlt(a, seq, idx, "I_NAME_TOK")
			}
		}
		next := g[len(g)-1] + 1
		if next < len(labels) && labels[next] == "B_NAME_TOK" {
			m.setAlt(a, seq, next, "I_NAME_TOK")
		}
		alts = append(alts, a)
	}
	tokGroups := groupConsecutive(indicesOf(labels, func(l string) bool { return strings.Contains(l, "NAME_TOK") }))
	for gn, g := range tokGroups {
		lastGroup := gn == len(tokGroups)-1
		switch {
		case len(g) == 1 && lastGroup:
			continue
		case lastGroup:
			g = g[:len(g)-1]
			for k := range g {
				sub := g[:k+1]
				a := seq.alt()
				for _, idx := range sub {
					m.setAlt(a, seq, idx, "NAME_VAR")
				}
				end := sub[len(sub)-1] + 1
				m.setAlt(a, seq, end, "B_NAME_TOK")
				alts = append(alts, a)
			}
		default:
			a := seq.alt()
			for _, idx := range g {
				m.setAlt(a, seq, idx, "NAME_VAR")
			}
			alts = append(alts, a)
		}
	}
	pickBest(seq, alts)
}

func (m *crf) fixTrailingNameVarGroup(seq *sequence) {
	var alts []altSeq
	labels := seq.labels
	varGroups := groupConsecutive(indicesOf(labels, is("NAME_VAR")))
	tokIdx := indicesOf(labels, func(l string) bool { return strings.Contains(l, "NAME_TOK") })
	if len(tokIdx) == 0 {
		g := varGroups[len(varGroups)-1]
		rev := make([]int, len(g))
		for k := range g {
			rev[k] = g[len(g)-1-k]
		}
		for k := range rev {
			sub := rev[:k+1]
			a := seq.alt()
			for n := range sub {
				idx := sub[len(sub)-1-n]
				if n == 0 {
					m.setAlt(a, seq, idx, "B_NAME_TOK")
				} else {
					m.setAlt(a, seq, idx, "I_NAME_TOK")
				}
			}
			alts = append(alts, a)
		}
	} else {
		maxTok := tokIdx[len(tokIdx)-1]
		var after []int
		for i, l := range labels {
			if (l == "NAME_VAR" || l == "NAME_SEP") && i > maxTok {
				after = append(after, i)
			}
		}
		if len(after) > 0 {
			a := seq.alt()
			for _, idx := range after {
				a.labels[idx], a.scores[idx] = m.bestExcluding(seq, idx, newSet("NAME_VAR", "NAME_SEP", "NAME_MOD"))
			}
			alts = append(alts, a)
		}
	}
	pickBest(seq, alts)
}

// bestExcluding is the label with the highest marginal at t that is not
// excluded.
func (m *crf) bestExcluding(seq *sequence, t int, excluded set) (string, float64) {
	row := seq.marginals[t]
	order := make([]int, len(row))
	for i := range order {
		order[i] = i
	}
	// np.argsort then flip: highest first, and among equal values the
	// higher index first.
	sort.SliceStable(order, func(a, b int) bool {
		if row[order[a]] != row[order[b]] {
			return row[order[a]] > row[order[b]]
		}
		return order[a] > order[b]
	})
	for _, i := range order {
		if excluded.has(m.labels[i]) {
			continue
		}
		return m.labels[i], row[i]
	}
	return seq.labels[t], seq.scores[t]
}
