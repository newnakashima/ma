package capability_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"example.com/matrix-architecture-example/internal/reusables/capability"
	"example.com/matrix-architecture-example/internal/testsupport"
)

type input struct {
	Value int `json:"value"`
}

func (in input) Valid() bool { return in.Value > 0 }

type output struct{ Done bool }

var actor = capability.Actor{ID: "user-1", Permissions: []string{"sample:run"}}

func sample(mutates bool, run func() (output, error)) *capability.Capability[input, output] {
	return capability.Define(capability.Declaration{
		Name:        "sample",
		Description: "Sample capability for testing shared entry point logic",
		Errors:      []capability.Error{"DECLARED"},
		Permission:  "sample:run",
		Mutates:     mutates,
	}, func(context.Context, input, capability.Env) (output, error) { return run() })
}

func succeed() (output, error) { return output{Done: true}, nil }

func TestDoesNotRunProcedureWhenPermissionOrInputIsInvalid(t *testing.T) {
	t.Parallel()
	called := false
	c := sample(false, func() (output, error) {
		called = true
		return output{}, nil
	})
	env := capability.Env{Actor: actor, ReportUnexpected: testsupport.FailOnReport(t)}
	forbidden := env
	forbidden.Actor = capability.Actor{ID: "user-2"}

	// Permission is checked first, so invalid input is not revealed
	if _, err := c.ExecuteJSON(t.Context(), []byte(`not json`), forbidden); err != capability.ErrForbidden {
		t.Errorf("without permission: got %v", err)
	}
	for _, raw := range []string{``, `not json`, `null`, `{"value":"1"}`, `{"value":0}`} {
		if _, err := c.ExecuteJSON(t.Context(), []byte(raw), env); err != capability.ErrInvalidInput {
			t.Errorf("input %q: got %v", raw, err)
		}
	}
	if _, err := c.Execute(t.Context(), input{Value: 0}, env); err != capability.ErrInvalidInput {
		t.Errorf("typed input: got %v", err)
	}
	if called {
		t.Error("procedure was run")
	}
}

func TestReturnsDeclaredErrorsAsTheirCode(t *testing.T) {
	t.Parallel()
	c := sample(false, func() (output, error) { return output{}, capability.Error("DECLARED") })
	env := capability.Env{Actor: actor, ReportUnexpected: testsupport.FailOnReport(t)}

	if _, err := c.Execute(t.Context(), input{Value: 1}, env); err != capability.Error("DECLARED") {
		t.Errorf("got %v", err)
	}
}

func TestReturnsUndeclaredErrorsAndPanicsAsUnexpectedErrors(t *testing.T) {
	t.Parallel()
	env := capability.Env{Actor: actor, ReportUnexpected: testsupport.FailOnReport(t)}

	for want, run := range map[string]func() (output, error){
		"UNDECLARED": func() (output, error) { return output{}, capability.Error("UNDECLARED") },
		"boom":       func() (output, error) { panic("boom") },
	} {
		_, err := sample(false, run).Execute(t.Context(), input{Value: 1}, env)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
		if code, ok := errors.AsType[capability.Error](err); ok {
			t.Errorf("%s: unexpected error is exposed as code %q", want, code)
		}
	}
}

func TestWritesAuditLogsOnlyForMutatingCapabilities(t *testing.T) {
	t.Parallel()
	db := testsupport.OpenDB(t, nil)
	env := capability.Env{DB: db.Pool, Actor: actor, ReportUnexpected: testsupport.FailOnReport(t)}

	if _, err := sample(false, succeed).Execute(t.Context(), input{Value: 1}, env); err != nil {
		t.Fatal(err)
	}
	if got := db.AuditOutcomes(t); len(got) != 0 {
		t.Errorf("Mutates: false recorded %v", got)
	}

	// The outcome is recorded even if the caller has gone away
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := sample(true, succeed).Execute(ctx, input{Value: 1}, env); err != nil {
		t.Fatal(err)
	}
	if got := db.AuditOutcomes(t); !slices.Equal(got, []string{"OK"}) {
		t.Errorf("Mutates: true recorded %v", got)
	}
}

func TestPreservesTheOutcomeAndReportsIfAuditLoggingFails(t *testing.T) {
	t.Parallel()
	db := testsupport.OpenDB(t, nil)
	db.Exec(t, `DROP TABLE audit_logs`)
	original := errors.New("procedure failed")

	for _, want := range []error{nil, original} {
		var reported []error
		env := capability.Env{DB: db.Pool, Actor: actor, ReportUnexpected: func(err error) {
			reported = append(reported, err)
		}}
		c := sample(true, func() (output, error) { return output{Done: true}, want })

		if _, err := c.Execute(t.Context(), input{Value: 1}, env); err != want {
			t.Errorf("got %v, want %v", err, want)
		}
		if len(reported) != 1 || !strings.Contains(reported[0].Error(), "audit_logs") {
			t.Errorf("reported %v", reported)
		}
	}
}

// optionalInput accepts its zero value, so Valid cannot catch a JSON null.
type optionalInput struct{ Limit int }

func (optionalInput) Valid() bool { return true }

func TestRejectsJSONNullEvenIfTheZeroValueIsValid(t *testing.T) {
	t.Parallel()
	c := capability.Define(capability.Declaration{Name: "optional", Permission: "sample:run"},
		func(context.Context, optionalInput, capability.Env) (output, error) { return succeed() })
	env := capability.Env{Actor: actor, ReportUnexpected: testsupport.FailOnReport(t)}

	if _, err := c.ExecuteJSON(t.Context(), []byte(`null`), env); err != capability.ErrInvalidInput {
		t.Errorf("null: got %v", err)
	}
	if _, err := c.ExecuteJSON(t.Context(), []byte(`{}`), env); err != nil {
		t.Errorf("{}: got %v", err)
	}
}

func TestPreservesTheOutcomeIfAuditLoggingFailsWithoutAReporter(t *testing.T) {
	t.Parallel()
	db := testsupport.OpenDB(t, nil)
	db.Exec(t, `DROP TABLE audit_logs`)
	env := capability.Env{DB: db.Pool, Actor: actor}

	if got, err := sample(true, succeed).Execute(t.Context(), input{Value: 1}, env); err != nil || !got.Done {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestDefinePanicsWhenPermissionIsMissing(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("did not panic")
		}
	}()
	capability.Define(capability.Declaration{Name: "sample"},
		func(context.Context, input, capability.Env) (output, error) { return succeed() })
}
