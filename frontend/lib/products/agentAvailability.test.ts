import { test } from "node:test";
import assert from "node:assert/strict";
import { initialAgentAvailability, showAgentAvailability, withAgentAvailability } from "./agentAvailability.ts";

test("showAgentAvailability: hidden on the edge box", () => {
  assert.equal(showAgentAvailability(true, "full"), false);
});

test("showAgentAvailability: hidden when the plan has no agents", () => {
  assert.equal(showAgentAvailability(false, "starter"), false);
});

test("showAgentAvailability: shown in the cloud on a plan with agents", () => {
  assert.equal(showAgentAvailability(false, "full"), true);
});

test("showAgentAvailability: shown when the plan is unknown", () => {
  assert.equal(showAgentAvailability(false, null), true);
});

test("initialAgentAvailability: a new product starts available", () => {
  assert.equal(initialAgentAvailability(null), true);
});

test("initialAgentAvailability: an existing product shows its stored value", () => {
  assert.equal(initialAgentAvailability({ available_to_agent: false }), false);
});

test("withAgentAvailability: hidden checkbox sends no field", () => {
  assert.equal("available_to_agent" in withAgentAvailability({ name: "x" }, false, false), false);
});

test("withAgentAvailability: shown checkbox sends its value", () => {
  assert.equal(withAgentAvailability({ name: "x" }, true, false).available_to_agent, false);
});
