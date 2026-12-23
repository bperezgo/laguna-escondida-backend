import { test } from "node:test";
import assert from "node:assert/strict";
import type { Provider } from "../../types/support-document.ts";
import { filterProviders, nextHighlight } from "./providers.ts";

const jose: Provider = { id: "1.020.304", document_type: "CC", name: "José Peña", email: "jose@example.com" };
const ana: Provider = { id: "79555111", document_type: "CC", name: "Ana Ruiz", email: "ana@example.com" };
const lena: Provider = { id: "900123456-7", document_type: "NIT", name: "Leña 79 S.A.S", email: "lena@example.com" };
const all = [lena, jose, ana];

test("empty search returns every provider in order", () => {
  assert.deepEqual(filterProviders(all, "name", ""), all);
  assert.deepEqual(filterProviders(all, "name", "   "), all);
  assert.deepEqual(filterProviders(all, "id", ""), all);
  assert.deepEqual(filterProviders(all, "id", " .-"), all);
});

test("name search ignores accents and capitals", () => {
  assert.deepEqual(filterProviders(all, "name", "jose pena"), [jose]);
  assert.deepEqual(filterProviders(all, "name", " PEÑA "), [jose]);
});

test("number search ignores punctuation", () => {
  assert.deepEqual(filterProviders(all, "id", "10203"), [jose]);
  const plain = { ...jose, id: "1020304" };
  assert.deepEqual(filterProviders([plain, ana], "id", "1.020"), [plain]);
  assert.deepEqual(filterProviders(all, "id", "900 123 4567"), [lena]);
});

test("each field searches only itself", () => {
  assert.deepEqual(filterProviders(all, "id", "79"), [ana]);
  assert.deepEqual(filterProviders(all, "name", "79"), [lena]);
  assert.deepEqual(filterProviders(all, "id", "ana"), []);
});

test("no match returns an empty list", () => {
  assert.deepEqual(filterProviders(all, "name", "zzz"), []);
  assert.deepEqual(filterProviders([], "name", ""), []);
});

test("highlight wraps and handles an empty list", () => {
  assert.equal(nextHighlight(-1, "ArrowDown", 3), 0);
  assert.equal(nextHighlight(-1, "ArrowUp", 3), 2);
  assert.equal(nextHighlight(0, "ArrowDown", 3), 1);
  assert.equal(nextHighlight(2, "ArrowDown", 3), 0);
  assert.equal(nextHighlight(2, "ArrowUp", 3), 1);
  assert.equal(nextHighlight(0, "ArrowUp", 3), 2);
  assert.equal(nextHighlight(-1, "ArrowDown", 0), -1);
  assert.equal(nextHighlight(-1, "ArrowUp", 0), -1);
});
