# Test data of the Mealie import

`mealie-3.33-backup.zip` is a backup that Mealie 3.33 made (database version `a136609cde0f`, SQLite). The tests import it. It has:

- one group, two households and two users, one with a space in the username
- the foods, labels and units of Mealie's `en-US` seed, one more food and one more unit
- four recipes. "Tomato Soup" has all parts: sections, a food with substitutions, a recipe as an ingredient, steps that name their ingredients, an image in a step, notes, nutrition, extras, settings, tags, a category, a tool, an image and two attached files
- one comment and one rating, which the import does not read yet

The file is not the backup as Mealie wrote it: `data/.secret`, `data/.session_secret` and the profile pictures are not in it, and it is compressed.

The passwords in it are test values. The first admin has Mealie's default password. `make-backup.py` gives the second user a password that is in the script.

## Make the file again

Do this when the import must read a new Mealie version. You need a checkout of that Mealie version (the Python application) with its dependencies.

**[dev]** Start Mealie with an empty data folder:

```sh
PRODUCTION=true DATA_DIR=/tmp/mealie-fixture API_PORT=9020 uv run python mealie/app.py
```

**[dev]** In a second terminal, in this folder:

```sh
MEALIE_URL=http://localhost:9020 python3 make-backup.py
```

Then change `SupportedVersion` in `backup.go` to the `version_num` of `alembic_version` in the new `database.json`, and run the tests. The ids and the times in the file are new each time. The tests do not use them.
