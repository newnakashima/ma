package httpapi_test

import (
	"cmp"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"example.com/matrix-architecture-example/internal/adapters/httpapi"
	"example.com/matrix-architecture-example/internal/reusables/capability"
	"example.com/matrix-architecture-example/internal/testsupport"
)

func TestHTTPAdapter(t *testing.T) {
	const valid = `{"itemId":"item-1","quantity":1}`

	for _, tt := range []struct {
		name           string
		method, path   string
		token, body    string
		price          int64
		wantStatus     int
		wantBody       string
		wantUnexpected int
		cutOff         bool
		wantNotInvoked bool
	}{
		{name: "converts request to input and result to response", body: valid, wantStatus: 200, wantBody: `{"orderId":1,"total":550}`},
		{name: "returns 401 when authentication fails", token: "wrong", body: valid, wantStatus: 401, wantBody: `{"error":"UNAUTHENTICATED"}`},
		{name: "maps INVALID_INPUT to 400", body: `not json`, wantStatus: 400, wantBody: `{"error":"INVALID_INPUT"}`},
		{name: "maps ITEM_NOT_FOUND to 404", body: `{"itemId":"unknown","quantity":1}`, wantStatus: 404, wantBody: `{"error":"ITEM_NOT_FOUND"}`},
		{name: "maps OUT_OF_STOCK to 409", body: `{"itemId":"item-1","quantity":2}`, wantStatus: 409, wantBody: `{"error":"OUT_OF_STOCK"}`},
		{name: "returns 413 without invoking the capability when the body is too large", body: strings.Repeat(" ", 1<<20) + valid, wantStatus: 413, wantBody: `{"error":"BODY_TOO_LARGE"}`, wantNotInvoked: true},
		{name: "returns 400 without invoking the capability when the body is cut off", body: valid, cutOff: true, wantStatus: 400, wantBody: `{"error":"BODY_UNREADABLE"}`, wantNotInvoked: true},
		{name: "returns 404 for unknown paths", path: "/unknown", wantStatus: 404, wantBody: `{"error":"ROUTE_NOT_FOUND"}`},
		{name: "returns 404 for unknown methods", method: "GET", wantStatus: 404, wantBody: `{"error":"ROUTE_NOT_FOUND"}`},
		{name: "reports unexpected errors without leaking details", body: valid, price: 2_000_000_000, wantStatus: 500, wantBody: `{"error":"INTERNAL"}`, wantUnexpected: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := testsupport.OpenDB(t, nil)
			db.Exec(t, `INSERT INTO items (id, price, stock) VALUES ('item-1', $1, 1)`, cmp.Or(tt.price, 500))

			var unexpected []error
			handler := httpapi.NewHandler(httpapi.Dependencies{
				DB: db.Pool,
				Authenticate: func(r *http.Request) (*capability.Actor, error) {
					if r.Header.Get("Authorization") != "Bearer test-token" {
						return nil, nil
					}
					return &capability.Actor{ID: "user-1", Permissions: []string{"order:create"}}, nil
				},
				ReportUnexpected: func(err error) { unexpected = append(unexpected, err) },
			})

			var body io.Reader = strings.NewReader(tt.body)
			if tt.cutOff {
				body = io.MultiReader(body, iotest.ErrReader(io.ErrUnexpectedEOF))
			}
			request := httptest.NewRequest(cmp.Or(tt.method, "POST"), cmp.Or(tt.path, "/orders"), body)
			request.Header.Set("Authorization", "Bearer "+cmp.Or(tt.token, "test-token"))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", response.Code, tt.wantStatus)
			}
			if got := strings.TrimSpace(response.Body.String()); got != tt.wantBody {
				t.Errorf("body = %s, want %s", got, tt.wantBody)
			}
			if len(unexpected) != tt.wantUnexpected {
				t.Errorf("reported %v, want %d errors", unexpected, tt.wantUnexpected)
			}
			if got := db.AuditOutcomes(t); tt.wantNotInvoked && len(got) != 0 {
				t.Errorf("capability was invoked: %v", got)
			}
		})
	}
}
