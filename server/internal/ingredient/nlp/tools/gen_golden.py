"""Dump ingredient-parser-nlp output as JSON lines for the Go port's golden tests."""
import json, sys
from fractions import Fraction
from ingredient_parser import parse_ingredient
from ingredient_parser.dataclasses import CompositeIngredientAmount
from ingredient_parser.en.preprocess import PreProcessor
from ingredient_parser.en._loaders import load_parser_model

def mealie_units(path):
    d = json.load(open(path))
    units = {}
    for u in d.values():
        if u.get("name"):
            units[u.get("plural_name") or u["name"]] = u["name"]
        if u.get("abbreviation"):
            units[u.get("plural_abbreviation") or u["abbreviation"]] = u["abbreviation"]
    return units

def q(v):
    if isinstance(v, Fraction):
        return "F:" + str(v)
    return "S:" + str(v)

def text(t):
    if t is None:
        return None
    return {"text": t.text, "confidence": t.confidence, "starting_index": t.starting_index}

def amount(a):
    if isinstance(a, CompositeIngredientAmount):
        return {"composite": [amount(x) for x in a.amounts], "join": a.join, "subtractive": a.subtractive,
                "text": a.text, "confidence": a.confidence, "starting_index": a.starting_index, "unit_system": str(a.unit_system)}
    return {"quantity": q(a.quantity), "quantity_max": q(a.quantity_max), "unit": str(a.unit), "unit_is_str": isinstance(a.unit, str),
            "text": a.text, "confidence": a.confidence, "starting_index": a.starting_index, "unit_system": str(a.unit_system),
            "flags": [k for k in ("APPROXIMATE", "SINGULAR", "RANGE", "MULTIPLIER", "PREPARED_INGREDIENT") if getattr(a, k)]}

def main():
    units_path, mode, debug = sys.argv[1], sys.argv[2], len(sys.argv) > 3
    custom = mealie_units(units_path) if mode == "mealie" else None
    tagger = load_parser_model()
    for line in sys.stdin:
        s = json.loads(line)
        rec = {"sentence": s, "units": mode}
        try:
            pp = PreProcessor(s, custom_units=custom if custom is not None else {})
            feats = pp.sentence_features()
            ls = tagger.tag_from_features(feats, True)
            rec["tokens"] = [t.text for t in pp.tokenized_sentence]
            rec["pos"] = [t.pos_tag for t in pp.tokenized_sentence]
            rec["labels"] = [l for l, _ in ls]
            rec["scores"] = [sc for _, sc in ls]
            if debug:
                rec["normalised"] = pp.sentence
                rec["features"] = [sorted(tagger._convert_features(f)) for f in feats]
            p = parse_ingredient(s, custom_units=custom)
            rec["parsed"] = {"name": [text(n) for n in p.name], "size": text(p.size), "preparation": text(p.preparation),
                             "comment": text(p.comment), "purpose": text(p.purpose), "amount": [amount(a) for a in p.amount]}
        except Exception as e:  # noqa: BLE001
            rec["error"] = f"{type(e).__name__}: {e}"
        print(json.dumps(rec, ensure_ascii=False))

main()
