package tax_test

import (
	"testing"

	"example.com/matrix-architecture-example/internal/reusables/tax"
)

func TestIncludedRoundsDownToTheNearestYen(t *testing.T) {
	for subtotal, want := range map[int64]int64{
		1000:                      1100,
		999:                       1098,
		0:                         0,
		4_000_000_000_000_000_000: 4_400_000_000_000_000_000,
	} {
		if got := tax.Included(subtotal); got != want {
			t.Errorf("Included(%d) = %d, want %d", subtotal, got, want)
		}
	}
}
