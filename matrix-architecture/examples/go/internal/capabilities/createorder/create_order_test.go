package createorder_test

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"example.com/matrix-architecture-example/internal/capabilities/createorder"
	"example.com/matrix-architecture-example/internal/reusables/audit"
	"example.com/matrix-architecture-example/internal/reusables/capability"
	"example.com/matrix-architecture-example/internal/testsupport"
)

type order struct {
	UserID   string
	ItemID   string
	Quantity int64
	Total    int64
}

func TestCreateOrder(t *testing.T) {
	log := &testsupport.AccessLog{}
	// Runs after all subtests, including parallel ones, have finished
	t.Cleanup(func() {
		log.AssertMatches(t, createorder.Capability.Declaration,
			testsupport.Access{Reads: audit.Reads, Writes: audit.Writes})
	})

	setup := func(t *testing.T, price, stock int64) (*testsupport.DB, capability.Env) {
		t.Parallel()
		db := testsupport.OpenDB(t, log)
		db.Exec(t, `INSERT INTO items (id, price, stock) VALUES ('item-1', $1, $2)`, price, stock)
		return db, capability.Env{
			DB:               db.Pool,
			Actor:            capability.Actor{ID: "user-1", Permissions: []string{"order:create"}},
			ReportUnexpected: testsupport.FailOnReport(t),
		}
	}

	t.Run("decrements stock and creates an order with tax-included total", func(t *testing.T) {
		db, env := setup(t, 500, 3)

		got, err := createorder.Capability.Execute(t.Context(), createorder.Input{ItemID: "item-1", Quantity: 2}, env)

		if want := (createorder.Output{OrderID: 1, Total: 1100}); err != nil || got != want {
			t.Errorf("got %+v, %v, want %+v", got, err, want)
		}
		assertState(t, db, 1, []order{{UserID: "user-1", ItemID: "item-1", Quantity: 2, Total: 1100}}, []string{"OK"})
	})

	t.Run("returns OUT_OF_STOCK and writes nothing when stock is insufficient", func(t *testing.T) {
		db, env := setup(t, 500, 1)

		_, err := createorder.Capability.Execute(t.Context(), createorder.Input{ItemID: "item-1", Quantity: 2}, env)

		if err != createorder.ErrOutOfStock {
			t.Errorf("got %v", err)
		}
		assertState(t, db, 1, nil, []string{"OUT_OF_STOCK"})
	})

	t.Run("returns ITEM_NOT_FOUND when the item does not exist", func(t *testing.T) {
		db, env := setup(t, 500, 1)

		_, err := createorder.Capability.Execute(t.Context(), createorder.Input{ItemID: "unknown", Quantity: 1}, env)

		if err != createorder.ErrItemNotFound {
			t.Errorf("got %v", err)
		}
		assertState(t, db, 1, nil, []string{"ITEM_NOT_FOUND"})
	})

	t.Run("returns FORBIDDEN and writes nothing when actor lacks permission", func(t *testing.T) {
		db, env := setup(t, 500, 3)
		env.Actor = capability.Actor{ID: "user-2"}

		_, err := createorder.Capability.Execute(t.Context(), createorder.Input{ItemID: "item-1", Quantity: 1}, env)

		if err != capability.ErrForbidden {
			t.Errorf("got %v", err)
		}
		assertState(t, db, 3, nil, []string{"FORBIDDEN"})
	})

	t.Run("rolls back stock reservation if saving the order fails", func(t *testing.T) {
		// Tax-included total does not fit the 32-bit column, so INSERT fails after stock is decremented
		db, env := setup(t, 2_000_000_000, 3)

		_, err := createorder.Capability.Execute(t.Context(), createorder.Input{ItemID: "item-1", Quantity: 1}, env)

		if _, declared := errors.AsType[capability.Error](err); err == nil || declared {
			t.Errorf("got %v, want an unexpected error", err)
		}
		assertState(t, db, 3, nil, []string{"UNEXPECTED"})
	})

	t.Run("does not oversell under concurrent orders", func(t *testing.T) {
		db, env := setup(t, 500, 3)

		const attempts = 10
		errs := make([]error, attempts)
		var wg sync.WaitGroup
		for i := range attempts {
			wg.Go(func() {
				_, errs[i] = createorder.Capability.Execute(t.Context(), createorder.Input{ItemID: "item-1", Quantity: 1}, env)
			})
		}
		wg.Wait()

		succeeded := 0
		for _, err := range errs {
			switch err {
			case nil:
				succeeded++
			case createorder.ErrOutOfStock:
			default:
				t.Errorf("got %v", err)
			}
		}
		if succeeded != 3 {
			t.Errorf("%d orders succeeded, want 3", succeeded)
		}
		if got := stock(t, db); got != 0 {
			t.Errorf("stock = %d, want 0", got)
		}
	})
}

func stock(t *testing.T, db *testsupport.DB) int64 {
	t.Helper()
	return testsupport.Query(t, db, pgx.RowTo[int64], `SELECT stock FROM items`)[0]
}

func assertState(t *testing.T, db *testsupport.DB, wantStock int64, wantOrders []order, wantOutcomes []string) {
	t.Helper()
	if got := stock(t, db); got != wantStock {
		t.Errorf("stock = %d, want %d", got, wantStock)
	}
	orders := testsupport.Query(t, db, pgx.RowToStructByPos[order],
		`SELECT user_id, item_id, quantity, total FROM orders ORDER BY id`)
	if !slices.Equal(orders, wantOrders) {
		t.Errorf("orders = %+v, want %+v", orders, wantOrders)
	}
	if got := db.AuditOutcomes(t); !slices.Equal(got, wantOutcomes) {
		t.Errorf("audit outcomes = %v, want %v", got, wantOutcomes)
	}
}
