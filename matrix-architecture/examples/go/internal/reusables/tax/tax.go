// Package tax holds tax calculation, which must be consistent across all features.
package tax

const ratePercent = 10

// Included calculates the tax-included amount from a non-negative tax-excluded
// subtotal (in yen), rounding down fractions below 1 yen. Pure function.
func Included(subtotal int64) int64 {
	// Multiply the quotient and remainder separately so large subtotals do not overflow
	return subtotal + subtotal/100*ratePercent + subtotal%100*ratePercent/100
}
