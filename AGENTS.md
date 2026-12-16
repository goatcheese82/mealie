# Guide for AI agents

## The project

A self-hosted recipe manager, meal planner and shopping list. It is a hard fork of Mealie 3.33.0, rewritten in Go and SvelteKit. The API is new and is not compatible with the Mealie API.

- `server/`: Go 1.27 module `github.com/goatcheese82/mealie/server`. Huma v2 on the standard library `http.ServeMux`, pgx v5 and sqlc, goose migrations, River for background jobs. PostgreSQL only.
- `web/`: SvelteKit with Svelte 5, built as a static SPA with `adapter-static`. Tailwind 4 and shadcn-svelte (Bits UI). Paraglide for text. The Go binary embeds the build from `server/internal/web/dist`.
- One container serves the API under `/api` and the UI for every other path.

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

Before a pull request, run `make check` in `server/`, and `npm run lint`, `npm run check` and `npm test` in `web/`.

## Server rules

- An API operation lives in `internal/api` and calls a service in its feature package (`internal/recipes`, `internal/shopping` and so on). The service holds the rules. SQL is in `db/queries`, and sqlc writes the Go code into `internal/store`.
- Every query is scoped to the group, and to the household where the data belongs to one. A test proves that a household cannot see the data of another.
- Write a log line before each 500 answer.
- A list in JSON is never `null`. Make slices with `[]T{}`.
- Errors are RFC 9457 problem JSON, as Huma makes them.
- A schema change is a new goose file in `db/migrations`. Do not change a migration that is on `mealie-next`.
- Requests to addresses that people give go through `internal/safehttp`.

## Web rules

- Call the API with the typed client in `src/lib/api/client.ts`.
- Every string that people read goes in `messages/en-us.json` and is used as `m.key()`.
- Every feature and piece of information works without hover. A tooltip can add to the UI, but it is never the only way to reach something.
- The UI works on a phone. Check a new page at phone width.

## Generated files

Do not edit these by hand. `make generate` writes them, and they are committed:

- `server/internal/store/`
- `server/openapi.json`
- `web/src/lib/api/schema.d.ts`

## Deploy

The homelab flow is in `mealie-context.md`. Woodpecker runs the checks on each push and builds the image on a `vX.Y.Z` tag. Dockhand runs `docker-compose.yml`. Secrets and other settings live only in Dockhand's env editor, never in the repository or in `.env` files. The container runs as `1000:1000`.

## Pull requests

Follow the "Writing Style" section of `CONTRIBUTING.md` for titles, bodies and commit messages. Use Conventional Commits for titles.
