// Package nlp is a Go port of the English parser in ingredient-parser-nlp
// 2.10.0 (MIT, by Tom Strange), the library that Mealie's "nlp" parser
// runs. It labels each word of an ingredient sentence with a trained
// conditional random field and builds the quantity, unit, name and notes
// from the labels. Its output matches the Python library's on the golden
// corpus in testdata.
package nlp

import (
	"errors"
	"sync"
)

// Options are the parser's settings. The zero value is what Mealie uses.
type Options struct {
	// CustomUnits are units that the parser does not know, such as a
	// group's own units. Where two have the same plural or singular, the
	// later one wins, as in the Python dict that Mealie builds.
	CustomUnits []CustomUnit
}

// CustomUnit is a unit's plural and singular, such as "tbsps" and "tbsp".
type CustomUnit struct {
	Plural   string
	Singular string
}

// Parser parses ingredient sentences. It is safe for concurrent use.
type Parser struct {
	t      *tables
	tagger *posTagger
	model  *crf
}

var (
	parserOnce sync.Once
	parserVal  *Parser
	parserErr  error
)

// Load returns the parser, reading its model the first time.
func Load() (*Parser, error) {
	parserOnce.Do(func() {
		var p Parser
		var err error
		if p.t, err = loadTables(); err != nil {
			parserErr = err
			return
		}
		if p.tagger, err = loadTagger(); err != nil {
			parserErr = err
			return
		}
		if p.model, err = loadCRF(); err != nil {
			parserErr = err
			return
		}
		parserVal = &p
	})
	return parserVal, parserErr
}

// ErrEmpty is the error for an empty sentence.
var ErrEmpty = errors.New("cannot parse an empty sentence")

// Labelled is a sentence's tokens and the label the model gave each one.
type Labelled struct {
	Tokens []string
	POS    []string
	Labels []string
	Scores []float64
	// Features is each token's features, as the model reads them.
	Features [][]string
}

// Label runs the model on a sentence without building the parts.
func (p *Parser) Label(sentence string, opts Options) (*Labelled, error) {
	l, _, err := p.label(sentence, opts)
	return l, err
}

func (p *Parser) label(sentence string, opts Options) (*Labelled, *preprocessor, error) {
	if sentence == "" {
		return nil, nil, ErrEmpty
	}
	pre, err := newPreprocessor(p.t, p.tagger, sentence, opts.CustomUnits)
	if err != nil {
		return nil, nil, err
	}
	feats := pre.sentenceFeatures()
	fstr := make([][]string, len(feats))
	for i, f := range feats {
		fstr[i] = f.strings()
	}
	labels, scores := p.model.tag(fstr, true)
	l := &Labelled{Labels: labels, Scores: scores, Features: fstr}
	for _, t := range pre.tokens {
		l.Tokens = append(l.Tokens, t.text)
		l.POS = append(l.POS, t.pos)
	}
	return l, pre, nil
}

// Parse parses one ingredient sentence.
func (p *Parser) Parse(sentence string, opts Options) (*Parsed, error) {
	l, pre, err := p.label(sentence, opts)
	if err != nil {
		return nil, err
	}
	tokens := make([]*labelledToken, len(pre.tokens))
	for i, t := range pre.tokens {
		tokens[i] = &labelledToken{index: t.index, text: t.text, pos: t.pos, label: l.Labels[i], score: l.Scores[i], plural: pre.singularised[t.index]}
	}
	// The library reverses the dict, so a later plural wins.
	reversed := make(map[string]string, len(opts.CustomUnits))
	for _, u := range dedupe(opts.CustomUnits) {
		reversed[u.Singular] = u.Plural
	}
	pp := &postprocessor{t: p.t, sentence: sentence, tokens: tokens, customUnits: reversed, volumetricSystem: "us_customary"}
	return pp.parse()
}

// dedupe keeps one entry per plural, the last one, in the place that the
// plural first had, as a Python dict does.
func dedupe(units []CustomUnit) []CustomUnit {
	pos := map[string]int{}
	var out []CustomUnit
	for _, u := range units {
		if i, ok := pos[u.Plural]; ok {
			out[i] = u
			continue
		}
		pos[u.Plural] = len(out)
		out = append(out, u)
	}
	return out
}
