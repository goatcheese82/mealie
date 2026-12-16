package nlp

import (
	"strings"

	"github.com/kljensen/snowball/english"
)

// tokenize splits a normalised sentence into tokens.
func (t *tables) tokenize(sentence string) []string {
	padded := reSub(t.re["PUNCTUATION_TOKENISER"], sentence, func(m *matchT) string {
		return " " + group(m, 1) + " "
	})
	tokens := pySplit(padded)
	for _, tok := range tokens {
		if tok == "/" {
			tokens = combineAndOr(tokens)
			break
		}
	}
	if strings.Contains(pyLower(padded), "no.") {
		tokens = combineNoNumber(tokens)
	}
	if reSearch(t.re["TRAILING_FULL_STOP"], padded) {
		tokens = t.splitFullStops(tokens)
	}
	return tokens
}

func combineAndOr(tokens []string) []string {
	var out []string
	n := len(tokens)
	for i := 0; i < n; {
		if pyLower(tokens[i]) == "and" && i+2 < n && tokens[i+1] == "/" && pyLower(tokens[i+2]) == "or" {
			out = append(out, tokens[i]+"/"+tokens[i+2])
			i += 3
			continue
		}
		out = append(out, tokens[i])
		i++
	}
	return out
}

func combineNoNumber(tokens []string) []string {
	var out []string
	n := len(tokens)
	for i := 0; i < n; {
		if pyLower(tokens[i]) == "no." && i+1 < n && isFloat(tokens[i+1]) {
			out = append(out, tokens[i]+" "+tokens[i+1])
			i += 2
			continue
		}
		out = append(out, tokens[i])
		i++
	}
	return out
}

// splitFullStops splits a full stop from the end of a token, as
// re.split with a capturing group does.
func (t *tables) splitFullStops(tokens []string) []string {
	var out []string
	re := t.re["FULL_STOP_TOKENISER"]
	for _, tok := range tokens {
		if !strings.HasSuffix(tok, ".") {
			out = append(out, tok)
			continue
		}
		last := 0
		for _, m := range reFindAll(re, tok) {
			// Rune offsets from regexp2 index the string's runes.
			r := []rune(tok)
			if before := string(r[last:m.Index]); before != "" {
				out = append(out, before)
			}
			if g := group(m, 1); g != "" {
				out = append(out, g)
			}
			last = m.Index + m.Length
		}
		if rest := string([]rune(tok)[last:]); rest != "" {
			out = append(out, rest)
		}
	}
	return out
}

// isFloat is the parser's is_float.
func isFloat(value string) bool {
	if value == "" || value == "nan" || strings.HasSuffix(value, "inf") {
		return false
	}
	first := []rune(value)[0]
	if !(pyIsDecimal(first) || first == '-' || first == '.') {
		return false
	}
	return pyFloatOK(value)
}

// stem is NLTK's English Snowball stemmer.
func stem(word string) string {
	w := pyLower(word)
	if runeLen(w) <= 2 {
		return w
	}
	w = strings.NewReplacer("’", "'", "‘", "'", "‛", "'").Replace(w)
	if strings.HasPrefix(w, "''") {
		// NLTK drops one leading apostrophe and keeps the rest as letters;
		// the Go stemmer drops them all, so stand them in for a letter
		// that is not a vowel.
		k := len(w) - len(strings.TrimLeft(w, "'"))
		out := english.Stem(strings.Repeat("\x01", k-1)+w[k:], true)
		return strings.ReplaceAll(out, "\x01", "'")
	}
	return english.Stem(w, true)
}
