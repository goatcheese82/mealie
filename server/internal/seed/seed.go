// Package seed holds the starter foods, labels and units in 42 locales.
// The JSON files are Mealie's seed data and keep its format, so translation
// updates can be copied over as they are.
package seed

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed data/foods/*.json data/units/*.json
var data embed.FS

// SourceLocale is the locale the other files are translated from.
const SourceLocale = "en-US"

// Locale is a language the seed data exists in.
type Locale struct {
	Code string
	Name string
	// neverPluralFoods is true for languages that do not pluralize foods.
	neverPluralFoods bool
}

var locales = []Locale{
	{Code: "af-ZA", Name: "Afrikaans (Afrikaans)"},
	{Code: "ar-SA", Name: "العربية (Arabic)"},
	{Code: "bg-BG", Name: "Български (Bulgarian)"},
	{Code: "ca-ES", Name: "Català (Catalan)"},
	{Code: "cs-CZ", Name: "Čeština (Czech)"},
	{Code: "da-DK", Name: "Dansk (Danish)"},
	{Code: "de-DE", Name: "Deutsch (German)"},
	{Code: "el-GR", Name: "Ελληνικά (Greek)"},
	{Code: "en-GB", Name: "British English"},
	{Code: "en-US", Name: "American English"},
	{Code: "es-ES", Name: "Español (Spanish)"},
	{Code: "et-EE", Name: "Eesti (Estonian)"},
	{Code: "fi-FI", Name: "Suomi (Finnish)"},
	{Code: "fr-BE", Name: "Belge (Belgian)"},
	{Code: "fr-CA", Name: "Français canadien (Canadian French)"},
	{Code: "fr-FR", Name: "Français (French)"},
	{Code: "gl-ES", Name: "Galego (Galician)"},
	{Code: "he-IL", Name: "עברית (Hebrew)"},
	{Code: "hr-HR", Name: "Hrvatski (Croatian)"},
	{Code: "hu-HU", Name: "Magyar (Hungarian)"},
	{Code: "is-IS", Name: "Íslenska (Icelandic)"},
	{Code: "it-IT", Name: "Italiano (Italian)"},
	{Code: "ja-JP", Name: "日本語 (Japanese)", neverPluralFoods: true},
	{Code: "ko-KR", Name: "한국어 (Korean)", neverPluralFoods: true},
	{Code: "lt-LT", Name: "Lietuvių (Lithuanian)"},
	{Code: "lv-LV", Name: "Latviešu (Latvian)"},
	{Code: "nl-NL", Name: "Nederlands (Dutch)"},
	{Code: "no-NO", Name: "Norsk (Norwegian)"},
	{Code: "pl-PL", Name: "Polski (Polish)"},
	{Code: "pt-BR", Name: "Português do Brasil (Brazilian Portuguese)"},
	{Code: "pt-PT", Name: "Português (Portuguese)"},
	{Code: "ro-RO", Name: "Română (Romanian)"},
	{Code: "ru-RU", Name: "Pусский (Russian)"},
	{Code: "sk-SK", Name: "Slovenčina (Slovak)"},
	{Code: "sl-SI", Name: "Slovenščina (Slovenian)"},
	{Code: "sr-SP", Name: "српски (Serbian)"},
	{Code: "sv-SE", Name: "Svenska (Swedish)"},
	{Code: "tr-TR", Name: "Türkçe (Turkish)", neverPluralFoods: true},
	{Code: "uk-UA", Name: "Українська (Ukrainian)"},
	{Code: "vi-VN", Name: "Tiếng Việt (Vietnamese)", neverPluralFoods: true},
	{Code: "zh-CN", Name: "简体中文 (Chinese simplified)", neverPluralFoods: true},
	{Code: "zh-TW", Name: "繁體中文 (Chinese traditional)", neverPluralFoods: true},
}

// Locales returns the locales that have seed data, ordered by code.
func Locales() []Locale { return append([]Locale(nil), locales...) }

func findLocale(code string) (Locale, bool) {
	for _, l := range locales {
		if l.Code == code {
			return l, true
		}
	}
	return Locale{}, false
}

// HasLocale reports whether seed data exists for the locale code.
func HasLocale(code string) bool {
	_, ok := findLocale(code)
	return ok
}

// Unit is a unit of measure to seed. The JSON names match the SeedUnits query.
type Unit struct {
	Name               string  `json:"name"`
	PluralName         string  `json:"plural_name"`
	Description        string  `json:"description"`
	Abbreviation       string  `json:"abbreviation"`
	PluralAbbreviation string  `json:"plural_abbreviation"`
	StandardQuantity   float64 `json:"standard_quantity"`
	StandardUnit       string  `json:"standard_unit"`
}

// Food is a food to seed. The JSON names match the SeedFoods query.
type Food struct {
	Name       string `json:"name"`
	PluralName string `json:"plural_name"`
	LabelName  string `json:"label_name"`
}

type unitFile struct {
	Name               string `json:"name"`
	PluralName         string `json:"plural_name"`
	Description        string `json:"description"`
	Abbreviation       string `json:"abbreviation"`
	PluralAbbreviation string `json:"plural_abbreviation"`
}

type foodFile struct {
	Name       string `json:"name"`
	PluralName string `json:"plural_name"`
}

type labelFile struct {
	Name  string          `json:"name"`
	Foods json.RawMessage `json:"foods"`
}

// Standard is what one of a unit equals in a standard unit.
type Standard struct {
	Quantity float64
	Unit     string
}

// standards maps a seed unit key to its standard measure.
var standards = map[string]Standard{
	"teaspoon":    {1.0 / 6, "fluid_ounce"},
	"tablespoon":  {1.0 / 2, "fluid_ounce"},
	"cup":         {1, "cup"},
	"fluid-ounce": {1, "fluid_ounce"},
	"pint":        {2, "cup"},
	"quart":       {4, "cup"},
	"gallon":      {16, "cup"},
	"milliliter":  {1, "milliliter"},
	"centiliter":  {10, "milliliter"},
	"deciliter":   {100, "milliliter"},
	"liter":       {1, "liter"},
	"pound":       {1, "pound"},
	"ounce":       {1, "ounce"},
	"gram":        {1, "gram"},
	"kilogram":    {1, "kilogram"},
	"milligram":   {1.0 / 1000, "gram"},
}

// StandardUnits are the values a unit's standard unit can have.
var StandardUnits = []string{"fluid_ounce", "cup", "ounce", "pound", "milliliter", "liter", "gram", "kilogram"}

// Units returns the units to seed for a locale, in file order and without
// duplicate names.
func Units(locale string) ([]Unit, error) {
	if !HasLocale(locale) {
		return nil, fmt.Errorf("seed: unknown locale %q", locale)
	}
	keys, items, err := loadObject[unitFile]("data/units/" + locale + ".json")
	if err != nil {
		return nil, err
	}
	_, source, err := loadObject[unitFile]("data/units/" + SourceLocale + ".json")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]Unit, 0, len(keys))
	for _, key := range keys {
		u := items[key]
		if u.Name == "" || seen[u.Name] {
			continue
		}
		seen[u.Name] = true
		// A key that the source file lacks has nothing to compare against,
		// so it counts as not translated.
		src, ok := source[key]
		if !ok {
			src = u
		}
		std := standards[key]
		out = append(out, Unit{
			Name:               u.Name,
			PluralName:         resolvePlural(src.Name, src.PluralName, u.Name, u.PluralName),
			Description:        u.Description,
			Abbreviation:       u.Abbreviation,
			PluralAbbreviation: resolvePlural(src.Abbreviation, src.PluralAbbreviation, u.Abbreviation, u.PluralAbbreviation),
			StandardQuantity:   std.Quantity,
			StandardUnit:       std.Unit,
		})
	}
	return out, nil
}

// Foods returns the label names and foods to seed for a locale, in file
// order and without duplicate names.
func Foods(locale string) (labels []string, foods []Food, err error) {
	loc, ok := findLocale(locale)
	if !ok {
		return nil, nil, fmt.Errorf("seed: unknown locale %q", locale)
	}
	keys, items, err := loadObject[labelFile]("data/foods/" + locale + ".json")
	if err != nil {
		return nil, nil, err
	}
	_, source, err := loadObject[labelFile]("data/foods/" + SourceLocale + ".json")
	if err != nil {
		return nil, nil, err
	}
	seenLabels, seenFoods := map[string]bool{}, map[string]bool{}
	for _, key := range keys {
		label := items[key]
		if label.Name != "" && !seenLabels[label.Name] {
			seenLabels[label.Name] = true
			labels = append(labels, label.Name)
		}
		foodKeys, foodItems, err := parseObject[foodFile](label.Foods)
		if err != nil {
			return nil, nil, fmt.Errorf("seed: foods of %q in %s: %w", key, locale, err)
		}
		var sourceFoods map[string]foodFile
		if src, ok := source[key]; ok {
			if _, sourceFoods, err = parseObject[foodFile](src.Foods); err != nil {
				return nil, nil, err
			}
		}
		for _, foodKey := range foodKeys {
			f := foodItems[foodKey]
			if f.Name == "" || seenFoods[f.Name] {
				continue
			}
			seenFoods[f.Name] = true
			src, ok := sourceFoods[foodKey]
			if !ok {
				src = f
			}
			plural := ""
			if !loc.neverPluralFoods {
				plural = resolvePlural(src.Name, src.PluralName, f.Name, f.PluralName)
			}
			foods = append(foods, Food{Name: f.Name, PluralName: plural, LabelName: label.Name})
		}
	}
	return labels, foods, nil
}

// resolvePlural returns the translated plural, or "" when the translation
// did not really give one. Translators cannot store an empty plural, so
// they repeat the singular or leave the English plural. Both mean "none".
func resolvePlural(sourceSingular, sourcePlural, singular, plural string) string {
	switch {
	case plural == "" || plural == singular:
		return ""
	case singular == sourceSingular:
		// The whole term fell back to the source locale, so the plural is in the right language.
		return plural
	case plural == sourcePlural:
		// The singular was translated and the plural was not.
		return ""
	}
	return plural
}

var (
	standardOnce  sync.Once
	standardNames map[string]Standard
)

// StandardFor finds the standard measure of a unit from its names. It
// compares them with the seed units of every locale, so "TL" or "cucharada"
// find the right one.
func StandardFor(names ...string) (Standard, bool) {
	standardOnce.Do(func() {
		standardNames = map[string]Standard{}
		for _, loc := range locales {
			keys, items, err := loadObject[unitFile]("data/units/" + loc.Code + ".json")
			if err != nil {
				continue
			}
			for _, key := range keys {
				std, ok := standards[key]
				if !ok {
					continue
				}
				u := items[key]
				for _, n := range []string{u.Name, u.PluralName, u.Abbreviation} {
					if n = normalize(n); n != "" {
						if _, taken := standardNames[n]; !taken {
							standardNames[n] = std
						}
					}
				}
			}
		}
	})
	for _, n := range names {
		if std, ok := standardNames[normalize(n)]; ok {
			return std, true
		}
	}
	return Standard{}, false
}

func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func loadObject[T any](path string) ([]string, map[string]T, error) {
	raw, err := data.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("seed: %w", err)
	}
	keys, items, err := parseObject[T](raw)
	if err != nil {
		return nil, nil, fmt.Errorf("seed: %s: %w", path, err)
	}
	return keys, items, nil
}

// parseObject decodes a JSON object and also returns its keys in file order.
func parseObject[T any](raw []byte) ([]string, map[string]T, error) {
	items := map[string]T{}
	if len(raw) == 0 {
		return nil, items, nil
	}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if _, err := dec.Token(); err != nil { // opening brace
		return nil, nil, err
	}
	keys := make([]string, 0, len(items))
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key, ok := tok.(string)
		if !ok {
			return nil, nil, fmt.Errorf("unexpected token %v", tok)
		}
		keys = append(keys, key)
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, nil, err
		}
	}
	return keys, items, nil
}
