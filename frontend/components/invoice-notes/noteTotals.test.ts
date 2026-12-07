import { test } from "node:test";
import assert from "node:assert/strict";
import { noteTotals, splitLine } from "./noteTotals.ts";

test("1 of 2 units at 50.000 with ICO 8% splits into base 46296.30 and ICO 3703.70", () => {
  const line = splitLine({ quantity: 1, unitPriceWithTaxes: "50000", vatRate: "0", icoRate: "0.08" });

  assert.deepEqual(line, { total: "46296.30", vat: "0.00", ico: "3703.70", tax: "3703.70", gross: "50000.00" });
});

test("a 19% VAT line", () => {
  const line = splitLine({ quantity: 1, unitPriceWithTaxes: "11900", vatRate: "0.19", icoRate: "0" });

  assert.equal(line.total, "10000.00");
  assert.equal(line.vat, "1900.00");
  assert.equal(line.tax, "1900.00");
});

test("each tax is rounded once per line, not per unit", () => {
  // 3 × 333.33 = 999.99; 8% of it: 999.99 × 0.08 / 1.08 = 74.07
  const line = splitLine({ quantity: 3, unitPriceWithTaxes: "333.33", vatRate: "0", icoRate: "0.08" });

  assert.equal(line.ico, "74.07");
  assert.equal(line.total, "925.92");
});

test("each tax rounds to the nearest cent", () => {
  // 100.10 × 0.05 / 1.05 = 4.7666...; 10.50 × 0.05 / 1.05 = 0.50 exactly
  assert.equal(splitLine({ quantity: 1, unitPriceWithTaxes: "100.10", vatRate: "0.05", icoRate: "0" }).vat, "4.77");
  assert.equal(splitLine({ quantity: 1, unitPriceWithTaxes: "10.50", vatRate: "0.05", icoRate: "0" }).vat, "0.50");
});

test("a whole invoice line repeats the invoiced gross instead of unit price × quantity", () => {
  // 3 × 3333.33 = 9999.99 would drift a cent from the 10000.00 that was invoiced.
  const drifted = splitLine({ quantity: 3, unitPriceWithTaxes: "3333.33", vatRate: "0", icoRate: "0.08" });
  const whole = splitLine({ quantity: 3, unitPriceWithTaxes: "3333.33", vatRate: "0", icoRate: "0.08", grossWithTaxes: "10000" });

  assert.equal(drifted.gross, "9999.99");
  assert.equal(whole.gross, "10000.00");
  assert.equal(whole.total, "9259.26");
  assert.equal(whole.ico, "740.74");
});

test("the header is the sum of the lines", () => {
  const totals = noteTotals([
    { quantity: 1, unitPriceWithTaxes: "50000", vatRate: "0", icoRate: "0.08" },
    { quantity: 1, unitPriceWithTaxes: "11900", vatRate: "0.19", icoRate: "0" },
    { quantity: 2, unitPriceWithTaxes: "1000", vatRate: "0", icoRate: "0" },
  ]);

  assert.deepEqual(totals, { total: "58296.30", tax: "5603.70", pay: "63900.00" });
});

test("no lines add up to zero", () => {
  assert.deepEqual(noteTotals([]), { total: "0.00", tax: "0.00", pay: "0.00" });
});

test("a blank or invalid price counts as nothing", () => {
  assert.deepEqual(noteTotals([{ quantity: 1, unitPriceWithTaxes: "", vatRate: "0", icoRate: "0" }]), {
    total: "0.00",
    tax: "0.00",
    pay: "0.00",
  });
  assert.equal(splitLine({ quantity: 2, unitPriceWithTaxes: "abc", vatRate: "0", icoRate: "0" }).gross, "0.00");
});
