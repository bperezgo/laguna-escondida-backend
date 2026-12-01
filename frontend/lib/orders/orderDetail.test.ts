import { afterEach, beforeEach, test } from "node:test";
import assert from "node:assert/strict";
import { orderDetailLines } from "./orderDetail.ts";
import { resetFormatSettings, setFormatSettings } from "../format.ts";
import type { OpenBillProduct, OpenBillWithProducts } from "@/types/order";

beforeEach(() => {
  setFormatSettings({ locale: "es-CO", currency: "COP", timeZone: "America/Bogota" });
});
afterEach(() => {
  resetFormatSettings();
});

function line(id: string, fields: Partial<OpenBillProduct> = {}): OpenBillProduct {
  return {
    open_bill_product_id: id,
    quantity: 1,
    status: "completed",
    product: { id: "carnada", name: "Carnada" },
    ...fields,
  } as unknown as OpenBillProduct;
}

function order(products: OpenBillProduct[]): OpenBillWithProducts {
  return { id: "o1", products } as unknown as OpenBillWithProducts;
}

test("two rounds of the same plate", () => {
  const lines = orderDetailLines(
    order([
      line("late", { created_at: "2026-11-30T01:20:00Z" }),
      line("early", { created_at: "2026-11-30T00:42:00Z" }),
    ]),
  );
  assert.deepEqual(
    lines.map((l) => l.key),
    ["early", "late"],
  );
  assert.match(lines[0].time ?? "", /^07:42\sp\.\s?m\.$/);
  assert.equal(lines[0].productName, "Carnada");
});

test("a line with no added time", () => {
  const lines = orderDetailLines(
    order([
      line("untimed"),
      line("timed", { created_at: "2026-11-30T00:42:00Z" }),
    ]),
  );
  assert.deepEqual(
    lines.map((l) => l.key),
    ["timed", "untimed"],
  );
  assert.equal(lines[1].time, null);
});

test("a plate with a choice and a note", () => {
  const [detail] = orderDetailLines(
    order([
      line("l1", {
        created_at: "2026-11-30T01:20:00Z",
        created_by_name: "Pedro",
        notes: " sin cebolla ",
        choices: [{ slot_id: "s1", slot_name: "Acompañante", choice_id: "c1", choice_name: "Papas" }],
      }),
    ]),
  );
  assert.match(detail.time ?? "", /^08:20\sp\.\s?m\.$/);
  assert.equal(detail.addedBy, "Pedro");
  assert.equal(detail.quantity, 1);
  assert.equal(detail.productName, "Carnada");
  assert.equal(detail.notes, "sin cebolla");
  assert.deepEqual(detail.choices, ["Acompañante: Papas"]);
});

test("a line with no creator name", () => {
  const [detail] = orderDetailLines(
    order([line("l1", { created_at: "2026-11-30T00:42:00Z", created_by_name: "" })]),
  );
  assert.equal(detail.addedBy, null);
  assert.match(detail.time ?? "", /^07:42\sp\.\s?m\.$/);
  assert.equal(detail.productName, "Carnada");
});
