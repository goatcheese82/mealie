package nlp

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// posTagger is NLTK's averaged perceptron part of speech tagger, with the
// parser's own tag dictionary on top, as ingredient-parser-nlp runs it.
type posTagger struct {
	tags    []string
	tagdict map[string]string
	weights map[string][]float64
}

var (
	taggerOnce sync.Once
	taggerVal  *posTagger
	taggerErr  error
)

func loadTagger() (*posTagger, error) {
	taggerOnce.Do(func() {
		taggerVal, taggerErr = buildTagger()
	})
	return taggerVal, taggerErr
}

func buildTagger() (*posTagger, error) {
	var raw struct {
		Classes []string                      `json:"classes"`
		Tagdict map[string]string             `json:"tagdict"`
		Weights map[string]map[string]float64 `json:"weights"`
	}
	if err := readGz("tagger.en.json.gz", &raw); err != nil {
		return nil, fmt.Errorf("nlp tagger: %w", err)
	}
	var extra map[string]string
	if err := readGz("ingredient_tagdict.json.gz", &extra); err != nil {
		return nil, fmt.Errorf("nlp tagdict: %w", err)
	}
	tags := append([]string(nil), raw.Classes...)
	sort.Sort(sort.Reverse(sort.StringSlice(tags)))
	idx := make(map[string]int, len(tags))
	for i, t := range tags {
		idx[t] = i
	}
	p := &posTagger{tags: tags, tagdict: raw.Tagdict, weights: make(map[string][]float64, len(raw.Weights))}
	for k, v := range extra {
		p.tagdict[k] = v
	}
	for feat, ws := range raw.Weights {
		row := make([]float64, len(tags))
		for tag, w := range ws {
			row[idx[tag]] = w
		}
		p.weights[feat] = row
	}
	return p, nil
}

// normalize is the tagger's word normalisation.
func (p *posTagger) normalize(token string) string {
	if strings.Contains(token, "-") && !strings.HasPrefix(token, "-") {
		return "!HYPHEN"
	}
	if pyStrIsDigit(token) && runeLen(token) == 4 {
		return "!YEAR"
	}
	if token != "" && pyIsDigit([]rune(token)[0]) {
		return "!DIGITS"
	}
	return pyLower(token)
}

// tag gives each token its part of speech.
func (p *posTagger) tag(tokens []string) []string {
	out := make([]string, 0, len(tokens))
	prev, prev2 := "-START-", "-START2-"
	context := make([]string, 0, len(tokens)+4)
	context = append(context, "-START-", "-START2-")
	for _, w := range tokens {
		context = append(context, p.normalize(w))
	}
	context = append(context, "-END-", "-END2-")
	for i, token := range tokens {
		tag := p.tagdict[token]
		if tag == "" {
			tag = p.predict(p.features(i, token, context, prev, prev2))
		}
		out = append(out, tag)
		prev2 = prev
		prev = tag
	}
	return out
}

func (p *posTagger) features(i int, token string, context []string, prev, prev2 string) []string {
	i += 2
	pref1 := ""
	if token != "" {
		pref1 = "i pref1 " + firstRunes(token, 1)
	}
	return []string{
		"bias",
		"i suffix " + lastRunes(token, 3),
		pref1,
		"i-1 tag " + prev,
		"i-2 tag " + prev2,
		"i tag+i-2 tag " + prev + " " + prev2,
		"i word " + context[i],
		"i-1 tag+i word " + prev + " " + context[i],
		"i-1 word " + context[i-1],
		"i-1 suffix " + lastRunes(context[i-1], 3),
		"i-2 word " + context[i-2],
		"i+1 word " + context[i+1],
		"i+1 suffix " + lastRunes(context[i+1], 3),
		"i+2 word " + context[i+2],
	}
}

func (p *posTagger) predict(features []string) string {
	scores := make([]float64, len(p.tags))
	for _, f := range features {
		row, ok := p.weights[f]
		if !ok {
			continue
		}
		for j, w := range row {
			scores[j] += w
		}
	}
	best := 0
	for j, s := range scores {
		if s > scores[best] {
			best = j
		}
	}
	return p.tags[best]
}
