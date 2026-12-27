import { test } from "node:test";
import assert from "node:assert/strict";
import type { OrderType } from "../../types/commandItem.ts";
import { EMPTY_CONTACT, identifierPrefix } from "./orderTypePayload.ts";
import {
  exitWarningCopy,
  needsExitWarning,
  newOrderHasChanges,
  orderSignature,
  type SignedLine,
} from "./unsavedChanges.ts";

const beer: SignedLine = { product: { id: "beer" }, quantity: 1, notes: "", choices: [] };
const fish: SignedLine = { product: { id: "fish" }, quantity: 1, notes: "sin sal", choices: ["coco", "papas"] };

const saved = orderSignature("MESA-1", "Ana", [beer, fish]);

test("a new line, quantity, note, choice, description or identifier changes the signature", () => {
  const changed = [
    orderSignature("MESA-1", "Ana", [beer, fish, beer]),
    orderSignature("MESA-1", "Ana", [{ ...beer, quantity: 2 }, fish]),
    orderSignature("MESA-1", "Ana", [{ ...beer, notes: "fría" }, fish]),
    orderSignature("MESA-1", "Ana", [beer, { ...fish, choices: ["blanco", "papas"] }]),
    orderSignature("MESA-1", "Juan", [beer, fish]),
    orderSignature("MESA-2", "Ana", [beer, fish]),
  ];
  for (const signature of changed) assert.notEqual(signature, saved);
});

test("undoing a change restores the signature", () => {
  const more = { ...beer, quantity: 2 };
  assert.notEqual(orderSignature("MESA-1", "Ana", [more, fish]), saved);
  assert.equal(orderSignature("MESA-1", "Ana", [{ ...more, quantity: 1 }, fish]), saved);
});

test("line order and surrounding spaces do not change it", () => {
  assert.equal(
    orderSignature(" MESA-1 ", " Ana ", [
      { ...fish, notes: " sin sal ", choices: ["papas", "coco"] },
      beer,
    ]),
    saved,
  );
});

test("closing or paying with changes warns, removing never does", () => {
  assert.equal(needsExitWarning("close", true), true);
  assert.equal(needsExitWarning("close", false), false);
  assert.equal(needsExitWarning("pay", true), true);
  assert.equal(needsExitWarning("pay", false), false);
  assert.equal(needsExitWarning("remove", true), false);
  assert.equal(needsExitWarning("remove", false), false);
});

function draft(orderType: OrderType, identifier: string = identifierPrefix(orderType)) {
  return { identifier, orderType, descriptor: "", lineCount: 0, contact: EMPTY_CONTACT };
}

test("an untouched new order has no changes", () => {
  for (const type of ["dine_in", "takeaway", "delivery"] as const) {
    assert.equal(newOrderHasChanges(draft(type)), false);
    assert.equal(newOrderHasChanges(draft(type, "")), false);
  }
});

test("a line, description, contact field, delivery pin or typed identifier starts a new order", () => {
  const empty = draft("delivery");
  const contact = (patch: object) => ({ ...empty, contact: { ...EMPTY_CONTACT, ...patch } });
  assert.equal(newOrderHasChanges({ ...empty, lineCount: 1 }), true);
  assert.equal(newOrderHasChanges({ ...empty, descriptor: "Ana" }), true);
  assert.equal(newOrderHasChanges(contact({ customerName: "Ana" })), true);
  assert.equal(newOrderHasChanges(contact({ customerPhone: "300" })), true);
  assert.equal(newOrderHasChanges(contact({ deliveryAddress: "Calle 1" })), true);
  assert.equal(newOrderHasChanges(contact({ pin: { lat: 1, lng: 2 } })), true);
  assert.equal(newOrderHasChanges(draft("delivery", "DOM-7")), true);
});

test("the copy matches the exit", () => {
  assert.deepEqual(exitWarningCopy("close-edit"), {
    message: "Tienes cambios sin guardar. ¿Seguro que quieres salir?",
    confirmLabel: "Salir sin guardar",
  });
  assert.deepEqual(exitWarningCopy("pay-edit"), {
    message: "Tienes cambios sin guardar que no se cobrarán. ¿Seguro que quieres continuar al pago?",
    confirmLabel: "Pagar sin guardar",
  });
  assert.deepEqual(exitWarningCopy("close-create"), {
    message: "No has guardado esta orden. ¿Seguro que quieres salir?",
    confirmLabel: "Salir sin guardar",
  });
});
