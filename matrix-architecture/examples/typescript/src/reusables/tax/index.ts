const TAX_RATE_PERCENT = 10;

/** Calculates the tax-included amount from a tax-excluded subtotal (in yen), rounding down fractions below 1 yen. Pure function. */
export function calculateTaxIncluded(subtotal: number): number {
  return subtotal + Math.floor((subtotal * TAX_RATE_PERCENT) / 100);
}
