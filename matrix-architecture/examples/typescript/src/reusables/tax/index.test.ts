import assert from "node:assert/strict";
import { test } from "node:test";
import { calculateTaxIncluded } from "./index.ts";

test("returns tax-included amount rounded down to the nearest yen", () => {
  assert.equal(calculateTaxIncluded(1000), 1100);
  assert.equal(calculateTaxIncluded(999), 1098);
  assert.equal(calculateTaxIncluded(0), 0);
});
