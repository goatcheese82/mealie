# Mealie server (Go)

This folder holds the Go rewrite of the Mealie backend. It serves the API under `/api` and the Svelte UI from `../web` for every other path, from one binary.

## Requirements

- Go 1.27
- Docker, for PostgreSQL and the database tests
- Node 22 and npm, to build the UI

## Develop

```sh
make db-up      # start PostgreSQL 18 on localhost:5432 (compose.dev.yaml)
make run        # start the server on :9000
```

In a second terminal, start the UI with hot reload. Vite sends `/api` requests to the Go server.

```sh
cd ../web
npm install
npm run dev
```

## Configuration

| Variable                     | Default                                                            | Use                                                             |
| ---------------------------- | ------------------------------------------------------------------ | --------------------------------------------------------------- |
| `PORT`                       | `9000`                                                             | Port the HTTP server listens on                                 |
| `BASE_URL`                   | `http://localhost:9000`                                            | Public URL of the instance                                      |
| `DATABASE_URL`               | `postgresql://mealie:mealie@localhost:5432/mealie?sslmode=disable` | PostgreSQL connection string                                    |
| `DATA_DIR`                   | `./data` (`/mnt/data` in the image)                                | Folder for images, assets and backups                           |
| `LOG_LEVEL`                  | `info`                                                             | `debug`, `info`, `warn` or `error`                              |
| `LOG_FORMAT`                 | `text`                                                             | `text` or `json`                                                |
| `ALLOW_SIGNUP`               | `false`                                                            | Let people sign up without an invite. Each one gets a new group |
| `SESSION_DAYS`               | `30`                                                               | Days a browser session lasts after its last use                 |
| `MAX_LOGIN_ATTEMPTS`         | `5`                                                                | Failed logins that lock an account                              |
| `LOCKOUT_HOURS`              | `24`                                                               | Hours an account stays locked                                   |
| `SMTP_HOST`                  | empty                                                              | SMTP server. Empty turns email off                              |
| `SMTP_PORT`                  | `587`                                                              | SMTP port                                                       |
| `SMTP_USER`, `SMTP_PASSWORD` | empty                                                              | SMTP login                                                      |
| `SMTP_FROM`                  | `mealie@localhost`                                                 | Sender address                                                  |
| `SMTP_SECURITY`              | `starttls`                                                         | `starttls`, `tls` or `none`                                     |

## Auth

- Browsers sign in with `POST /api/v1/auth/login`, which sets an HttpOnly `mealie_session` cookie. The server stores only a SHA-256 hash of each session and API token.
- Scripts send `Authorization: Bearer <token>` with a token from `POST /api/v1/me/tokens`.
- Cross-site POST, PUT and DELETE requests get 403 (`http.CrossOriginProtection`), so the cookie cannot be used for CSRF.
- Every user belongs to one household in one group. Queries take the group and household from the signed-in user, never from the request. A composite foreign key keeps a user's household inside their group.

## Lists

Every list endpoint takes `q` (search), `limit` (1 to 200, default 50) and `cursor`, and returns `{"items": [...], "nextCursor": "..."}`. Send `nextCursor` back as `cursor` for the next page. The last page has no `nextCursor`. Search ignores case and accents; exact matches come first, then names that start with the text, then other matches.

## Layout

| Path                | Contents                                                              |
| ------------------- | --------------------------------------------------------------------- |
| `cmd/mealie`        | Server entry point                                                    |
| `cmd/openapi`       | Writes the OpenAPI spec to stdout                                     |
| `db/migrations`     | goose SQL migrations, applied at startup                              |
| `db/queries`        | SQL queries for sqlc                                                  |
| `internal/api`      | API operations (Huma)                                                 |
| `internal/server`   | Router and middleware (standard library ServeMux)                     |
| `internal/auth`     | Passwords, sessions, API tokens, invites and resets                   |
| `internal/mail`     | SMTP sender                                                           |
| `internal/slug`     | URL slugs for group and household names                               |
| `internal/catalog`  | Tags, categories, tools, labels, units and foods                      |
| `internal/seed`     | Starter foods, labels and units in 42 languages (Mealie's seed files) |
| `internal/store`    | Code that sqlc generates. Do not edit                                 |
| `internal/database` | Connection pool and migrations, including River's tables              |
| `internal/web`      | Serves the embedded UI build                                          |
| `internal/testdb`   | Starts PostgreSQL in a container for tests                            |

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

## Build and deploy

```sh
make build                                                       # bin/mealie, with the UI embedded
docker build -f server/Dockerfile -t mealie .                     # from the repository root
```

Deploys follow the homelab flow. Woodpecker (`.woodpecker.yml`) runs the checks on every push. A `vX.Y.Z` tag builds the image and pushes it to `10.0.2.166:5000/goatcheese/mealie`. Dockhand runs it from the root `docker-compose.yml`. See `mealie-context.md` in the repository root for the full bring-up checklist.

Endpoints for operations: `GET /health` (Docker health check) and `GET /api/v1/health`.
