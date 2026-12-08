package db_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/internal/testutil"
)

func TestBookNamesUpgradeFromAppliedVersion11(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Database(t)
	fixture, cfg := testutil.ObjectStore(t)
	registry, note := testutil.Attach(t, pool, fixture, cfg, testutil.Owner, "notes-demo", false, "")
	note.Name = "demo"
	if err := registry.Repo.SaveNotebook(ctx, &note, store.Secrets{}); err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDB(*pool.Config().ConnConfig)
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("migrations"), goose.WithLogger(goose.NopLogger()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.DownTo(ctx, 11); err != nil {
		t.Fatal(err)
	}
	diagram := store.Notebook{Kind: "diagrams", Owner: note.Owner, Name: "demo", ConnectionID: note.ConnectionID, Bucket: note.Bucket, Prefix: "diagrams-demo"}
	if err = registry.Repo.SaveNotebook(ctx, &diagram, store.Secrets{}); !errors.Is(err, store.ErrBookNameExists) {
		t.Fatal("old global constraint not reproduced", err)
	}
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	diagram.ID = ""
	diagram.Revision = 0
	if err = registry.Repo.SaveNotebook(ctx, &diagram, store.Secrets{}); err != nil {
		t.Fatal("same name across types rejected after upgrade", err)
	}
	for _, kind := range []string{"notes", "diagrams"} {
		dup := store.Notebook{Kind: kind, Owner: note.Owner, Name: "demo", ConnectionID: note.ConnectionID, Bucket: note.Bucket, Prefix: "duplicate-" + kind}
		if err = registry.Repo.SaveNotebook(ctx, &dup, store.Secrets{}); !errors.Is(err, store.ErrBookNameExists) || !errors.Is(err, store.ErrConflict) {
			t.Fatal("same type duplicate accepted", kind, err)
		}
	}
	overlap := store.Notebook{Kind: "notes", Owner: note.Owner, Name: "Another name", ConnectionID: note.ConnectionID, Bucket: note.Bucket, Prefix: note.Prefix}
	if err = registry.Repo.SaveNotebook(ctx, &overlap, store.Secrets{}); !errors.Is(err, store.ErrPrefixOverlap) || !errors.Is(err, store.ErrConflict) {
		t.Fatal("prefix conflict not distinguished", err)
	}
	books, err := registry.Repo.Notebooks(ctx, note.Owner)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 2 {
		t.Fatal("book lost during upgrade", len(books))
	}
	for _, book := range books {
		if book.Default && book.ID != note.ID {
			t.Fatal("upgrade changed default")
		}
	}
}
