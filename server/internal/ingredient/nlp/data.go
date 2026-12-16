package nlp

import (
	"compress/gzip"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/dlclark/regexp2"
)

// The data files come from ingredient-parser-nlp 2.10.0 (MIT) and from
// NLTK's English averaged perceptron tagger (MIT). NOTICE.md says where
// each one comes from and how to make it again.
//
//go:embed data/*.json.gz
var dataFS embed.FS

func readGz(name string, v any) error {
	f, err := dataFS.Open("data/" + name)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer zr.Close()
	b, err := io.ReadAll(zr)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

type regexDef struct {
	Pattern    string `json:"pattern"`
	Verbose    bool   `json:"verbose"`
	IgnoreCase bool   `json:"ignorecase"`
}

type replacementDef struct {
	Pattern     string `json:"pattern"`
	IgnoreCase  bool   `json:"ignorecase"`
	Replacement string `json:"replacement"`
}

type constantsFile struct {
	Units                    map[string]string            `json:"units"`
	UnitsRindex              map[string]string            `json:"units_rindex"`
	FlattenedUnits           []string                     `json:"flattened_units"`
	Sizes                    []string                     `json:"sizes"`
	StringNumbers            [][2]string                  `json:"string_numbers"`
	UnicodeFractions         [][2]string                  `json:"unicode_fractions"`
	StopWords                []string                     `json:"stop_words"`
	ApproximatePrefixes      []string                     `json:"approximate_prefixes"`
	ApproximateSuffixes      [][]string                   `json:"approximate_suffixes"`
	SingularTokens           []string                     `json:"singular_tokens"`
	PreparedIngredientTokens [][]string                   `json:"prepared_ingredient_tokens"`
	UnitSynonyms             [][]string                   `json:"unit_synonyms"`
	LengthUnits              []string                     `json:"length_units"`
	Dimensions               []string                     `json:"dimensions"`
	IndefiniteQuantifiers    []string                     `json:"indefinite_quantifiers"`
	VolumetricAlternatives   map[string]map[string]string `json:"volumetric_alternatives"`
	MisinterpretedUnits      []string                     `json:"misinterpreted_units"`
	UnitReplacements         []replacementDef             `json:"unit_replacements"`
	Regexes                  map[string]regexDef          `json:"regexes"`
	Pint                     struct {
		Units    map[string]string `json:"units"`
		Prefixes [][2]string       `json:"prefixes"`
		Suffixes [][2]string       `json:"suffixes"`
	} `json:"pint"`
}

type unitReplacement struct {
	re          *regexp2.Regexp
	replacement string
}

// tables holds the word lists and patterns that the parser reads.
type tables struct {
	units          map[string]string
	unitsRindex    map[string]string
	flattenedUnits set
	sizes          set
	stringNumbers  set
	numberRegexes  []unitReplacement
	unicodeFracs   [][2]string
	stopWords      set
	approxPrefixes set
	approxSuffixes [][]string
	singularTokens set
	preparedTokens [][]string
	unitSynonyms   []set
	lengthUnits    set
	dimensions     set
	indefinite     set
	volumetricAlts map[string]map[string]string
	misinterpreted set
	unitReplace    []unitReplacement
	singularUnits  set
	re             map[string]*regexp2.Regexp
	pintUnits      map[string]string
	pintPrefixes   [][2]string
	pintSuffixes   [][2]string
}

type set map[string]struct{}

func newSet(items ...string) set {
	s := make(set, len(items))
	for _, it := range items {
		s[it] = struct{}{}
	}
	return s
}

func (s set) has(k string) bool {
	_, ok := s[k]
	return ok
}

var (
	tablesOnce sync.Once
	tbl        *tables
	tablesErr  error
)

func loadTables() (*tables, error) {
	tablesOnce.Do(func() {
		tbl, tablesErr = buildTables()
	})
	return tbl, tablesErr
}

func compile(pattern string, ignoreCase, verbose bool) (*regexp2.Regexp, error) {
	opts := regexp2.None
	if ignoreCase {
		opts |= regexp2.IgnoreCase
	}
	if verbose {
		opts |= regexp2.IgnorePatternWhitespace
	}
	return regexp2.Compile(pattern, opts)
}

func buildTables() (*tables, error) {
	var c constantsFile
	if err := readGz("constants.json.gz", &c); err != nil {
		return nil, fmt.Errorf("nlp constants: %w", err)
	}
	t := &tables{
		units:          c.Units,
		unitsRindex:    c.UnitsRindex,
		flattenedUnits: newSet(c.FlattenedUnits...),
		sizes:          newSet(c.Sizes...),
		unicodeFracs:   c.UnicodeFractions,
		stopWords:      newSet(c.StopWords...),
		approxPrefixes: newSet(c.ApproximatePrefixes...),
		approxSuffixes: c.ApproximateSuffixes,
		singularTokens: newSet(c.SingularTokens...),
		preparedTokens: c.PreparedIngredientTokens,
		lengthUnits:    newSet(c.LengthUnits...),
		dimensions:     newSet(c.Dimensions...),
		indefinite:     newSet(c.IndefiniteQuantifiers...),
		volumetricAlts: c.VolumetricAlternatives,
		misinterpreted: newSet(c.MisinterpretedUnits...),
		singularUnits:  set{},
		re:             map[string]*regexp2.Regexp{},
		pintUnits:      c.Pint.Units,
		pintPrefixes:   c.Pint.Prefixes,
		pintSuffixes:   c.Pint.Suffixes,
	}
	for _, v := range c.Units {
		t.singularUnits[v] = struct{}{}
	}
	t.stringNumbers = set{}
	for _, sn := range c.StringNumbers {
		t.stringNumbers[sn[0]] = struct{}{}
		re, err := compile(`\b(`+sn[0]+`)\b`, true, false)
		if err != nil {
			return nil, err
		}
		t.numberRegexes = append(t.numberRegexes, unitReplacement{re, sn[1]})
	}
	for _, s := range c.UnitSynonyms {
		t.unitSynonyms = append(t.unitSynonyms, newSet(s...))
	}
	for _, r := range c.UnitReplacements {
		re, err := compile(r.Pattern, r.IgnoreCase, false)
		if err != nil {
			return nil, err
		}
		t.unitReplace = append(t.unitReplace, unitReplacement{re, r.Replacement})
	}
	for name, r := range c.Regexes {
		re, err := compile(r.Pattern, r.IgnoreCase, r.Verbose)
		if err != nil {
			return nil, fmt.Errorf("nlp regex %s: %w", name, err)
		}
		t.re[name] = re
	}
	return t, nil
}
