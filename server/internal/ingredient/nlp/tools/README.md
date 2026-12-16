# Making the data again

These scripts need Python with `ingredient-parser-nlp==2.10.0` (the version
that Mealie pins) and NLTK's `averaged_perceptron_tagger_eng`.

```fish
python -m venv /tmp/nlp; /tmp/nlp/bin/pip install ingredient-parser-nlp==2.10.0
NLTK_ALLOW_PROXIED_URLOPEN=1 /tmp/nlp/bin/python -c "import nltk; nltk.download('averaged_perceptron_tagger_eng')"
```

- `data/model.en.json.gz` and `data/ingredient_tagdict.json.gz` are copied
  from `ingredient_parser/en/data/` in the package.
- `data/tagger.en.json.gz` is NLTK's `classes.json`, `tagdict.json` and
  `weights.json` in one object: `{"classes": …, "tagdict": …, "weights": …}`.
- `data/constants.json.gz` comes from `tools/export_constants.py data/constants.json.gz`.
- `testdata/golden.jsonl.gz` comes from `tools/gen_golden.py`, which reads
  one JSON string per line on stdin. The sentences are the `manual`
  sentences and 3,000 random `nyt` sentences (seed 6) of the library's
  training database (`train/data/training.sqlite3` in its repository), read
  with Mealie's default English units, and the 158 `manual` sentences
  read with no custom units:

```fish
python tools/gen_golden.py mealie/repos/seed/resources/units/locales/en-US.json mealie < corpus.jsonl
python tools/gen_golden.py mealie/repos/seed/resources/units/locales/en-US.json none < manual.jsonl
```

Pass a third argument to also write each token's features. `TestGolden`
checks those too: point `NLP_GOLDEN` at such a file, for example one made
from all 88,160 sentences of the training database, which the port also
matches.
