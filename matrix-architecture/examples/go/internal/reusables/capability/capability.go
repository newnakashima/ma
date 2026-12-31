// Package capability is the shared entry point logic: it verifies the declared
// permission, validates input, classifies errors, and applies audit logging.
package capability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/matrix-architecture-example/internal/reusables/audit"
)

const auditTimeout = 5 * time.Second

// Error is an error code that callers may see: either declared by a capability
// or one of the common errors below. Return it from a procedure to signal a
// declared error.
type Error string

func (e Error) Error() string { return string(e) }

// Errors returned by shared entry point logic. Do not declare per capability.
const (
	ErrForbidden    Error = "FORBIDDEN"
	ErrInvalidInput Error = "INVALID_INPUT"
)

type Actor struct {
	ID          string
	Permissions []string
}

// Env holds what the caller supplies to a capability besides its input.
type Env struct {
	DB    *pgxpool.Pool
	Actor Actor
	// ReportUnexpected reports failures that do not alter the call outcome to operators.
	// If nil, they are written to the default slog logger.
	ReportUnexpected func(error)
}

func (e Env) report(err error) {
	if e.ReportUnexpected == nil {
		slog.Error("unexpected failure", "error", err)
		return
	}
	e.ReportUnexpected(err)
}

type Declaration struct {
	Name        string
	Description string
	Errors      []Error
	Permission  string
	// Mutates tells whether business data is mutated, including via reusables.
	Mutates bool
	Reads   []string
	Writes  []string
}

// Input is implemented by every capability's input type. Valid reports whether
// the values satisfy the constraints that the Go types cannot express.
type Input interface {
	Valid() bool
}

// Capability is a declaration plus its procedure. The procedure is unexported,
// so callers cannot bypass permission and input validation.
type Capability[I Input, O any] struct {
	Declaration
	run func(context.Context, I, Env) (O, error)
}

// Invoker is a capability with its input and output types erased, for adapters
// that handle all capabilities uniformly.
type Invoker interface {
	ExecuteJSON(ctx context.Context, rawInput []byte, env Env) (any, error)
}

// Define defines a capability. It panics if the name or permission is missing,
// because Go would otherwise silently accept the omission.
func Define[I Input, O any](
	declaration Declaration,
	run func(context.Context, I, Env) (O, error),
) *Capability[I, O] {
	if declaration.Name == "" || declaration.Permission == "" {
		panic(fmt.Sprintf("capability %q must declare Name and Permission", declaration.Name))
	}
	return &Capability[I, O]{Declaration: declaration, run: run}
}

// Execute runs the capability. The returned error is an Error if it is declared
// or common; any other error, including a panic in the procedure, is unexpected.
//
// Audit logging is implicitly applied to capabilities declared with Mutates.
// If audit logging fails, the failure is reported and the procedure's outcome is
// preserved, because failing after writes commit could cause duplicate writes on
// caller retries.
func (c *Capability[I, O]) Execute(ctx context.Context, input I, env Env) (O, error) {
	return c.execute(ctx, env, func() (I, error) { return input, nil })
}

// ExecuteJSON is Execute for input that is still encoded as JSON.
func (c *Capability[I, O]) ExecuteJSON(ctx context.Context, rawInput []byte, env Env) (any, error) {
	return c.execute(ctx, env, func() (I, error) {
		// Decode via a pointer because JSON null would otherwise leave a zero value without an error
		var input *I
		err := json.Unmarshal(rawInput, &input)
		if err != nil || input == nil {
			var zero I
			return zero, ErrInvalidInput
		}
		return *input, nil
	})
}

func (c *Capability[I, O]) execute(ctx context.Context, env Env, decode func() (I, error)) (O, error) {
	output, err := c.check(ctx, env, decode)
	if c.Mutates {
		c.recordAudit(ctx, env, err)
	}
	return output, err
}

func (c *Capability[I, O]) check(ctx context.Context, env Env, decode func() (I, error)) (O, error) {
	var zero O
	// Check permission before decoding so unauthorized callers learn nothing about the input
	if !slices.Contains(env.Actor.Permissions, c.Permission) {
		return zero, ErrForbidden
	}
	input, err := decode()
	if err != nil || !input.Valid() {
		return zero, ErrInvalidInput
	}

	output, err := c.runRecovered(ctx, input, env)
	if err == nil {
		return output, nil
	}
	if code, ok := errors.AsType[Error](err); ok {
		if slices.Contains(c.Errors, code) {
			return zero, code
		}
		// %v drops the Error from the chain so callers cannot mistake it for a declared one
		return zero, fmt.Errorf("%s returned an undeclared error: %v", c.Name, err)
	}
	return zero, err
}

func (c *Capability[I, O]) runRecovered(ctx context.Context, input I, env Env) (output O, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("%s panicked: %v\n%s", c.Name, cause, debug.Stack())
		}
	}()
	return c.run(ctx, input, env)
}

func (c *Capability[I, O]) recordAudit(ctx context.Context, env Env, err error) {
	outcome := "OK"
	if err != nil {
		outcome = "UNEXPECTED"
		if code, ok := errors.AsType[Error](err); ok {
			outcome = string(code)
		}
	}

	// Record the outcome even if the caller has already gone away
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancel()
	entry := audit.Entry{Capability: c.Name, ActorID: env.Actor.ID, Outcome: outcome}
	if err := audit.Record(ctx, env.DB, entry); err != nil {
		env.report(fmt.Errorf("record audit log for %s: %w", c.Name, err))
	}
}
