package testsupport

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"example.com/matrix-architecture-example/internal/reusables/capability"
)

// Access is the data access declared by a reusable.
type Access struct {
	Reads  []string
	Writes []string
}

// AccessLog collects the tables accessed by executed queries and verifies them
// against declarations. It is attached to a connection as a pgx tracer and
// obtains table names from query execution plans instead of parsing SQL strings.
// Batches and COPY are not traced. The zero value is ready to use.
type AccessLog struct {
	mu       sync.Mutex
	reads    map[string]bool
	writes   map[string]bool
	failures []string
}

type planNode struct {
	NodeType     string     `json:"Node Type"`
	RelationName string     `json:"Relation Name"`
	Operation    string     `json:"Operation"`
	Plans        []planNode `json:"Plans"`
}

type (
	explainingKey struct{}
	explainErrKey struct{}
)

// TraceQueryStart implements pgx.QueryTracer.
func (l *AccessLog) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if ctx.Value(explainingKey{}) != nil {
		return ctx // This is the EXPLAIN issued below
	}
	if isSessionControl(data.SQL) {
		return ctx
	}

	var raw []byte
	err := conn.QueryRow(context.WithValue(ctx, explainingKey{}, true),
		`EXPLAIN (FORMAT JSON) `+data.SQL, data.Args...).Scan(&raw)
	var plans []struct{ Plan planNode }
	if err == nil {
		err = json.Unmarshal(raw, &plans)
	}
	if err != nil {
		return context.WithValue(ctx, explainErrKey{}, fmt.Sprintf("%s: %v", data.SQL, err))
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range plans {
		l.visit(p.Plan, "")
	}
	return ctx
}

// isSessionControl reports whether a statement only controls the transaction or
// session. Such statements access no tables, and since EXPLAIN rejects them,
// trying it would abort the open transaction.
func isSessionControl(sql string) bool {
	words := strings.Fields(strings.ToLower(sql))
	return len(words) > 0 &&
		slices.Contains([]string{"begin", "commit", "rollback", "savepoint", "release", "set"}, words[0])
}

// TraceQueryEnd implements pgx.QueryTracer. A query that cannot be explained
// usually fails by itself; if it succeeded, its accesses went unrecorded.
func (l *AccessLog) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryEndData) {
	if failure, ok := ctx.Value(explainErrKey{}).(string); ok && data.Err == nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.failures = append(l.failures, failure)
	}
}

// visit walks a plan. target is the table being updated or deleted; reads solely
// to locate target rows are ignored. If a subquery in an UPDATE reads the same
// table as the target, it cannot be distinguished and is not recorded.
func (l *AccessLog) visit(node planNode, target string) {
	if l.reads == nil {
		l.reads, l.writes = map[string]bool{}, map[string]bool{}
	}
	table := node.RelationName
	if node.NodeType == "ModifyTable" {
		if table != "" {
			l.writes[table] = true
		}
		target = table
		if node.Operation == "Insert" {
			target = ""
		}
	} else if table != "" && table != target {
		l.reads[table] = true
	}
	for _, child := range node.Plans {
		l.visit(child, target)
	}
}

// AssertMatches fails the test unless the recorded accesses match the
// declarations of the capability and the reusables it uses.
func (l *AccessLog) AssertMatches(t testing.TB, c capability.Declaration, reusables ...Access) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, failure := range l.failures {
		t.Errorf("Could not determine the tables accessed by a query: %s", failure)
	}
	if !c.Mutates && len(l.writes) > 0 {
		t.Error("Writes occurred despite Mutates being false. Fix Mutates.")
	}

	reads, writes := slices.Clone(c.Reads), slices.Clone(c.Writes)
	for _, r := range reusables {
		reads = append(reads, r.Reads...)
		writes = append(writes, r.Writes...)
	}
	compare(t, "Reads", reads, l.reads)
	compare(t, "Writes", writes, l.writes)
}

func compare(t testing.TB, kind string, declared []string, actual map[string]bool) {
	t.Helper()
	for table := range actual {
		if !slices.Contains(declared, table) {
			t.Errorf("Undeclared data access detected (%s: %s). Add it to the entry point declaration.", kind, table)
		}
	}
	for _, table := range declared {
		if !actual[table] {
			t.Errorf("Declared data access was never exercised (%s: %s). Remove the declaration or add a test.", kind, table)
		}
	}
}
