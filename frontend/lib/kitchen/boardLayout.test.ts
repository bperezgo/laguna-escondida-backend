import { test } from "node:test";
import assert from "node:assert/strict";
import { KITCHEN_CARD_WIDTH } from "./boardLayout.ts";

test("cards grow with the screen between 400px and 520px", () => {
  assert.equal(KITCHEN_CARD_WIDTH, "min(clamp(400px, 22vw, 520px), 100%)");
});

test("a board narrower than 400px gets one full-width card", () => {
  assert.ok(KITCHEN_CARD_WIDTH.includes("100%"));
});
