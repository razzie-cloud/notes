package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/razzie-cloud/notes/internal/store"
	"github.com/razzie-cloud/notes/internal/testutil"
)

func TestFirstNotebookDefaultMigration(t *testing.T) {
	ctx := context.Background()
	pool := testutil.Database(t)
	database := stdlib.OpenDB(*pool.Config().ConnConfig)
	defer database.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, database, os.DirFS("migrations"), goose.WithLogger(goose.NopLogger()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.DownTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	connection := func(owner string) string {
		t.Helper()
		id := uuid.NewString()
		exec(`INSERT INTO storage_connections(id,owner,name,provider,access_key,secret_key) VALUES($1,$2,'Test','AWS','test','test')`, id, owner)
		return id
	}
	insert := func(tx pgx.Tx, owner, conn, name string) (string, error) {
		id := uuid.NewString()
		_, err := tx.Exec(ctx, `INSERT INTO notebooks(id,owner,connection_id,name,bucket,prefix) VALUES($1,$2,$3,$4,'test',$1)`, id, owner, conn, name)
		return id, err
	}
	create := func(owner, conn, name string) string {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		id, err := insert(tx, owner, conn, name)
		if err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return id
	}
	assertDefault := func(owner, want string) {
		t.Helper()
		var got string
		if err := pool.QueryRow(ctx, `SELECT notebook_id FROM notebook_preferences WHERE owner=$1`, owner).Scan(&got); err != nil || got != want {
			t.Fatalf("default = %q, want %q: %v", got, want, err)
		}
	}
	conn := connection(testutil.Owner)
	create(testutil.Owner, conn, "Zulu")
	fallback := create(testutil.Owner, conn, "Alpha")
	otherConn := connection(testutil.Other)
	create(testutil.Other, otherConn, "Alpha")
	explicit := create(testutil.Other, otherConn, "Zulu")
	exec(`INSERT INTO notebook_preferences(owner,notebook_id) VALUES($1,$2)`, testutil.Other, explicit)
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	assertDefault(testutil.Owner, fallback)
	assertDefault(testutil.Other, explicit)
	create(testutil.Owner, conn, "Aardvark")
	assertDefault(testutil.Owner, fallback)

	owner := uuid.NewString()
	firstConn := connection(owner)
	first := create(owner, firstConn, "Zulu")
	assertDefault(owner, first)
	second := create(owner, firstConn, "Alpha")
	exec(`UPDATE notebooks SET name='ZZZ' WHERE id=$1`, first)
	assertDefault(owner, first)
	repo := &store.Repository{Pool: pool}
	if err = repo.SetDefaultNotebook(ctx, owner, second); err != nil {
		t.Fatal(err)
	}
	create(owner, firstConn, "Aardvark")
	assertDefault(owner, second)
	assertDefault(testutil.Other, explicit)

	// Both the notebook and its initial preference roll back together.
	rollbackOwner := uuid.NewString()
	rollbackConn := connection(rollbackOwner)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	rolledBack, err := insert(tx, rollbackOwner, rollbackConn, "First")
	if err != nil {
		t.Fatal(err)
	}
	var selected string
	if err = tx.QueryRow(ctx, `SELECT notebook_id FROM notebook_preferences WHERE owner=$1`, rollbackOwner).Scan(&selected); err != nil || selected != rolledBack {
		t.Fatal("preference was not in the creation transaction", selected, err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM notebook_preferences WHERE owner=$1`, rollbackOwner).Scan(&count); err != nil || count != 0 {
		t.Fatal("rolled-back default survived", count, err)
	}

	// Competing first creates retain the preference of the first committed insert.
	concurrentOwner := uuid.NewString()
	concurrentConn := connection(concurrentOwner)
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	winner, err := insert(tx, concurrentOwner, concurrentConn, "Zulu")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		other, err := pool.Begin(ctx)
		if err != nil {
			done <- err
			return
		}
		defer other.Rollback(ctx)
		if _, err = insert(other, concurrentOwner, concurrentConn, "Alpha"); err == nil {
			err = other.Commit(ctx)
		}
		done <- err
	}()
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	assertDefault(concurrentOwner, winner)

	// Starting again after every notebook is removed establishes a new default.
	exec(`DELETE FROM notebooks WHERE owner=$1`, owner)
	newFirst := create(owner, firstConn, "Replacement")
	assertDefault(owner, newFirst)
	create(owner, firstConn, "Earlier")
	assertDefault(owner, newFirst)
}
