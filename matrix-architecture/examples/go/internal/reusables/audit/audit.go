// Package audit provides audit logging. Shared entry point logic implicitly
// applies it to all capabilities declared as mutating business data.
package audit

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	Reads  = []string{}
	Writes = []string{"audit_logs"}
)

type Entry struct {
	Capability string
	ActorID    string
	Outcome    string
}

// Record writes one audit log entry. It takes the pool, not a transaction, so
// failed invocations are also logged. Returns an error if recording fails.
func Record(ctx context.Context, db *pgxpool.Pool, entry Entry) error {
	_, err := db.Exec(ctx,
		`INSERT INTO audit_logs (capability, actor_id, outcome) VALUES ($1, $2, $3)`,
		entry.Capability, entry.ActorID, entry.Outcome,
	)
	return err
}
