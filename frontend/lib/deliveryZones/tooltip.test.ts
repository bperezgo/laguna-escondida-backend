import { test } from "node:test";
import assert from "node:assert/strict";
import { tooltipText } from "./tooltip.ts";

test("a zone name cannot add markup to a map tooltip", () => {
  assert.equal(
    tooltipText(`<img src=x onerror="alert('1')">`),
    "&lt;img src=x onerror=&quot;alert(&#39;1&#39;)&quot;&gt;",
  );
  assert.equal(tooltipText("Peña & Niño"), "Peña &amp; Niño");
  assert.equal(tooltipText("&lt;b&gt;"), "&amp;lt;b&amp;gt;");
});
