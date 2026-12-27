import { test } from "node:test";
import assert from "node:assert/strict";
import { choiceChip, NOTE_STYLE } from "./exceptionStyle.ts";

test("an exception uses the exception color and says which slot changed", () => {
  assert.deepEqual(choiceChip({ slot_name: "Acompañante", is_exception: true }), {
    title: "Cambio en Acompañante",
    style: { backgroundColor: "var(--color-exception)", color: "#ffffff", fontWeight: 800 },
  });
});

const neutral = {
  title: "Acompañante",
  style: {
    backgroundColor: "var(--color-neutral-bg)",
    color: "var(--color-neutral-text)",
    fontWeight: 600,
  },
};

test("a default is neutral", () => {
  assert.deepEqual(choiceChip({ slot_name: "Acompañante", is_exception: false }), neutral);
});

test("a choice without a mark is neutral", () => {
  assert.deepEqual(choiceChip({ slot_name: "Acompañante" }), neutral);
});

test("a note uses the exception color, bold, at the product name's size", () => {
  assert.equal(NOTE_STYLE.color, "var(--color-exception-text)");
  assert.equal(NOTE_STYLE.backgroundColor, "var(--color-exception-light)");
  assert.equal(NOTE_STYLE.fontWeight, 800);
  assert.equal(NOTE_STYLE.fontSize, "1.25rem");
  assert.ok(Object.values(NOTE_STYLE).every((v) => !String(v).includes("--color-warning")));
});
