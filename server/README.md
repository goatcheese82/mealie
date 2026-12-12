# Mealie server (Go)

This folder holds the Go rewrite of the Mealie backend. It serves the API under `/api` and the Svelte UI from `../web` for every other path, from one binary.

## Requirements

- Go 1.27
- Docker, for PostgreSQL and the database tests
- Node 22 and pnpm 10, to build the UI

## Develop

```sh
make db-up      # start PostgreSQL 18 on localhost:5432
make run        # start the server on :9000
```

In a second terminal, start the UI with hot reload. Vite sends `/api` requests to the Go server.

```sh
cd ../web
pnpm install
pnpm dev
```

## Configuration

| Variable | Default | Use |
| --- | --- | --- |
| `MEALIE_ADDRESS` | `:9000` | Address the HTTP server listens on |
| `MEALIE_BASE_URL` | `http://localhost:9000` | Public URL of the instance |
| `MEALIE_DATABASE_URL` | `postgres://mealie:mealie@localhost:5432/mealie?sslmode=disable` | PostgreSQL connection string |
| `MEALIE_DATA_DIR` | `./data` | Folder for images, assets and backups |
| `MEALIE_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `MEALIE_LOG_FORMAT` | `text` | `text` or `json` |

## Layout

| Path | Contents |
| --- | --- |
| `cmd/mealie` | Server entry point. `mealie healthcheck` checks a running server |
| `cmd/openapi` | Writes the OpenAPI spec to stdout |
| `db/migrations` | goose SQL migrations, applied at startup |
| `db/queries` | SQL queries for sqlc |
| `internal/api` | API operations (Huma) |
| `internal/server` | Router and middleware (chi) |
| `internal/store` | Code that sqlc generates. Do not edit |
| `internal/database` | Connection pool and migrations, including River's tables |
| `internal/web` | Serves the embedded UI build |
| `internal/testdb` | Starts PostgreSQL in a container for tests |

## Generated code

After you change a migration, a query or an API operation, run:

```sh
make generate
```

This updates `internal/store`, `openapi.json` and `../web/src/lib/api/schema.d.ts`. Commit the results.

## Test

```sh
make test         # all tests; the database tests start PostgreSQL with testcontainers
make test-short   # skip the tests that need Docker
make check        # gofmt, vet and all tests
```

## Build

```sh
make build                                         # bin/mealie, with the UI embedded
docker build -f server/Dockerfile -t mealie-next .  # run from the repository root
docker compose --profile app up --build            # PostgreSQL and the app
```
