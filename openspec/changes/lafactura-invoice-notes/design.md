# Design

## Context

See proposal.md for the motivation and specs/invoice-notes/spec.md for the behavior. The current state that shapes the approach:

- **LaFactura client.** `backend/internal/platform/httpclient/electronic_invoice.go` talks to `facturacion.v30` with `Authorization: Basic`. It uses one global credential set (`config.ElectronicInvoice`), not per organization. It fails on HTTP status != 200 and on a body `invoiceResult.status.code` != 200. `Get(tascode)` reads `process` but drops it (`:590-595`).
- **No recorded acceptance.** Nothing stores whether LaFactura accepted an invoice. A bill has `tascode`, `cufe` and `document_url` only (`billModel`, `open_bill_repository.go:411-431`).
- **Where the invoiced lines are.** `bill_products` has no sale-time price or taxes. The lines actually sent live in `pending_invoices.request_payload`, a marshalled `dto.CreateElectronicInvoiceRequest` whose `Bill.Products[]` carries `Quantity`, `Total` (base) and `Taxes[]` (`percent`, `taxAmount`). Bills invoiced through the older synchronous `POST /api/invoices` have no pending row.
- **Manual-create precedent.** Support documents call LaFactura synchronously inside a `postgres.TenantTx` and roll back on a provider error (`support_document_repository.go:70-150`).
- **Status job.** An hourly cron fetches the PDF and XML for documents without a `document_url` (`document_url_maintenance_service.go`, `scheduler.go:78-100`).
- **Access control.**
  - Permissions are Go constants. Admin gets `AllPermissions()` (`role_permissions.go:60`).
  - The plan gate matches route prefixes in `plans.Routes` (`plans.go:44-57`), checked inside `JWTAuthMiddleware`.
  - Tenancy comes from `tenant.RequireOrg(ctx)` and `postgres.TenantDB`/`TenantTx`.
- **Settings.** E-invoicing settings live in `organization_einvoicing` (cloud only; the edge drops it). They are set only through `PUT /api/platform/organizations/:id/einvoicing` with the admin API key.

## Goals / Non-Goals

**Goals:**
- One synchronous request per note: validate, lock, send to LaFactura, store. A failure stores nothing.
- The credit cap holds under concurrency (spec: "Two credits at the same time").
- The note domain stays provider-neutral, so `dian-direct-einvoice` can add its adapter behind the same port.

**Non-Goals:**
- Notes on support documents (Documento Ajuste Soporte).
- Withholdings (`whTaxes`), allowances on note lines, and `documento_gn`, meaning self-managed note numbering.
- Recording acceptance on invoices themselves.
- A frontend for e-invoicing settings.
- Fixing the invoice list's existing `submission_status` and `total` mismatches.

## Decisions

### D1. Acceptance is checked live at issue time

Before locking anything, the service calls `ElectronicInvoiceClient.Get(bill.Tascode)` and requires `StatusCode == 200 && Process == 2`. Otherwise it returns `ErrInvoiceNotAccepted` (409). A transport error returns `ErrProviderUnavailable` (502).

To support this, `dto.VerifyInvoiceStatusResponse` gains `Process int`, set from `verifyStatusDocument.Process` in `Get`.

*Alternative:* add an acceptance column to bills, filled by the URL job. Rejected because it touches the edge-synced `bills` table on both schemas and is wrong for up to an hour after issue.

### D2. Invoice lines come from the submitted payload

`PendingInvoiceRepository.FindSubmittedPayloadByBillID(ctx, billID)` returns the `request_payload` of the bill's row with `status = 'submitted'`, or `nil, nil` when there is none. The service unmarshals it into `dto.CreateElectronicInvoiceRequest` and builds the invoice lines as follows:

- **Product lines.** The index is the position in `Bill.Products`. The fields are:
  - `description = Name`
  - `code = Code`
  - `quantity = Quantity`
  - `vat_rate` and `ico_rate` = the `percent` of the `VAT`/`ICO` tax ÷ 100, or `0` when absent
  - `total_with_taxes = Total + Σ Taxes[].TaxAmount`
  - `unit_price_with_taxes = total_with_taxes / Quantity`, rounded to 2 decimals
- **Delivery-fee line.** When `Bill.DeliveryFee > 0`, one extra line is appended at the next index: `description "Domicilio"`, `code "DOMICILIO"`, `quantity 1`, `ico_rate = DeliveryFeeICORate`, `total_with_taxes = DeliveryFee`.
- **No payload.** `lines_available = false` and `lines = []`. Credit notes then use free-form lines only, within the cap.

### D3. Line math reuses `bill.SplitLine`

Every note line is computed with `bill.SplitLine(unitPriceWithTaxes, quantity, vatRate, icoRate)` (`aggregate/bill/bill_product.go:37`), with one exception. A sourced line whose quantity equals the invoice line's full quantity, with nothing credited on that line yet, copies the invoice line's `Total` and tax amounts exactly, so that crediting everything never drifts by a cent.

For each line:
- `total` = the base;
- `unitPrice` = base / quantity, rounded to 2 decimals;
- the taxes use `VAT → "01"` and `ICO → "04"`, with `percent` = rate × 100 to 2 decimals.

For the header:
- `totalAmount` = Σ base
- `taxAmount` = Σ taxes
- `discountAmount = extraAmount = "0.00"`
- `payAmount` = `totalAmount + taxAmount`
- `note1` = `utils.NumberToWords(payAmount)`
- `note2` = the reason

For a sourced line (`source_line` not null) on a credit note, the server ignores any description, code, price and rates the client sends and uses the invoice line's.

### D4. One transaction, lock the bill, call the provider inside

`InvoiceNoteRepository.CreateLocked` runs in `postgres.TenantTx`:

1. `SELECT id, tascode, pay_amount FROM bills WHERE id = ? FOR UPDATE`, tenant-scoped. No row returns `ErrInvoiceNotFound`.
2. Build the `dto.InvoiceNoteLedger` from that bill's notes with `status <> 'rejected'`:
   - `credited_amount` = Σ `pay_amount` of kinds `credit` and `void`;
   - `voided` = a `void` exists, or a `credit` with `discrepancy_code = 2`;
   - `credited_quantity` per `source_line`.
3. Call `guard(ledger)`, the service's cap, void and quantity checks. On error, roll back.
4. Insert the note with `status 'pending'`.
5. Call `issue(ctx)`, the provider. On error, roll back.
6. Update `tascode`, `document_number` and `cude`. Commit.

Holding the row lock across one HTTP call is acceptable for a manual, low-volume action. The `httpclient.Client` timeout bounds the wait. This matches the support-document precedent.

*Alternative:* insert a "sending" row, commit, then call the provider. Rejected because it needs a retry state machine and a reconciliation path for an outcome that never arrived.

### D5. Idempotency through a client id sent as `intID`

The request carries `id`, a UUID the page generates when the form opens. The service first calls `FindByID(ctx, id)`, tenant-scoped. If the note exists, it is returned with `200` and nothing is sent.

If the transaction rolls back after LaFactura created the document (for example, a commit failure), the retry sends the same `intID`. LaFactura deduplicates on `intID`; this needs validation (see Security).

The id never collides across organizations in practice. A forged id that belongs to another organization is invisible to the tenant-scoped lookup, so its insert fails on the primary key and returns 500. That leaks nothing.

### D6. Note numbering

The adapter sends `prefix`: `credit_note_prefix` for credit notes and voids, `debit_note_prefix` for debit notes. It also sends `debit_note_range_key` as `rangeKey` on debit notes only, and only when it is non-empty (`omitempty`). It does not send `documento_gn`, so LaFactura assigns the number, exactly as it does for invoices today. The returned `document` (for example `NCR-0000002`) is stored as `document_number`.

A missing prefix for the requested kind returns `ErrNotePrefixNotConfigured` (409).

### D7. Void uses `deleteInvoice`

`VoidInvoice` posts `{"deleteInvoice": {tascode, intID, description, prefix}}` to `/facturacion.v30/creditNote/`.

The guard refuses a void when `credited_amount > 0`; the error is `credit_exceeds_invoice` (spec: "Void after a partial credit"). It also refuses when the invoice is already voided.

The stored row has `kind = 'void'`, `discrepancy_code = NULL`, `lines = '[]'`, `pay_amount = bill.pay_amount`, and `total_amount = tax_amount = 0`. LaFactura computes the void's amounts.

### D8. Response parsing tolerates the wiki's variants

The note responses use `invoiceResult.document`, while the invoice create response uses `documento`. The void example also returns `status.code` as the string `"200"`.

A single `noteResult` struct handles both. It has `Document` and `Documento` fields, uses whichever has a non-empty `tascode`, and reads `status.code` into a `flexibleInt` type that accepts a JSON number or string. CUDE is read from `CUDE`.

### D9. Status job

The job runs on the new cron `INVOICE_NOTE_STATUS_CRON` (default `*/10 * * * *`, validated with `validateCronExpression` as `STOCK_RECONCILE_CRON` is at `config/cloud.go:108-109`). `cron.NewScheduler` (`scheduler.go:30`) gains:
- the parameter `invoiceNoteService *service.InvoiceNoteService` after `stockReconciliation`;
- the parameter `invoiceNoteStatusCron string` after `stockReconcileCron`.

`registerJobs` registers the job `updateInvoiceNoteStatuses`, which runs `forEachOrganization("updateInvoiceNoteStatuses", service.EInvoicingOrganizations, invoiceNoteService.UpdatePendingStatuses)`, like `submitPendingInvoicesJob` (`:180`). `DocumentURLMaintenanceService` is not changed.

`UpdatePendingStatuses(ctx)` takes up to 50 pending notes of the context's organization, oldest first. For each note it calls `Get(note.Tascode)`:
- **`StatusCode == 200 && Process == 2 && PDF != ""`:** mark `accepted`, set `document_url = PDF`, download the PDF and XML, and upload them to `{org}/invoice_notes/{id}.pdf|.xml` with the same helpers as `invoice_service.go:241-277`.
- **`Process > 90`:** mark `rejected` with `provider_message = StatusText`.
- **Anything else:** leave the note pending.

An error on one note is logged and does not stop the others. The function returns nil unless `ListPending` fails.

### D10. Permissions, plan, routes

- **Permissions:** two new ones, `invoice-notes:read` and `invoice-notes:create`.
  - Admin gets both through `AllPermissions()`.
  - Manager and Accountant get `invoice-notes:read`.
  - Only Admin can create.
- **Plan:** `plans.Routes` gains `{Prefix: "/api/invoice-notes", Feature: FeatureEInvoicing}`.
- **Routes:** all cloud only, registered in `routes_cloud.go` after the support-document routes:

| Method | Path | Permission | Handler |
|---|---|---|---|
| GET | `/api/invoice-notes` | `invoice-notes:read` | `ListNotesHandler` |
| GET | `/api/invoice-notes/invoices/:bill_id` | `invoice-notes:read` | `InvoiceForNotesHandler` |
| POST | `/api/invoice-notes` | `invoice-notes:create` | `CreateNoteHandler` |
| POST | `/api/invoice-notes/void` | `invoice-notes:create` | `VoidInvoiceHandler` |

### D11. Validation limits and error codes

**Request limits:**
- `reason`: 5–500 characters after trimming.
- `lines`: 1–100.
- `quantity`: an integer from 1 to 10000.
- `unit_price_with_taxes`: a decimal string > 0 and ≤ 1,000,000,000 with at most 2 decimals.
- `vat_rate`: one of `0`, `0.05`, `0.19`.
- `ico_rate`: one of `0`, `0.08`.
- `description`: 1–200 characters.
- `code`: 0–50 characters, defaulting to `"NOTA"`.
- `kind`: `credit` or `debit`.
- `discrepancy_code`: 1–5 for a credit note, 1–4 for a debit note.
- `source_line`: allowed only on a credit note, and must be a valid index into the invoice lines; otherwise `invalid_line`.
- List `page_size`: default 20, max 100.

**Error codes.** The handler maps errors in `InvoiceNoteHandler.respondError`. Every body is `{"error": <message>, "code": <code>}`:

| Error | HTTP | code | message |
|---|---|---|---|
| bind / malformed JSON | 400 | `invalid_request` | `Invalid request body` |
| `ErrInvalidConcept` | 400 | `invalid_concept` | `Invalid correction concept for this note type` |
| `ErrReasonRequired` | 400 | `reason_required` | `Reason must be 5 to 500 characters` |
| `ErrInvalidLine` | 400 | `invalid_line` | `Invalid note line` |
| `ErrInvoiceNotFound` | 404 | `invoice_not_found` | `Invoice not found` |
| `ErrInvoiceNotAccepted` | 409 | `invoice_not_accepted` | `The invoice is not accepted by the provider` |
| `ErrInvoiceVoided` | 409 | `invoice_voided` | `The invoice is voided` |
| `ErrNotePrefixNotConfigured` | 409 | `note_prefix_not_configured` | `Note numbering is not configured` |
| `ErrQuantityExceedsInvoice` | 422 | `quantity_exceeds_invoice` | `Quantity exceeds what remains on the invoice line` |
| `ErrCreditExceedsInvoice` | 422 | `credit_exceeds_invoice` | `Credit exceeds what remains on the invoice` |
| `*ProviderError` | 502 | `provider_error` | the provider's `status.text` |
| `ErrProviderUnavailable` | 502 | `provider_error` | `The invoicing provider did not answer` |

Errors are sentinels in a new file, `backend/internal/domain/error/invoice_note_error.go`. `ProviderError{Text string}` is returned by the adapter when `status.code != 200`.

### D12. Credited amount on the invoice list

`dto.InvoiceListItem` gains `credited_amount` (a decimal string) and `voided` (bool). `BillRepository.FindByCriteria` (`bill_repository.go:253`) computes both with a `LEFT JOIN LATERAL` over `invoice_notes` with `status <> 'rejected'`, using the D4 definitions. The CSV export is unchanged.

### D13. API shapes

**`POST /api/invoice-notes`.** Request:

```json
{"id":"uuid","bill_id":"uuid","kind":"credit","discrepancy_code":1,"reason":"Devolución de un plato",
 "lines":[{"source_line":0,"quantity":1},
          {"source_line":null,"description":"Ajuste","code":"AJUSTE","quantity":1,"unit_price_with_taxes":"5000.00","vat_rate":"0","ico_rate":"0.08"}]}
```

Responses: `201` with a new note, or `200` with an existing one. A note has this shape:

```json
{"id":"uuid","bill_id":"uuid","kind":"credit|debit|void","discrepancy_code":1,"reason":"...","status":"pending|accepted|rejected",
 "document_number":"NCR-0000002","cude":"...","tascode":"...","total_amount":"4629.63","tax_amount":"370.37","pay_amount":"5000.00",
 "lines":[{"source_line":0,"description":"...","code":"...","quantity":1,"unit_price_with_taxes":"5000.00","vat_rate":"0","ico_rate":"0.08","total":"4629.63","tax_amount":"370.37"}],
 "document_url":null,"provider_message":null,"created_by":"uuid","created_at":"RFC3339"}
```

**`POST /api/invoice-notes/void`:** request `{"id","bill_id","reason"}`, same responses.

**`GET /api/invoice-notes?bill_id=&page=&page_size=`:** returns `{"items":[note],"total_count":n,"page":p,"page_size":s}`, ordered by `created_at DESC`.

**`GET /api/invoice-notes/invoices/:bill_id`:** returns:

```json
{"bill_id":"uuid","tascode":"...","cufe":"...","pay_amount":"100000.00","credited_amount":"30000.00","remaining_credit":"70000.00","voided":false,
 "lines_available":true,
 "lines":[{"index":0,"description":"...","code":"...","quantity":2,"credited_quantity":1,"unit_price_with_taxes":"50000.00","vat_rate":"0","ico_rate":"0.08","total_with_taxes":"100000.00"}]}
```

This endpoint does not call LaFactura. On this read endpoint only, a bill without a `tascode` returns `404 invoice_not_found` (the service maps an empty `Tascode` to `ErrInvoiceNotFound`); on create and void it returns `409 invoice_not_accepted` (D16).

### D15. Spanish copy

**Credit-note concepts:** 1 `Devolución parcial de bienes o no aceptación parcial del servicio`, 2 `Anulación de factura electrónica`, 3 `Rebaja o descuento parcial o total`, 4 `Ajuste de precio`, 5 `Otros`.

**Debit-note concepts:** 1 `Intereses`, 2 `Gastos por cobrar`, 3 `Cambio del valor`, 4 `Otros`.

**Status badges:** `pending` `En proceso`, `accepted` `Aceptada`, `rejected` `Rechazada`. **Kinds:** `credit` `Nota crédito`, `debit` `Nota débito`, `void` `Anulación`.

**Buttons and titles:** `Nota crédito`, `Nota débito`, `Anular factura`, `Agregar línea`, `Revisar nota`, `Emitir nota`, `Cancelar`. Confirmation text: `Vas a emitir una {kind} por {pay_amount} sobre la factura {cufe corto}. Esta acción se envía a la DIAN y no se puede deshacer.` Void confirmation: `Vas a anular la factura completa por {pay_amount}. Esta acción se envía a la DIAN y no se puede deshacer.`

**Error messages by `code`** (`frontend/components/invoice-notes/noteErrors.ts`, `noteErrorMessage(status, body)`; `plan_required` and unknown codes fall back to `apiErrorMessage` in `frontend/lib/api/errorMessage.ts`):

| code | message |
|---|---|
| `invoice_not_found` | `No encontramos esta factura.` |
| `invoice_not_accepted` | `La factura todavía no está aceptada por la DIAN; intenta más tarde.` |
| `invoice_voided` | `La factura ya está anulada.` |
| `note_prefix_not_configured` | `La numeración de notas no está configurada. Contacta a soporte.` |
| `quantity_exceeds_invoice` | `La cantidad supera lo que queda por acreditar en esa línea.` |
| `credit_exceeds_invoice` | `El valor supera lo que queda por acreditar en la factura.` |
| `invalid_concept`, `reason_required`, `invalid_line`, `invalid_request` | `Revisa los datos de la nota.` |
| `provider_error` | `El proveedor de facturación respondió: {error}` |

### D16. Order of checks on create and void

`CreateNote` runs these steps in order and stops at the first error. `VoidInvoice` runs the same steps, skipping 1's line rules and 5.
1. **Validate the request** (D11): kind, concept, reason, line count, line fields. For a debit note, a `source_line` gives `ErrInvalidLine`.
2. **Idempotency:** `FindByID(id)`. If found, return it with `created = false`.
3. **Settings:** `orgID := tenant.RequireOrg(ctx)`, then `EInvoicingSettingsRepository.Get(ctx, orgID)`. `ErrEInvoicingNotConfigured`, or an empty prefix for the kind (credit and void use `CreditNotePrefix`; debit uses `DebitNotePrefix`), gives `ErrNotePrefixNotConfigured`.
4. **Invoice:** `GetInvoiceForNotes(billID)`. A missing bill gives `ErrInvoiceNotFound`; an empty `Tascode` gives `ErrInvoiceNotAccepted`.
5. **Lines:** when any line has a `source_line`, load the invoice lines (D2). No payload, or an index out of range, gives `ErrInvalidLine`. Build every line (D3).
6. **Acceptance:** `Get(tascode)` (D1).
7. **Issue:** `CreateLocked`, whose guard checks voided (`ErrInvoiceVoided`), then quantity per source line (`ErrQuantityExceedsInvoice`), then the cap for credit and void (`ErrCreditExceedsInvoice`).

### D14. Frontend

**Page.** `/invoice-notes` is listed in nav item `"Notas crédito/débito"`: group `finanzas`, `INVOICE_NOTES_READ`, `cloudOnly`, placed after Facturas. Its plan entry is `["/invoice-notes","einvoicing"]`.

**Without `bill_id`,** the page lists all notes. **With `?bill_id=`,** it shows:
- the invoice summary (CUFE, paid, credited, remaining, voided);
- that invoice's notes;
- three buttons, Nota crédito, Nota débito and Anular, behind `INVOICE_NOTES_CREATE` and disabled when the invoice is voided.

**Form.** `InvoiceNoteForm` is a modal followed by a confirmation modal, as in `SupportDocumentForm`.
- A credit note starts with one row per invoice line. Each row has a quantity input from 0 to `quantity - credited_quantity`, and rows with 0 are dropped on submit.
- "Agregar línea" adds a free-form row with description, quantity, tax-inclusive price, and a tax select: `Sin impuesto`, `IVA 19%`, `IVA 5%` or `INC 8%`.
- A debit note has free-form rows only.
- The concept select shows the D15 labels.
- Totals preview with `noteTotals.ts`, a pure TypeScript port of D3. The server stays authoritative.
- The note `id` is `crypto.randomUUID()`, generated when the modal opens.

**Invoices list.** Each row with a `tascode` gets a "Notas" link to `/invoice-notes?bill_id=<id>`, gated by `INVOICE_NOTES_READ`, and a badge: `Anulada`, or `Acreditado $X` when `credited_amount > 0`.

## Security

**Attack classes considered:** missing tenant or owner enforcement (DATA-ISOLATION-AND-LIFECYCLE.md), policy and query disagreement, race conditions with business impact (ATTACK-CLASSES.md), resource accumulation (RESOURCE-EXHAUSTION-AND-AVAILABILITY.md) and error disclosure.

| Boundary | Lower-trust principal and input | Control, and where it is enforced | Protected resource | If it fails |
|---|---|---|---|---|
| Role | A staff user without create rights, using `POST /api/invoice-notes` and `/void` | `RequirePermission(permissions.InvoiceNotesCreate)` in `routes_cloud.go` | The organization's fiscal record | A cashier issues credit notes that reduce reported sales |
| Plan | An organization below `einvoicing`, using `/api/invoice-notes*` | The `plans.Routes` entry, checked in `JWTAuthMiddleware` | The paid feature | A free organization issues fiscal documents |
| Tenant | An authenticated user of org A, sending `bill_id` and `id` | Every read and write through `postgres.TenantDB`/`TenantTx`. The bill lock query is tenant-scoped (`invoice_note_repository.go` `CreateLocked`, `GetInvoiceForNotes`). `FindSubmittedPayloadByBillID` is tenant-scoped | Org B's invoices, tascodes and notes | Org A issues a note against org B's invoice, using the shared LaFactura account, which has no per-organization check |
| Business integrity | An authorized user sending concurrent or oversized credits | The `SELECT … FOR UPDATE` on the bill, plus the guard inside the same transaction (D4) | The invoice's credit cap | Over-crediting is accepted by LaFactura and books go wrong |
| Provider | Server to LaFactura over HTTPS with global Basic credentials | The existing `httpclient.Client`. The credentials are never logged; `ProviderError` carries only `status.text` | LaFactura credentials | Credential leak |
| Resource | An authorized user sending a huge line list | Gin's body binding plus D11 limits (100 lines, string lengths), checked before any provider call | Cloud API and LaFactura quota | Slow requests, wasted provider calls |

**Needs validation (outside the repo):**
- **LaFactura deduplicates on `intID` for notes.** Check in habilitación by sending the same credit note twice and confirming the second returns the same `tascode`.
- **The account has active `creditNote` and `debitNote` ranges.** Check with `getRanges` (`type: creditNote|debitNote`) before enabling the feature for an organization.
- **Whether the credit note needs `rangeKey`.** Send one without it in habilitación.
- **Whether `verifyStatus` on a note `tascode` returns `process`, `PDF` and `ATTACHED`** as it does for invoices.

**Review of the implementation (task 7.1).** Each row of the table above, checked against the diff:

| Boundary | Result |
|---|---|
| Role | `POST /api/invoice-notes` and `/void` use `RequirePermission(InvoiceNotesCreate)`; only Admin holds it (`TestInvoiceNoteHandler_MissingPermission`). |
| Plan | `/api/invoice-notes` is in `plans.Routes`; `TestStarterPlan_RefusesInvoiceNotes` and the all-routes sweep refuse a starter organization on all four routes. |
| Tenant | Every `invoice_notes`, `bills` and `pending_invoices` query goes through `TenantDB`/`TenantTx`; the insert stamps `organization_id` from the context; the list's lateral join also matches `organization_id`. Integration tests: `OtherOrganizationBill`, `FindSubmittedPayloadByBillID` (another org), `List` (another org). The `tascode` sent to the provider always comes from the tenant-scoped bill or note row, never from the request. |
| Business integrity | `SELECT … FOR UPDATE` on the bill, the ledger read, the guard, the insert and the provider call share one transaction (`TestInvoiceNoteRepository_ConcurrentCredits`: one of two 60.000 credits wins). The insert runs before the provider call, so a colliding id never reaches the provider. |
| Provider | The note adapter never puts the response body in an error and never logs; `ProviderError` carries only `status.text`; the handler answers a transport failure with a fixed message. The service strips the URL from a failed PDF/XML download, since a provider link can carry a signed token. |
| Resource | Limits are checked before any provider call (100 lines, string lengths, 1 MB body). A price or rate with a huge exponent (`1e99999999`) is refused before any comparison, which would otherwise allocate a huge integer. |
| Fiscal document only | The service takes no stock, payment, cash or bill-writing port. The repository writes only `invoice_notes`; the bill is read `FOR UPDATE` and left untouched (`TestInvoiceNoteRepository_BillUnchanged`, including `updated_at`). |

Findings fixed in this change:
- **The shared HTTP client has no timeout**, so D4's "the `httpclient.Client` timeout bounds the wait" did not hold: a provider that never answers would keep the invoice's row lock and a database connection open. `postNote` now bounds each call to 30 seconds.
- **Huge-exponent decimals** in line prices and rates (above).
- **Provider document links in logs** (above).

Deviations from the design:
- **D2, delivery-fee line.** The stored payload's `Bill.Products` already ends with the delivery-fee line (the submission service appends it before it stores the payload), so appending another one would duplicate it. The lines are read as stored.
- **Migration number.** `000103` to `000105` were taken on `main` (`contacts_optional_phone`, `agent_channel_identity`, `add_product_photo_key`); the migration is `000106`.

Scope added during local testing (2026-12-12):
- **Cloud bills lost their line quantities.** `BillRepository.Create`, used by the cloud's `pay-order` and manual `POST /api/invoices`, saved every `bill_products` row with the default quantity 1. The submission job rebuilds the invoice from those rows, so any line with more than one unit made LaFactura refuse the invoice (`payAmount no es el esperado`), retried forever. Bills synced from the edge were not affected. This blocked the notes test ("1 of 2 units") and is fixed here: the rows take the quantities from the bill's lines (`TestBillRepository_Create_KeepsLineQuantities`).
- **Manual invoice form** showed tax rates as raw fractions ("ICO: 0.08%"); it now shows percentages.
- **Notes page** explains that notes are issued from an invoice's **Notas** link in Facturas.
- **Note items need `brand` and `model`.** Implementation Map §1 had them empty; LaFactura refuses that (`creditNote/items(1)/brand no puede estar vacio`). Note items send `"unknown"`, the invoice path's fallback for a product without a category.

**Sandbox run (2026-12-12), cloud backend against `play.tas-la.com`:** a void (`NCR262`) and a credit note of 1 of 2 units of an INC 8% line (`NCR263`: base 46296.30, INC 3703.70, total 50000.00) were issued and both reached `accepted` with their PDF within a minute. Resending the credit note's `id` returned `200` and the same note. Saving the PDF and XML copies failed locally (no reachable storage); see the follow-up below.

**Follow-up (not in this change):** the status job only reads `pending` notes, so a note that is accepted while storage is unreachable never gets its PDF/XML copies retried (`document_url`, the provider link, is still set).

**Validation results.** Checked against the sandbox (`play.tas-la.com`) on 2026-12-12:
- **Ranges:** `getRanges` (`POST /facturacion.v30/general/`, `{"getRanges":{"mode":"active","type":"creditNote"|"debitNote"}}`) lists one active range per type, each with a `prefix` and a `rangeKey`.
- **Credit note and `rangeKey`:** a credit note needs a `prefix` or a `rangeKey`. Without `prefix`, LaFactura answers `1130 el parametro: 'creditNote/rangeKey' no fue encontrado`. With `prefix` alone, it gets past numbering (the next error is `1141`, an unknown `tascode`). Sending `prefix` is enough, so `credit_note_prefix` stays required.
- **Invoice not approved:** LaFactura itself refuses a note whose `tascode` is unknown or not approved by the DIAN (`1141`).

Still open: `intID` deduplication for notes, and whether `verifyStatus` on a note `tascode` returns `process`, `PDF` and `ATTACHED`. The code relies on the second for the status job and on the first for retries after a lost response.

## Risks / Trade-offs

- **The bill row is locked during a slow LaFactura call.** The lock covers one bill only. Paying or editing that bill already happened long before, so nothing contends except another note on the same invoice.
- **The live acceptance check fails when LaFactura is down.** The note cannot be issued; it returns 502 and the user retries. This is acceptable, because the note itself needs LaFactura anyway.
- **The payload may be missing or rebuilt.** A rebuilt payload keeps the invoice's number and holds the lines actually re-sent, so the lines stay right. A missing payload falls back to free-form lines.
- **Cloud migration number collision with in-flight changes such as `tips`.** Renumber at merge time. The tasks name `000103`, the next free number on `main` today.
- **LaFactura numbers the notes.** If the account is configured for self-managed numbering, notes are refused, and the error text will say so. Add `documento_gn` in a later change if that happens.

## Migration Plan

1. Merge and deploy the cloud backend. Migration `000106` creates `invoice_notes` and adds three columns to `organization_einvoicing`, with defaults of `''`.
2. For each organization, activate the NC and ND ranges in LaFactura, then set `credit_note_prefix`, `debit_note_prefix` and `debit_note_range_key` through `PUT /api/platform/organizations/:id/einvoicing`.
3. Deploy the frontend.

**Rollback:** the down migration drops `invoice_notes` and the three columns. Notes already issued at LaFactura remain valid there.

## Open Questions

- Whether LaFactura returns the CUDE in `verifyStatus` for notes. If it does, the job overwrites an empty `cude`. This is deferrable and does not change the design.

## Implementation Map

### §1 Provider adapter (`tasks.md` §1)
- Edit `backend/internal/domain/ports/electronic_invoice_client.go:9`. Add:
  ```go
  CreateCreditNote(ctx context.Context, req *dto.CreateInvoiceNoteProviderRequest) (*dto.IssuedInvoiceNote, error)
  CreateDebitNote(ctx context.Context, req *dto.CreateInvoiceNoteProviderRequest) (*dto.IssuedInvoiceNote, error)
  VoidInvoice(ctx context.Context, req *dto.VoidInvoiceProviderRequest) (*dto.IssuedInvoiceNote, error)
  ```
- New `backend/internal/domain/dto/invoice_note.go`. Copy the style of `dto/support_document.go`. It holds:
  - `type InvoiceNoteKind string` (`credit`, `debit`, `void`)
  - `type InvoiceNoteStatus string` (`pending`, `accepted`, `rejected`)
  - `CreateInvoiceNoteProviderRequest{ID, Prefix, RangeKey, Tascode, DiscrepancyCode int, Reason string; Lines []InvoiceNoteLine; TotalAmount, TaxAmount, PayAmount decimal.Decimal}`
  - `VoidInvoiceProviderRequest{ID, Prefix, Tascode, Reason string}`
  - `IssuedInvoiceNote{Tascode, DocumentNumber, CUDE string}`
  - `InvoiceNoteLine{SourceLine *int; Description, Code string; Quantity int; UnitPriceWithTaxes, VATRate, ICORate, Total, TaxAmount decimal.Decimal; Taxes []InvoiceTax}` (JSON tags as in D13; `Taxes` has `json:"-"`)
  - `InvoiceNote`, `CreateInvoiceNoteRequest`, `VoidInvoiceRequest`, `InvoiceNoteLedger{CreditedAmount decimal.Decimal; Voided bool; CreditedQuantity map[int]int}`, `InvoiceForNotes`, `InvoiceLineForNotes`, `InvoiceNoteFilter{BillID string; Page, PageSize int}`, `InvoiceNoteListResponse`
- Edit `backend/internal/domain/dto/electronic_invoice.go:88-93`: add `Process int` to `VerifyInvoiceStatusResponse`.
- Edit `backend/internal/platform/httpclient/electronic_invoice.go`:
  - In `Get` (`:590-595`), set `Process`.
  - Add the request structs `creditNoteRequest{CreditNote noteRequestData "creditNote"}`, `debitNoteRequest{DebitNote noteRequestData "debitNote"}` and `deleteInvoiceRequest{DeleteInvoice deleteInvoiceData "deleteInvoice"}`.
  - `noteRequestData` holds `prefix`, `rangeKey,omitempty`, `tascode`, `intID` (the note's UUID string), `issueDate` (`time.Now().In(America/Bogota).Format("20060102")`), `issueTime` (`Format("150405")`), `discrepancyCode` (`strconv.Itoa`), `note1`, `note2`, `amounts` (a new standalone `noteAmounts{TotalAmount, DiscountAmount, ExtraAmount, TaxAmount, PayAmount string}` with JSON `totalAmount`, `discountAmount`, `extraAmount`, `taxAmount`, `payAmount`; it does not embed `invoiceAmounts`), and `items` (reuse `invoiceItem` `:114` with `brand`/`model` empty, and `invoiceTax` `:135`).
  - Add `noteResult` and `flexibleInt` (D8).
  - Add a shared `postNote(ctx, path string, body any) (*dto.IssuedInvoiceNote, error)` that copies the request, auth and error handling of `Create` (`:336-377`).
  - Add the three methods. Dates use America/Bogota, as at `:233-243`.
- Edit `backend/internal/platform/httpclient/electronic_invoice_test.go`: copy `TestCreate_Success` (`:81`) and `TestCreate_APIError` (`:204`), using `createTestClient` (`:18`).
- Run `make generate-mocks` (`backend/Makefile:97`) to regenerate `internal/domain/ports/mocks/mock_ElectronicInvoiceClient.go`.
- New `backend/internal/domain/error/invoice_note_error.go` (D11 sentinels and `ProviderError`). Copy `domain/error/einvoicing_error.go`.

### §2 Schema, settings and repository (`tasks.md` §2)
- New `backend/internal/platform/postgres/migrations/cloud/000103_create_invoice_notes.up.sql` and `.down.sql`. Copy the style of `cloud/000096_add_organization_plans_and_signup.up.sql`:
  ```sql
  CREATE TABLE invoice_notes (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id),
    bill_id UUID NOT NULL REFERENCES bills(id),
    kind VARCHAR(8) NOT NULL CHECK (kind IN ('credit','debit','void')),
    discrepancy_code SMALLINT NULL,
    reason TEXT NOT NULL,
    prefix VARCHAR(16) NOT NULL,
    lines JSONB NOT NULL DEFAULT '[]',
    total_amount NUMERIC(19,4) NOT NULL DEFAULT 0,
    tax_amount NUMERIC(19,4) NOT NULL DEFAULT 0,
    pay_amount NUMERIC(19,4) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','rejected')),
    tascode VARCHAR(255) NULL, document_number VARCHAR(64) NULL, cude VARCHAR(255) NULL,
    provider_message TEXT NULL, document_url TEXT NULL, pdf_storage_path TEXT NULL, xml_storage_path TEXT NULL,
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP);
  CREATE INDEX idx_invoice_notes_bill ON invoice_notes (organization_id, bill_id);
  CREATE INDEX idx_invoice_notes_pending ON invoice_notes (organization_id, created_at) WHERE status = 'pending';
  ALTER TABLE organization_einvoicing
    ADD COLUMN credit_note_prefix VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN debit_note_prefix VARCHAR(16) NOT NULL DEFAULT '',
    ADD COLUMN debit_note_range_key VARCHAR(64) NOT NULL DEFAULT '';
  ```
  Down: `DROP TABLE invoice_notes;` and `ALTER TABLE organization_einvoicing DROP COLUMN credit_note_prefix, DROP COLUMN debit_note_prefix, DROP COLUMN debit_note_range_key;`
- E-invoicing settings, three fields `CreditNotePrefix`, `DebitNotePrefix`, `DebitNoteRangeKey` (JSON `credit_note_prefix`, `debit_note_prefix`, `debit_note_range_key`), added in:
  - `backend/internal/domain/dto/einvoicing_settings.go`
  - `dto/organization.go:114` (`SetEInvoicingRequest`)
  - `repository/einvoicing_settings_repository.go:16` (model) and `:42-73` (Upsert and mapping)
  - `service/organization_service.go:290` (`SetEInvoicing`) and `:502` (`validateEInvoicingPrefixes`). The new prefixes follow the same rule as the existing ones when non-empty. The range key is 0–64 characters.
- New port `backend/internal/domain/ports/invoice_note_repository.go`:
  ```go
  type InvoiceNoteRepository interface {
    FindByID(ctx context.Context, id string) (*dto.InvoiceNote, error) // nil, nil when absent
    GetInvoiceForNotes(ctx context.Context, billID string) (*dto.InvoiceForNotes, *dto.InvoiceNoteLedger, error) // header fields only (Lines empty); ErrInvoiceNotFound only when the organization has no such bill; a bill without tascode returns Tascode ""
    CreateLocked(ctx context.Context, note *dto.InvoiceNote,
      guard func(bill *dto.InvoiceForNotes, ledger *dto.InvoiceNoteLedger) error,
      issue func(ctx context.Context) (*dto.IssuedInvoiceNote, error)) error
    List(ctx context.Context, filter dto.InvoiceNoteFilter) (*dto.InvoiceNoteListResponse, error)
    ListPending(ctx context.Context, limit int) ([]*dto.InvoiceNote, error)
    MarkAccepted(ctx context.Context, id, documentURL string) error
    MarkRejected(ctx context.Context, id, message string) error
    UpdateStoragePaths(ctx context.Context, id, pdfPath, xmlPath string) error
  }
  ```
- New `backend/internal/platform/postgres/repository/invoice_note_repository.go`. Copy `support_document_repository.go`. The model embeds `postgres.TenantOwned` (`postgres/tenant.go:46`). The lock uses `clause.Locking{Strength: "UPDATE"}`, as in `organization_settings_repository.go:50`.
- Edit `backend/internal/domain/ports/pending_invoice_repository.go` and `repository/pending_invoice_repository.go`: add `FindSubmittedPayloadByBillID(ctx, billID string) (json.RawMessage, error)`, tenant-scoped.
- Integration test `backend/internal/platform/postgres/repository/invoice_note_repository_integration_test.go`. Copy the testcontainers setup of `bill_sync_applier_integration_test.go`.

### §3 Service (`tasks.md` §3)
- New `backend/internal/domain/service/invoice_note_service.go`:
  ```go
  func NewInvoiceNoteService(client ports.ElectronicInvoiceClient, notes ports.InvoiceNoteRepository, pending ports.PendingInvoiceRepository, settings ports.EInvoicingSettingsRepository, storage ports.StorageClient) *InvoiceNoteService
  func (s *InvoiceNoteService) InvoiceForNotes(ctx context.Context, billID string) (*dto.InvoiceForNotes, error)
  func (s *InvoiceNoteService) CreateNote(ctx context.Context, userID string, req dto.CreateInvoiceNoteRequest) (note *dto.InvoiceNote, created bool, err error)
  func (s *InvoiceNoteService) VoidInvoice(ctx context.Context, userID string, req dto.VoidInvoiceRequest) (note *dto.InvoiceNote, created bool, err error)
  func (s *InvoiceNoteService) ListNotes(ctx context.Context, filter dto.InvoiceNoteFilter) (*dto.InvoiceNoteListResponse, error)
  func (s *InvoiceNoteService) UpdatePendingStatuses(ctx context.Context) error
  ```
  Copy the constructor shape of `support_document_service.go`. The storage helpers mirror `invoice_service.go:241-277`; the storage port is the one `NewSupportDocumentService` receives (`bootstrap/cloud.go:180`). Line math uses `bill.SplitLine` (`aggregate/bill/bill_product.go:37`) and `utils.NumberToWords` (`platform/shared/utils/number_to_words.go:9`).
- Test `backend/internal/domain/service/invoice_note_service_test.go`. Use the mockery mocks, following `support_document_service_test.go`.
- The service's constructor takes no stock, payment, cash or bill-writing dependency; that is how the "fiscal document only" requirement is held structurally.

### §4 HTTP, permissions, plan, wiring and docs (`tasks.md` §4)
- `backend/internal/domain/permissions/permissions.go` (strings use hyphens, like `"support-documents:read"` at `:99`):
  - after the invoice constants (`:39-43`), add `InvoiceNotesRead Permission = "invoice-notes:read"` and `InvoiceNotesCreate Permission = "invoice-notes:create"`;
  - in `AllPermissions()` (`:185`), add both next to the invoice entries.
- `role_permissions.go`: add `InvoiceNotesRead` to Manager (`:68-69`) and Accountant (`:112-113`).
- `permissions_test.go:45`: add the two table rows.
- `backend/internal/domain/plans/plans.go:46`: after it, add `{Prefix: "/api/invoice-notes", Feature: FeatureEInvoicing}`. Add a row to the table in `plans_test.go:10`.
- New `backend/internal/platform/handler/invoice_note_handler.go`. Copy `support_document_handler.go`. It has `NewInvoiceNoteHandler(svc *service.InvoiceNoteService)`, the four handlers from D10, and `respondError` per D11 (pattern from `organization_handler.go:102`). The user id comes from `c.GetString("user_id")` (`middleware.go:243`).
- Handler test `backend/internal/platform/handler/invoice_note_handler_test.go`.
- `backend/internal/bootstrap/routes_cloud.go`:
  - add `invoiceNote *handler.InvoiceNoteHandler` to `cloudHandlers` (`:23`);
  - register the four routes after `:107`, using `JWTAuthMiddleware(jwtService)` and `RequirePermission` as at `:100`.
- `backend/internal/bootstrap/cloud.go`:
  - after the `NewInvoiceSubmissionService(...)` call (ends `:184`), build `invoiceNoteRepo := repository.NewInvoiceNoteRepository(db)` and `invoiceNoteService := service.NewInvoiceNoteService(electronicInvoiceClient, invoiceNoteRepo, c.pendingInvoiceRepo, c.einvoicingSettingsRepo, infra.Storage)`;
  - at `:390-391`, add `invoiceNote: handler.NewInvoiceNoteHandler(invoiceNoteService)`.
- `backend/internal/platform/config/cloud.go`: add the field `InvoiceNoteStatusCron string` next to `StockReconcileCron` (`:31`), read `envOr("INVOICE_NOTE_STATUS_CRON", "*/10 * * * *")` and validate it with `validateCronExpression` as at `:108-109`, and set it in the struct literal near `:177-179`.
- `backend/internal/platform/cron/scheduler.go`: the two new `NewScheduler` parameters (D9), stored on `Scheduler`; in `registerJobs` (`:76`) register `updateInvoiceNoteStatuses` after the submit job (`:100`). Pass `invoiceNoteService` and `cfg.InvoiceNoteStatusCron` in the `NewScheduler` call at `bootstrap/cloud.go:192-201`.
- `backend/internal/platform/cron/scheduler_test.go`: `newReconcileScheduler` (`:55-63`) passes `nil` and `"*/10 * * * *"` in the new positions; `TestScheduler_RegistersStockReconciliationJob` (`:70-77`) expects 5 jobs.
- Docs:
  - new `backend/docs/api/invoice-notes.md`, following the headings of `support-documents.md` (D13 shapes, D11 errors);
  - add an example to `backend/docs/examples/curl-examples.md`;
  - in `backend/docs/api/invoices.md`, document `credited_amount` and `voided` on the list;
  - in `backend/docs/api/organizations.md` (the e-invoicing sections near `:76` and `:123`), document the three new settings fields.

### §5 Invoice list (`tasks.md` §5)
- `backend/internal/domain/dto/invoice_list.go:9-25`: add `CreditedAmount decimal.Decimal "credited_amount"` and `Voided bool "voided"`.
- `backend/internal/platform/postgres/repository/bill_repository.go:253-345` (`FindByCriteria`): add the lateral join from D12.
- New test `backend/internal/platform/postgres/repository/bill_repository_credits_integration_test.go`, copying the testcontainers setup of `bill_sync_applier_integration_test.go`.

### §6 Frontend (`tasks.md` §6)
- New `frontend/types/invoice-note.ts`, mirroring D13. Copy the style of `types/support-document.ts`.
- `frontend/types/invoice.ts:86-104`: add `credited_amount?: string; voided?: boolean`.
- New `frontend/lib/api/invoiceNotes.ts` (`list`, `invoice`, `create`, `void`). Copy `lib/api/support-documents.ts`, using `apiRequest` (`lib/api/config.ts:33`). Test `frontend/lib/api/invoiceNotes.test.ts`, copying `lib/api/organizationApiKeys.test.ts`.
- New proxy routes. Copy `frontend/app/api/invoices/route.ts` (`serverApiRequest`, `fallbackErrorResponse`, `lib/api/server.ts:11,71`):
  - `frontend/app/api/invoice-notes/route.ts` (GET, POST)
  - `frontend/app/api/invoice-notes/void/route.ts` (POST)
  - `frontend/app/api/invoice-notes/invoices/[billId]/route.ts` (GET)
- `frontend/lib/permissions/constants.ts:30-32`: add `INVOICE_NOTES_READ` and `INVOICE_NOTES_CREATE`.
- `frontend/lib/plans.ts:97-98`: add `["/invoice-notes","einvoicing"]`. Add a case to `lib/plans.test.ts`.
- `frontend/lib/home/navItems.ts:141-156`: add the D14 nav item after `/invoices`. Add a case to `lib/home/navItems.test.ts`.
- New `frontend/components/invoice-notes/noteTotals.ts` (`splitLine`, `noteTotals`, a port of D3) and its test `noteTotals.test.ts`.
- New `frontend/components/invoice-notes/noteErrors.ts` (`noteErrorMessage`, D15) and its test `noteErrors.test.ts`. New `frontend/components/invoice-notes/labels.ts` with the D15 concept, status and kind labels.
- New `frontend/components/invoice-notes/InvoiceNoteForm.tsx` (copy `components/support-documents/SupportDocumentForm.tsx`) and `frontend/components/invoice-notes/InvoiceNotesPageClient.tsx` (copy `components/support-documents/SupportDocumentsPageClient.tsx`).
- New `frontend/app/(main)/invoice-notes/page.tsx`, rendering `<InvoiceNotesPageClient />` like `app/(main)/invoices/page.tsx`.
- `frontend/components/invoices/InvoicesPageClient.tsx`: in the row map (`:444-560`), next to the PDF button (`:508-516`), add the "Notas" link and the credited/voided badge, gated with `PermissionGate` (`components/permissions/PermissionGate.tsx:43`).
