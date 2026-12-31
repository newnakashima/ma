package testsupport_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"example.com/matrix-architecture-example/internal/reusables/capability"
	"example.com/matrix-architecture-example/internal/testsupport"
)

// recorder captures failures so tests can verify that AssertMatches reports them.
type recorder struct {
	testing.TB
	messages []string
}

func (r *recorder) Helper()        {}
func (r *recorder) Error(a ...any) { r.messages = append(r.messages, fmt.Sprint(a...)) }
func (r *recorder) Errorf(format string, a ...any) {
	r.messages = append(r.messages, fmt.Sprintf(format, a...))
}

func assertReports(t *testing.T, want string, log *testsupport.AccessLog, c capability.Declaration, reusables ...testsupport.Access) {
	t.Helper()
	r := &recorder{TB: t}
	log.AssertMatches(r, c, reusables...)
	if len(r.messages) != 1 || !strings.Contains(r.messages[0], want) {
		t.Errorf("reported %q, want one message containing %q", r.messages, want)
	}
}

func execute(t *testing.T, db *testsupport.DB, sql string) {
	t.Helper()
	if _, err := db.Pool.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsMutatesFalseWhenAWriteOccursViaAReusable(t *testing.T) {
	t.Parallel()
	log := &testsupport.AccessLog{}
	db := testsupport.OpenDB(t, log)
	execute(t, db, `UPDATE items SET stock = 0`)

	reusable := testsupport.Access{Writes: []string{"items"}}
	log.AssertMatches(t, capability.Declaration{Mutates: true}, reusable)
	assertReports(t, "Mutates", log, capability.Declaration{Mutates: false}, reusable)
}

func TestRequiresReadsForNonLookupReadsEvenOnAWrittenTable(t *testing.T) {
	t.Parallel()
	log := &testsupport.AccessLog{}
	db := testsupport.OpenDB(t, log)
	declaration := capability.Declaration{Mutates: true, Writes: []string{"items"}}

	execute(t, db, `UPDATE items SET stock = 0 WHERE id = 'item-1'`)
	log.AssertMatches(t, declaration)

	execute(t, db, `SELECT stock FROM items`)
	assertReports(t, "Undeclared data access", log, declaration)

	declaration.Reads = []string{"items"}
	log.AssertMatches(t, declaration)

	declaration.Reads = []string{"items", "orders"}
	assertReports(t, "never exercised", log, declaration)
}

func TestDoesNotBreakTransactionsThatUseControlStatements(t *testing.T) {
	t.Parallel()
	log := &testsupport.AccessLog{}
	db := testsupport.OpenDB(t, log)

	err := pgx.BeginTxFunc(t.Context(), db.Pool, pgx.TxOptions{IsoLevel: pgx.Serializable}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), `SET LOCAL lock_timeout = '1s'`); err != nil {
			return err
		}
		rolledBack := errors.New("roll back to savepoint")
		if err := pgx.BeginFunc(t.Context(), tx, func(pgx.Tx) error { return rolledBack }); err != rolledBack {
			return err
		}
		return pgx.BeginFunc(t.Context(), tx, func(nested pgx.Tx) error {
			_, err := nested.Exec(t.Context(), `UPDATE items SET stock = 0`)
			return err
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	log.AssertMatches(t, capability.Declaration{Mutates: true, Writes: []string{"items"}})
}
