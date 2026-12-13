import { test } from "node:test";
import assert from "node:assert/strict";
import { noteErrorMessage } from "./noteErrors.ts";

const cases: [string, string][] = [
  ["invoice_not_found", "No encontramos esta factura."],
  ["invoice_not_accepted", "La factura todavía no está aceptada por la DIAN; intenta más tarde."],
  ["invoice_voided", "La factura ya está anulada."],
  ["note_prefix_not_configured", "La numeración de notas no está configurada. Contacta a soporte."],
  ["quantity_exceeds_invoice", "La cantidad supera lo que queda por acreditar en esa línea."],
  ["credit_exceeds_invoice", "El valor supera lo que queda por acreditar en la factura."],
  ["invalid_concept", "Revisa los datos de la nota."],
  ["reason_required", "Revisa los datos de la nota."],
  ["invalid_line", "Revisa los datos de la nota."],
  ["invalid_request", "Revisa los datos de la nota."],
];

test("each code has its message", () => {
  for (const [code, message] of cases) {
    assert.equal(noteErrorMessage(409, { code, error: "english text" }), message, code);
  }
});

test("a provider error carries the provider's text", () => {
  assert.equal(
    noteErrorMessage(502, { code: "provider_error", error: "Rango no activo" }),
    "El proveedor de facturación respondió: Rango no activo",
  );
});

test("a plan refusal falls back to the shared message", () => {
  const message = noteErrorMessage(403, { code: "plan_required", required_plan: "einvoicing" });

  assert.match(message, /Tu plan no incluye esta función/);
});

test("an unknown code or none falls back to the backend's text", () => {
  assert.equal(noteErrorMessage(500, { error: "Internal server error" }), "Internal server error");
  assert.equal(noteErrorMessage(500, { code: "new_code", error: "algo" }), "algo");
  assert.equal(noteErrorMessage(500, {}), "HTTP error! status: 500");
});
