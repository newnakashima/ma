import assert from "node:assert/strict";
import { test } from "node:test";
import { calculateTaxIncluded } from "./index.ts";

test("税込の金額を返し、1 円未満を切り捨てる", () => {
  assert.equal(calculateTaxIncluded(1000), 1100);
  assert.equal(calculateTaxIncluded(999), 1098);
  assert.equal(calculateTaxIncluded(0), 0);
});
