import { apiErrorMessage, type ErrorBodyLike } from "../../lib/api/errorMessage.ts";

const MESSAGES: Record<string, string> = {
  invoice_not_found: "No encontramos esta factura.",
  invoice_not_accepted: "La factura todavía no está aceptada por la DIAN; intenta más tarde.",
  invoice_voided: "La factura ya está anulada.",
  note_prefix_not_configured: "La numeración de notas no está configurada. Contacta a soporte.",
  quantity_exceeds_invoice: "La cantidad supera lo que queda por acreditar en esa línea.",
  credit_exceeds_invoice: "El valor supera lo que queda por acreditar en la factura.",
  invalid_concept: "Revisa los datos de la nota.",
  reason_required: "Revisa los datos de la nota.",
  invalid_line: "Revisa los datos de la nota.",
  invalid_request: "Revisa los datos de la nota.",
};

export function noteErrorMessage(status: number, body: ErrorBodyLike): string {
  if (body.code === "provider_error") {
    return `El proveedor de facturación respondió: ${body.error ?? ""}`.trim();
  }
  if (body.code && MESSAGES[body.code]) return MESSAGES[body.code];
  return apiErrorMessage(status, body);
}
