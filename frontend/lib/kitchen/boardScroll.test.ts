import { test } from "node:test";
import assert from "node:assert/strict";
import { cutOffCards, nextScrollLeft, type CardBox } from "./boardScroll.ts";

const cards = (count: number): CardBox[] =>
  Array.from({ length: count }, (_, i) => ({ id: `${i + 1}`, left: i * 420, width: 400 }));

// Exactly four cards wide.
const view = (scrollLeft: number, width = 1660) => ({ scrollLeft, width });

test("everything fits: nothing is cut off", () => {
  assert.deepEqual(cutOffCards(view(0), cards(4)), { left: [], right: [] });
});

test("four fit, two do not", () => {
  assert.deepEqual(cutOffCards(view(0), cards(6)), { left: [], right: ["5", "6"] });
});

test("scrolled right: the oldest are on the left", () => {
  assert.deepEqual(cutOffCards(view(840), cards(6)), { left: ["1", "2"], right: [] });
});

test("a card cut in half counts, on its own side", () => {
  assert.deepEqual(cutOffCards(view(200), cards(6)), { left: ["1"], right: ["5", "6"] });
});

test("a fraction of a pixel does not count", () => {
  assert.deepEqual(cutOffCards(view(0.5), cards(4)), { left: [], right: [] });
  assert.deepEqual(cutOffCards(view(0, 1659.5), cards(4)), { left: [], right: [] });
});

test("the right arrow brings the first cut-off card to the left edge", () => {
  assert.equal(nextScrollLeft(view(0, 1300), cards(6), "right"), 1260);
});

test("the left arrow brings the last cut-off card to the right edge, never below 0", () => {
  assert.equal(nextScrollLeft(view(1260, 900), cards(6), "left"), 340);
  assert.equal(nextScrollLeft(view(420, 1300), cards(6), "left"), 0);
});

test("a card as wide as the board advances one at a time", () => {
  assert.equal(nextScrollLeft(view(0, 400), cards(3), "right"), 420);
  assert.equal(nextScrollLeft(view(420, 400), cards(3), "right"), 840);
  assert.equal(nextScrollLeft(view(840, 400), cards(3), "left"), 420);
});

test("no cards on that side keeps the position", () => {
  assert.equal(nextScrollLeft(view(0), cards(4), "right"), 0);
  assert.equal(nextScrollLeft(view(0), cards(6), "left"), 0);
});
