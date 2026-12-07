import { test } from "node:test";
import assert from "node:assert/strict";
import { InvoiceNoteApiError, invoiceNotesApi } from "./invoiceNotes.ts";

function stubFetch(status: number, body: unknown) {
  const calls: { url: string; init?: RequestInit }[] = [];
  globalThis.fetch = (async (url: string, init?: RequestInit) => {
    calls.push({ url, init });
    return new Response(JSON.stringify(body), { status });
  }) as typeof fetch;
  return calls;
}

const request = {
  id: "0190a000-0000-7000-8000-0000000000e1",
  bill_id: "0190a000-0000-7000-8000-0000000000b1",
  kind: "credit" as const,
  discrepancy_code: 1,
  reason: "Devolución de un plato",
  lines: [{ source_line: 0, quantity: 1 }],
};

test("create POSTs the note to the proxy", async () => {
  const calls = stubFetch(201, { id: request.id, status: "pending" });

  const note = await invoiceNotesApi.create(request);

  assert.equal(calls[0].url, "/api/invoice-notes");
  assert.equal(calls[0].init?.method, "POST");
  assert.deepEqual(JSON.parse(String(calls[0].init?.body)), request);
  assert.equal(note.status, "pending");
});

test("void POSTs the id, the bill and the reason", async () => {
  const calls = stubFetch(201, { id: "n1", kind: "void" });

  await invoiceNotesApi.void({ id: "n1", bill_id: request.bill_id, reason: "Factura emitida por error" });

  assert.equal(calls[0].url, "/api/invoice-notes/void");
  assert.equal(calls[0].init?.method, "POST");
  assert.deepEqual(JSON.parse(String(calls[0].init?.body)), {
    id: "n1",
    bill_id: request.bill_id,
    reason: "Factura emitida por error",
  });
});

test("invoice GETs the credit position of one bill", async () => {
  const calls = stubFetch(200, { bill_id: request.bill_id, lines: [] });

  await invoiceNotesApi.invoice(request.bill_id);

  assert.equal(calls[0].url, `/api/invoice-notes/invoices/${request.bill_id}`);
  assert.equal(calls[0].init?.method, undefined);
});

test("the list forwards only the filters given", async () => {
  const calls = stubFetch(200, { items: [], total_count: 0, page: 1, page_size: 20 });

  await invoiceNotesApi.list();
  await invoiceNotesApi.list({ bill_id: "b1", page: 2, page_size: 10 });

  assert.equal(calls[0].url, "/api/invoice-notes");
  assert.equal(calls[1].url, "/api/invoice-notes?bill_id=b1&page=2&page_size=10");
});

test("a 422 keeps the backend's code and body", async () => {
  stubFetch(422, { error: "Credit exceeds what remains on the invoice", code: "credit_exceeds_invoice" });

  await assert.rejects(invoiceNotesApi.create(request), (err: unknown) => {
    assert.ok(err instanceof InvoiceNoteApiError);
    assert.equal(err.status, 422);
    assert.equal(err.code, "credit_exceeds_invoice");
    assert.equal(err.body.code, "credit_exceeds_invoice");
    return true;
  });
});

test("a 502 from the provider keeps its text", async () => {
  stubFetch(502, { error: "Rango no activo", code: "provider_error" });

  await assert.rejects(invoiceNotesApi.void({ id: "n1", bill_id: "b1", reason: "motivo" }), (err: unknown) => {
    assert.ok(err instanceof InvoiceNoteApiError);
    assert.equal(err.status, 502);
    assert.equal(err.code, "provider_error");
    assert.equal(err.body.error, "Rango no activo");
    return true;
  });
});
