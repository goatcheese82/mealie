# Tasks for the Go server. Run from the server/ folder.

SQLC_VERSION := v1.31.1
VERSION ?= dev
LDFLAGS := -s -w -X github.com/goatcheese82/mealie/server/internal/version.Version=$(VERSION)

.PHONY: run build check test test-short vet generate sqlc openapi web db-up db-down

## run: start the server against the database from compose.dev.yaml
run:
	go run ./cmd/mealie

## build: build the server binary with the embedded web UI, and mealie-import
build: web
	CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o bin/mealie ./cmd/mealie
	CGO_ENABLED=0 go build -ldflags "-s -w" -o bin/mealie-import ./cmd/mealie-import

## web: build the Svelte UI into internal/web/dist
web:
	cd ../web && npm ci && npm run build

## check: formatting, vet and all tests
check:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run gofmt -w ." && exit 1)
	go vet ./...
	go test ./...

## test: run all tests, including database tests (needs Docker)
test:
	go test ./...

## test-short: run tests that do not need Docker
test-short:
	go test -short ./...

vet:
	go vet ./...

## generate: regenerate sqlc code, the OpenAPI spec and the web API types
generate: sqlc openapi

sqlc:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION) generate

openapi:
	go run ./cmd/openapi > openapi.json
	cd ../web && npm run generate:api

## db-up: start PostgreSQL for development
db-up:
	docker compose -f compose.dev.yaml up -d

db-down:
	docker compose -f compose.dev.yaml down
