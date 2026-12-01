import { test } from "node:test";
import assert from "node:assert/strict";
import { summarizeOffscreen, type OffscreenCard } from "./offscreen.ts";
import { calculateRemainingMs } from "./countdown.ts";
import type { OpenBillProductStatus } from "@/types/commandItem";

const now = Date.parse("2026-11-30T01:00:00Z");
const minutesAgo = (m: number) => new Date(now - m * 60_000).toISOString();

const line = (m: number, status: OpenBillProductStatus = "created") => ({
  status,
  priority: 0,
  created_at: minutesAgo(m),
});

const card = (
  id: string,
  direction: OffscreenCard["direction"],
  items: OffscreenCard["items"]
): OffscreenCard => ({ id, temporal_identifier: `Mesa ${id}`, direction, items });

test("no cards", () => {
  assert.equal(summarizeOffscreen([], now), null);
});

test("four cards fit, two do not", () => {
  const summary = summarizeOffscreen(
    [card("a", "below", [line(10)]), card("b", "below", [line(25)])],
    now
  );
  assert.equal(summary?.count, 2);
  assert.equal(summary?.target.id, "b");
  assert.equal(summary?.target.remainingMs, calculateRemainingMs(0, minutesAgo(25), now));
});

test("scrolled down past older cards", () => {
  const summary = summarizeOffscreen(
    [card("a", "above", [line(32)]), card("b", "below", [line(5)])],
    now
  );
  assert.equal(summary?.target.id, "a");
  assert.equal(summary?.target.direction, "above");
});

test("overdue order below the fold", () => {
  const summary = summarizeOffscreen([card("a", "below", [line(32)])], now);
  assert.equal(summary?.target.remainingMs, -120000);
});

test("completed lines do not count", () => {
  const summary = summarizeOffscreen(
    [card("a", "below", [line(40, "completed"), line(5)])],
    now
  );
  assert.equal(summary?.target.remainingMs, calculateRemainingMs(0, minutesAgo(5), now));
});

test("a card with only completed lines is not counted", () => {
  assert.equal(
    summarizeOffscreen([card("a", "below", [line(40, "completed")])], now),
    null
  );
});

test("tie keeps board order", () => {
  const summary = summarizeOffscreen(
    [card("a", "below", [line(12)]), card("b", "below", [line(12)])],
    now
  );
  assert.equal(summary?.target.id, "a");
});
