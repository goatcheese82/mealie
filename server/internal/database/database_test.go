package database_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/goatcheese82/mealie/server/internal/database"
	"github.com/goatcheese82/mealie/server/internal/store"
	"github.com/goatcheese82/mealie/server/internal/testdb"
)

func TestMigrateIsIdempotent(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	for range 2 {
		if err := database.Migrate(ctx, pool, log); err != nil {
			t.Fatal(err)
		}
	}

	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM river_job").Scan(&n); err != nil {
		t.Fatalf("river tables missing: %v", err)
	}
}

func TestEnsureInstanceKeepsOneRow(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	if err := database.Migrate(ctx, pool, slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}

	q := store.New(pool)
	first, err := q.EnsureInstance(ctx)
	if err != nil {
		t.Fatal(err)
	}
	second, err := q.EnsureInstance(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("instance id changed: %s then %s", first.ID, second.ID)
	}
}
