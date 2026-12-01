import { test } from "node:test";
import assert from "node:assert/strict";
import { KITCHEN_GRID_COLUMNS } from "./boardLayout.ts";

test("columns grow with the screen between 380px and 520px", () => {
  assert.equal(
    KITCHEN_GRID_COLUMNS,
    "repeat(auto-fill, minmax(min(clamp(380px, 22vw, 520px), 100%), 1fr))"
  );
});

test("a screen narrower than 380px gets one full-width column", () => {
  assert.ok(KITCHEN_GRID_COLUMNS.includes("100%"));
});
