package testsupport_test

import (
	"fmt"
	"strings"
	"testing"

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
