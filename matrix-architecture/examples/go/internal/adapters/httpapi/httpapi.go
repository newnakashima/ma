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

func NewHandler(deps Dependencies) http.Handler {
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

		// Treat unreadable bodies as empty so shared entry point logic returns INVALID_INPUT
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		if err != nil {
			body = nil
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
