"""Export ingredient-parser-nlp 2.10.0 constants, regexes and pint unit names for the Go port."""
import gzip, json, re, sys
from ingredient_parser._common import UREG
from ingredient_parser.en import _constants as C, _regex as R, _tokenize as T, _utils as U, preprocess as P

out = sys.argv[1]
pats = {}
for mod in (R, T):
    for k, v in vars(mod).items():
        if isinstance(v, re.Pattern):
            pats[k] = {"pattern": v.pattern, "verbose": bool(v.flags & re.VERBOSE), "ignorecase": bool(v.flags & re.IGNORECASE)}
units_names = {}
for k, d in UREG._units.items():
    units_names[k] = d.name
consts = {
    "units": C.UNITS, "units_rindex": C.UNITS_RINDEX, "flattened_units": sorted(C.FLATTENED_UNITS_LIST),
    "sizes": sorted(C.SIZES), "string_numbers": [[k, v] for k, v in C.STRING_NUMBERS.items()],
    "unicode_fractions": [[k, v] for k, v in C.UNICODE_FRACTIONS_TO_TEXT.items()],
    "stop_words": sorted(C.STOP_WORDS), "approximate_prefixes": C.APPROXIMATE_PREFIXES,
    "approximate_suffixes": C.APPROXIMATE_SUFFIXES, "singular_tokens": C.SINGULAR_TOKENS,
    "prepared_ingredient_tokens": C.PREPARED_INGREDIENT_TOKENS, "unit_synonyms": [sorted(s) for s in C.UNIT_SYNONYMS],
    "length_units": sorted(C.LENGTH_UNITS), "dimensions": sorted(C.DIMENSIONS),
    "indefinite_quantifiers": sorted(C.INDEFINITE_QUANTIFIERS),
    "volumetric_alternatives": U.VOLUMETRIC_UNITS_W_ALTERNATIVES, "misinterpreted_units": U.MISINTERPRETED_UNITS,
    "unit_replacements": [{"pattern": r.pattern, "ignorecase": bool(r.flags & re.IGNORECASE), "replacement": s} for r, s in U.UNIT_REPLACEMENTS],
    "regexes": pats,
    "pint": {"units": units_names, "prefixes": [[k, v.name] for k, v in UREG._prefixes.items()],
             "suffixes": [[k, v] for k, v in UREG._suffixes.items()]},
}
with gzip.open(out, "wt", compresslevel=9) as f:
    json.dump(consts, f, ensure_ascii=False, sort_keys=False, separators=(",", ":"))
print({k: len(v) for k, v in consts.items() if hasattr(v, "__len__")})
print(sorted(C.SIZES)[:5], type(C.SIZES), type(C.STOP_WORDS))
