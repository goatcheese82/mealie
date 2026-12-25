# Guide for AI agents

## The project

A self-hosted recipe manager, meal planner and shopping list. It is a hard fork of Mealie 3.33.0, rewritten in Go and SvelteKit. The API is new and is not compatible with the Mealie API.

- `server/`: Go 1.27 module `github.com/goatcheese82/mealie/server`. Huma v2 on the standard library `http.ServeMux`, pgx v5 and sqlc, goose migrations, River for background jobs. PostgreSQL only.
- `web/`: SvelteKit with Svelte 5, built as a static SPA with `adapter-static`. Tailwind 4 and shadcn-svelte (Bits UI). Paraglide for text. The Go binary embeds the build from `server/internal/web/dist`.
- One container serves the API under `/api` and the UI for every other path.
- `custom_components/mealie_go/`: the Home Assistant integration, in Python. It is a client of the API and is not part of the container. The Marketplace of Home Assistant (HACS before Home Assistant 2026.11) installs it from this repository, so the folder and `hacs.json` stay at the root. `home-assistant/` has its guide and its tests.

`server/README.md` is the reference for the API, the configuration and each feature. Read the section of the feature before you change it, and keep the section true after the change.

## Commands

Server, from `server/`:

```sh
make db-up        # PostgreSQL 18 for development
make run          # the server on :9000
make generate     # after a change to a migration, a query or an API operation
make test         # all tests; the database tests start PostgreSQL with testcontainers
make test-short   # the tests that do not need Docker
make check        # gofmt, go vet and all tests
```

Web, from `web/`:

```sh
npm run dev       # the UI with hot reload; /api goes to the Go server
npm run check     # svelte-check
npm run lint      # Prettier and ESLint
npm test          # Vitest
npm run i18n      # after a change to messages/en-us.json
```

Home Assistant integration, from `home-assistant/` (Python 3.14):

```sh
pip install -r requirements-test.txt ruff
pytest            # the tests, with a mock of the API
ruff --config ruff.toml check ../custom_components .
ruff --config ruff.toml format --check ../custom_components .
```

Before a pull request, run `make check` in `server/`, and `npm run lint`, `npm run check` and `npm test` in `web/`. After a change to `custom_components/` or `home-assistant/`, run `pytest` and the two `ruff` commands too.

## Server rules

- An API operation lives in `internal/api` and calls a service in its feature package (`internal/recipes`, `internal/shopping` and so on). The service holds the rules. SQL is in `db/queries`, and sqlc writes the Go code into `internal/store`.
- Every query is scoped to the group, and to the household where the data belongs to one. A test proves that a household cannot see the data of another.
- Write a log line before each 500 answer.
- A list in JSON is never `null`. Make slices with `[]T{}`.
- Errors are RFC 9457 problem JSON, as Huma makes them.
- A schema change is a new goose file in `db/migrations`. Do not change a migration that is on `mealie-next`.
- Requests to addresses that people give go through `internal/safehttp`.
- `internal/shopping/text.go` writes a shopping item as text, and `internal/mstodo/text.go` reads a text as an item, with the rules of `web/src/lib/shopping/items.ts`. Change them together, and with `models.py` of the Home Assistant integration.
- `internal/mstodo` keeps a shopping list and a list of Microsoft To Do the same. It never deletes an item in Mealie. Test a change there against `mstodotest.Fake`, with an error on each side.

## Web rules

- Call the API with the typed client in `src/lib/api/client.ts`.
- Every string that people read goes in `messages/en-us.json` and is used as `m.key()`.
- Every feature and piece of information works without hover. A tooltip can add to the UI, but it is never the only way to reach something.
- The UI works on a phone. Check a new page at phone width.

## Home Assistant rules

- `home-assistant/README.md` is the reference. Keep it true after a change.
- The integration uses only the public API with an API token. When an operation that it uses changes, change `custom_components/mealie_go/models.py` and its tests in the same pull request. `server/README.md` lists the operations in "Home Assistant".
- `models.py` writes an ingredient line with the rules of `web/src/lib/recipes/ingredient-text.ts`, and a shopping item with the rules of `web/src/lib/shopping/items.ts`. Change them together.
- `link.py` keeps a shopping list and a to-do list of another integration the same. It never deletes an item in Mealie. Test a change there with an error on each side.
- The cards in `frontend/mealie-go-cards.js` have no build step. Put the text of a recipe in the page as text, never as HTML.
- The texts that people read are in `translations/en.json`.

## Generated files

Do not edit these by hand. `make generate` writes them, and they are committed:

- `server/internal/store/`
- `server/openapi.json`
- `web/src/lib/api/schema.d.ts`

## Deploy

The homelab flow is in `mealie-context.md`. Woodpecker runs the checks on each push and builds the image on a `vX.Y.Z` tag. Dockhand runs `docker-compose.yml`. Secrets and other settings live only in Dockhand's env editor, never in the repository or in `.env` files. The container runs as `1000:1000`.

## Pull requests

Follow the "Writing Style" section of `CONTRIBUTING.md` for titles, bodies and commit messages. Use Conventional Commits for titles.
