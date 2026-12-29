const TAX_RATE_PERCENT = 10;

/** 税抜の合計額（円）から税込の金額を求める。1 円未満は切り捨てる。純粋関数。 */
export function calculateTaxIncluded(subtotal: number): number {
  return subtotal + Math.floor((subtotal * TAX_RATE_PERCENT) / 100);
}
