package nlp

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
)

// goldenRecord is one line of the golden corpus that gen_golden.py writes
// from ingredient-parser-nlp.
type goldenRecord struct {
	Sentence string     `json:"sentence"`
	Units    string     `json:"units"`
	Tokens   []string   `json:"tokens"`
	POS      []string   `json:"pos"`
	Labels   []string   `json:"labels"`
	Scores   []float64  `json:"scores"`
	Features [][]string `json:"features"`
	Error    string     `json:"error"`
	Parsed   *struct {
		Name        []goldenText   `json:"name"`
		Size        *goldenText    `json:"size"`
		Preparation *goldenText    `json:"preparation"`
		Comment     *goldenText    `json:"comment"`
		Purpose     *goldenText    `json:"purpose"`
		Amount      []goldenAmount `json:"amount"`
	} `json:"parsed"`
}

type goldenText struct {
	Text          string  `json:"text"`
	Confidence    float64 `json:"confidence"`
	StartingIndex int     `json:"starting_index"`
}

type goldenAmount struct {
	Composite     []goldenAmount `json:"composite"`
	Join          string         `json:"join"`
	Subtractive   bool           `json:"subtractive"`
	Quantity      string         `json:"quantity"`
	QuantityMax   string         `json:"quantity_max"`
	Unit          string         `json:"unit"`
	UnitIsStr     bool           `json:"unit_is_str"`
	Text          string         `json:"text"`
	Confidence    float64        `json:"confidence"`
	StartingIndex int            `json:"starting_index"`
	Flags         []string       `json:"flags"`
}

// mealieUnits are the custom units that Mealie passes for its default
// English units, in the order it builds them.
func mealieUnits(t testing.TB) []CustomUnit {
	t.Helper()
	b, err := os.ReadFile("testdata/mealie_units.json")
	if err != nil {
		t.Fatal(err)
	}
	var pairs [][2]string
	if err := json.Unmarshal(b, &pairs); err != nil {
		t.Fatal(err)
	}
	out := make([]CustomUnit, len(pairs))
	for i, p := range pairs {
		out[i] = CustomUnit{Plural: p[0], Singular: p[1]}
	}
	return out
}

func readGolden(t testing.TB, path string) []goldenRecord {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		zr, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		r = zr
	}
	var out []goldenRecord
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var rec goldenRecord
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatal(err)
		}
		out = append(out, rec)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// scoreTol allows for the last bits of exp and log1p, which differ
// between Go and the C library that NumPy calls.
const scoreTol = 1e-9

// confTol allows a confidence rounded to six places to land on the
// other side of a rounding edge.
const confTol = 1.5e-6

func checkText(path string, want *goldenText, got *Text) string {
	switch {
	case want == nil && got == nil:
		return ""
	case want == nil || got == nil:
		return fmt.Sprintf("%s: want %v, got %v", path, want, got)
	}
	if want.Text != got.Text || want.StartingIndex != got.StartingIndex || math.Abs(want.Confidence-got.Confidence) > confTol {
		return fmt.Sprintf("%s: want %+v, got %+v", path, *want, *got)
	}
	return ""
}

func amountFlags(a *Amount) []string {
	var f []string
	for _, x := range []struct {
		name string
		on   bool
	}{{"APPROXIMATE", a.Approximate}, {"SINGULAR", a.Singular}, {"RANGE", a.Range}, {"MULTIPLIER", a.Multiplier}, {"PREPARED_INGREDIENT", a.PreparedIngredient}} {
		if x.on {
			f = append(f, x.name)
		}
	}
	return f
}

func quantityString(q Quantity) string {
	if q.Rat != nil {
		return "F:" + q.String()
	}
	return "S:" + q.Text
}

func checkAmount(path string, want goldenAmount, got *Amount) string {
	var diffs []string
	if want.Quantity != quantityString(got.Quantity) || want.QuantityMax != quantityString(got.QuantityMax) {
		diffs = append(diffs, fmt.Sprintf("quantity %s..%s, got %s..%s", want.Quantity, want.QuantityMax, quantityString(got.Quantity), quantityString(got.QuantityMax)))
	}
	if want.Unit != got.Unit || want.UnitIsStr == got.UnitKnown {
		diffs = append(diffs, fmt.Sprintf("unit %q (text %v), got %q (known %v)", want.Unit, want.UnitIsStr, got.Unit, got.UnitKnown))
	}
	if want.Text != got.Text || want.StartingIndex != got.StartingIndex || math.Abs(want.Confidence-got.Confidence) > confTol {
		diffs = append(diffs, fmt.Sprintf("text %q@%d %.6f, got %q@%d %.6f", want.Text, want.StartingIndex, want.Confidence, got.Text, got.StartingIndex, got.Confidence))
	}
	if !slices.Equal(want.Flags, amountFlags(got)) {
		diffs = append(diffs, fmt.Sprintf("flags %v, got %v", want.Flags, amountFlags(got)))
	}
	if len(diffs) == 0 {
		return ""
	}
	return path + ": " + strings.Join(diffs, "; ")
}

// compareGolden checks one record and returns what differs.
func compareGolden(p *Parser, rec goldenRecord, units []CustomUnit, withFeatures bool) []string {
	opts := Options{}
	if rec.Units == "mealie" {
		opts.CustomUnits = units
	}
	parsed, perr := p.Parse(rec.Sentence, opts)
	if rec.Error != "" || perr != nil {
		if (rec.Error != "") != (perr != nil) {
			return []string{fmt.Sprintf("error: want %q, got %v", rec.Error, perr)}
		}
		return nil
	}
	l, err := p.Label(rec.Sentence, opts)
	if err != nil {
		return []string{err.Error()}
	}
	var diffs []string
	if !slices.Equal(rec.Tokens, l.Tokens) {
		return []string{fmt.Sprintf("tokens: want %q, got %q", rec.Tokens, l.Tokens)}
	}
	if !slices.Equal(rec.POS, l.POS) {
		diffs = append(diffs, fmt.Sprintf("pos: want %v, got %v", rec.POS, l.POS))
	}
	if withFeatures && rec.Features != nil {
		for i := range rec.Features {
			got := append([]string(nil), l.Features[i]...)
			sort.Strings(got)
			if !slices.Equal(rec.Features[i], got) {
				diffs = append(diffs, fmt.Sprintf("features[%d] %q: missing %v, extra %v", i, rec.Tokens[i], setDiff(rec.Features[i], got), setDiff(got, rec.Features[i])))
			}
		}
	}
	if !slices.Equal(rec.Labels, l.Labels) {
		diffs = append(diffs, fmt.Sprintf("labels: want %v, got %v", rec.Labels, l.Labels))
		return diffs
	}
	for i := range rec.Scores {
		if math.Abs(rec.Scores[i]-l.Scores[i]) > scoreTol {
			diffs = append(diffs, fmt.Sprintf("score[%d]: want %v, got %v", i, rec.Scores[i], l.Scores[i]))
		}
	}
	want := rec.Parsed
	if len(want.Name) != len(parsed.Name) {
		diffs = append(diffs, fmt.Sprintf("names: want %+v, got %+v", want.Name, parsed.Name))
	} else {
		for i := range want.Name {
			if d := checkText(fmt.Sprintf("name[%d]", i), &want.Name[i], &parsed.Name[i]); d != "" {
				diffs = append(diffs, d)
			}
		}
	}
	for _, c := range []struct {
		path string
		want *goldenText
		got  *Text
	}{{"size", want.Size, parsed.Size}, {"preparation", want.Preparation, parsed.Preparation}, {"comment", want.Comment, parsed.Comment}, {"purpose", want.Purpose, parsed.Purpose}} {
		if d := checkText(c.path, c.want, c.got); d != "" {
			diffs = append(diffs, d)
		}
	}
	if len(want.Amount) != len(parsed.Amount) {
		diffs = append(diffs, fmt.Sprintf("amounts: want %d, got %d", len(want.Amount), len(parsed.Amount)))
		return diffs
	}
	for i, wa := range want.Amount {
		ga := parsed.Amount[i]
		path := fmt.Sprintf("amount[%d]", i)
		if (wa.Composite != nil) != (ga.Composite != nil) {
			diffs = append(diffs, path+": composite differs")
			continue
		}
		if ga.Composite != nil {
			c := ga.Composite
			if wa.Text != c.Text || wa.Join != c.Join || wa.Subtractive != c.Subtractive || wa.StartingIndex != c.StartingIndex || math.Abs(wa.Confidence-c.Confidence) > confTol {
				diffs = append(diffs, fmt.Sprintf("%s: want %q %.6f, got %q %.6f", path, wa.Text, wa.Confidence, c.Text, c.Confidence))
			}
			for j := range wa.Composite {
				if d := checkAmount(fmt.Sprintf("%s.%d", path, j), wa.Composite[j], c.Amounts[j]); d != "" {
					diffs = append(diffs, d)
				}
			}
			continue
		}
		if d := checkAmount(path, wa, ga.Amount); d != "" {
			diffs = append(diffs, d)
		}
	}
	return diffs
}

func setDiff(a, b []string) []string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, x)
		}
	}
	return out
}

// TestGolden checks the port against the Python library's output on the
// golden corpus. NLP_GOLDEN names another corpus file to check instead,
// such as one written with the debug flag, which also checks features.
func TestGolden(t *testing.T) {
	p, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	path := "testdata/golden.jsonl.gz"
	if env := os.Getenv("NLP_GOLDEN"); env != "" {
		path = env
	}
	units := mealieUnits(t)
	recs := readGolden(t, path)
	failed := 0
	for _, rec := range recs {
		diffs := compareGolden(p, rec, units, true)
		if len(diffs) == 0 {
			continue
		}
		failed++
		if failed <= 30 {
			t.Errorf("%q:\n  %s", rec.Sentence, strings.Join(diffs, "\n  "))
		}
	}
	t.Logf("%d of %d sentences differ", failed, len(recs))
}

func BenchmarkParse(b *testing.B) {
	p, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	units := mealieUnits(b)
	lines := []string{"2 cups flour, sifted", "1 1/2 tbsp olive oil", "3 large eggs, beaten", "1 (14 ounce) can diced tomatoes, drained", "salt and pepper to taste"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := p.Parse(lines[i%len(lines)], Options{CustomUnits: units}); err != nil {
			b.Fatal(err)
		}
	}
}
