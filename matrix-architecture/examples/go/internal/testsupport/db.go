// Package testsupport provides isolated test databases and verification of
// declared reads and writes against actual accesses.
package testsupport

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/matrix-architecture-example/schema"
)

type DB struct {
	// Pool is passed to the capability; accesses through it are recorded.
	Pool *pgxpool.Pool
	// raw is used for test setup and assertions; accesses are not recorded.
	raw *pgxpool.Pool
}

// OpenDB creates an isolated PostgreSQL schema per test so parallel runs do not
// interfere with each other, and drops it when the test ends.
// If log is not nil, it records the tables accessed through DB.Pool.
func OpenDB(t *testing.T, log *AccessLog) *DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Fatal("TEST_DATABASE_URL is not set. Point it to a PostgreSQL server for testing; see README.md.")
	}
	name := "test_" + strings.ToLower(rand.Text())

	open := func(tracer pgx.QueryTracer) *pgxpool.Pool {
		config, err := pgxpool.ParseConfig(url)
		if err != nil {
			t.Fatal(err)
		}
		config.ConnConfig.RuntimeParams["search_path"] = name
		config.ConnConfig.Tracer = tracer
		config.MaxConns = 4
		pool, err := pgxpool.NewWithConfig(t.Context(), config)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool
	}

	db := &DB{raw: open(nil)}
	db.Exec(t, `CREATE SCHEMA `+name)
	t.Cleanup(func() {
		// t.Context() is already canceled during cleanup
		if _, err := db.raw.Exec(context.Background(), `DROP SCHEMA `+name+` CASCADE`); err != nil {
			t.Error(err)
		}
	})
	db.Exec(t, schema.SQL)

	if log == nil {
		db.Pool = open(nil)
	} else {
		db.Pool = open(log)
	}
	return db
}

// Exec runs a statement for test setup without recording accesses.
func (db *DB) Exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := db.raw.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// Query reads rows for assertions without recording accesses.
func Query[T any](t *testing.T, db *DB, scan pgx.RowToFunc[T], sql string, args ...any) []T {
	t.Helper()
	rows, err := db.raw.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	result, err := pgx.CollectRows(rows, scan)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// AuditOutcomes returns the outcomes recorded in audit_logs, oldest first.
func (db *DB) AuditOutcomes(t *testing.T) []string {
	t.Helper()
	return Query(t, db, pgx.RowTo[string], `SELECT outcome FROM audit_logs ORDER BY id`)
}

// FailOnReport is for tests that do not expect reported failures.
func FailOnReport(t *testing.T) func(error) {
	return func(err error) { t.Errorf("unexpected failure reported: %v", err) }
}
