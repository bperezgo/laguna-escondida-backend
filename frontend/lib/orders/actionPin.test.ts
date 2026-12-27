import { test } from "node:test";
import assert from "node:assert/strict";

process.env.NEXT_PUBLIC_ORDER_ACTION_PIN = "1234";

test("removing uses the manager PIN", async () => {
  const { ORDER_REMOVE_PIN } = await import("./actionPin.ts");
  assert.equal(ORDER_REMOVE_PIN, "4444");
});

test("paying keeps its PIN", async () => {
  const { ORDER_ACTION_PIN } = await import("./actionPin.ts");
  assert.equal(ORDER_ACTION_PIN, "1234");
});

test("neither PIN works for the other action", async () => {
  const { ORDER_ACTION_PIN, ORDER_REMOVE_PIN } = await import("./actionPin.ts");
  assert.notEqual(ORDER_REMOVE_PIN, ORDER_ACTION_PIN);
});

test("a configured PIN turns the gate on", async () => {
  const { isOrderActionPinRequired } = await import("./actionPin.ts");
  assert.equal(isOrderActionPinRequired, true);
});
