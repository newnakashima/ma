// Package httpapi connects HTTP requests to capabilities.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"example.com/matrix-architecture-example/internal/capabilities/createorder"
	"example.com/matrix-architecture-example/internal/reusables/capability"
)

const maxBodyBytes = 1 << 20

// Mapping from HTTP routes to capabilities. Add one line here when adding a capability.
var routes = map[string]capability.Invoker{
	"POST /orders": createorder.Capability,
}

// Mapping from errors to HTTP status codes. Unlisted errors default to 422.
var statusByError = map[capability.Error]int{
	capability.ErrInvalidInput:  http.StatusBadRequest,
	capability.ErrForbidden:     http.StatusForbidden,
	createorder.ErrItemNotFound: http.StatusNotFound,
	createorder.ErrOutOfStock:   http.StatusConflict,
}

type Dependencies struct {
	DB *pgxpool.Pool
	// Authenticate returns nil if the caller cannot be authenticated.
	Authenticate     func(*http.Request) (*capability.Actor, error)
	ReportUnexpected func(error)
}

// NewHandler panics if a dependency is missing, so that the omission surfaces at
// startup instead of on the first request that needs it.
func NewHandler(deps Dependencies) http.Handler {
	if deps.DB == nil || deps.Authenticate == nil || deps.ReportUnexpected == nil {
		panic("httpapi: DB, Authenticate, and ReportUnexpected are required")
	}
	mux := http.NewServeMux()
	for pattern, c := range routes {
		mux.Handle(pattern, handle(c, deps))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "ROUTE_NOT_FOUND")
	})
	return mux
}

func handle(c capability.Invoker, deps Dependencies) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := deps.Authenticate(r)
		if err != nil {
			deps.ReportUnexpected(err)
			writeError(w, http.StatusInternalServerError, "INTERNAL")
			return
		}
		if actor == nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHENTICATED")
			return
		}

		// A body that was not fully received is a transport failure, so do not invoke the capability
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE")
			return
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, "BODY_UNREADABLE")
			return
		}
		output, err := c.ExecuteJSON(r.Context(), body, capability.Env{
			DB:               deps.DB,
			Actor:            *actor,
			ReportUnexpected: deps.ReportUnexpected,
		})
		if err == nil {
			writeJSON(w, http.StatusOK, output)
			return
		}
		code, ok := errors.AsType[capability.Error](err)
		if !ok {
			deps.ReportUnexpected(err)
			writeError(w, http.StatusInternalServerError, "INTERNAL")
			return
		}
		status, ok := statusByError[code]
		if !ok {
			status = http.StatusUnprocessableEntity
		}
		writeError(w, status, string(code))
	}
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent, so a failed write can only mean the client is gone
	_ = json.NewEncoder(w).Encode(body)
}
