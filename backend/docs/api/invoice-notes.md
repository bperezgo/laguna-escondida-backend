# Invoice Notes API

> **Plan:** in the cloud these routes need the `einvoicing` plan or higher; otherwise `403 plan_required`. A suspended organization or an ended trial is refused first. See [Organization access refusals](./auth.md#organization-access-refusals).

Credit notes (nota crédito), debit notes (nota débito) and voids (anulación) that correct an electronic invoice already issued through the provider (LaFactura). A note is a **fiscal document only**: it never changes stock, cash, payments, the bill's amounts or the dashboard figures.

Cloud only. Notes go to the provider synchronously: the request returns once the provider accepted it, and nothing is stored when it refuses or cannot be reached.

## Permissions

| Permission            | Roles                    | Allows                          |
| --------------------- | ------------------------ | ------------------------------- |
| `invoice-notes:read`   | Admin, Manager, Accountant | List notes, read an invoice's credit position |
| `invoice-notes:create` | Admin                    | Issue a credit note, a debit note or a void |

## Endpoints

| Method | Endpoint                                | Permission             | Description                                              |
| ------ | --------------------------------------- | ---------------------- | -------------------------------------------------------- |
| GET    | `/api/invoice-notes`                    | `invoice-notes:read`   | List notes (paginated), optionally for one invoice       |
| GET    | `/api/invoice-notes/invoices/:bill_id`  | `invoice-notes:read`   | An invoice's credit position and the lines that were invoiced |
| POST   | `/api/invoice-notes`                    | `invoice-notes:create` | Issue a credit note or a debit note                      |
| POST   | `/api/invoice-notes/void`               | `invoice-notes:create` | Void a whole invoice (a total credit note)               |

All responses are JSON. Every error has the shape `{"error": "<message>", "code": "<code>"}`; see [Errors](#errors).

---

## Rules

- A note references exactly one invoice by its **bill**. The invoice must belong to the caller's organization, have a `tascode`, and the provider must report it accepted when the note is requested. Another organization's bill answers `404 invoice_not_found`.
- The organization needs the prefix for the note type (`credit_note_prefix` for credit notes and voids, `debit_note_prefix` for debit notes), set by the operator through [Set E-Invoicing Prefixes](./organizations.md#set-e-invoicing-prefixes). The provider numbers the notes.
- **Credit cap.** The credit notes and voids of one invoice that were not rejected never add up to more than the bill's `pay_amount`, even under concurrent requests. Debit notes are not capped.
- **Voided invoice.** After a void, or a credit note with concept `2`, the invoice takes no further credit note, debit note or void. A void is refused with `credit_exceeds_invoice` when the invoice already has credits; credit the remainder with a concept `2` credit note instead.
- **Concepts.** Credit note: `1` partial return, `2` invoice void, `3` discount, `4` price adjustment, `5` other. Debit note: `1` interest, `2` charges receivable, `3` value change, `4` other.
- **Idempotency.** The client generates `id` (a UUID) once per note, e.g. when the form opens. Repeating a request with an `id` that already belongs to a stored note of the organization returns that note with `200` and sends nothing to the provider.
- **Status.** A stored note starts as `pending`. A job (`INVOICE_NOTE_STATUS_CRON`, every 10 minutes by default) asks the provider and records `accepted` (with the PDF and XML) or `rejected`. A rejected note no longer counts toward the credit cap or voiding.
- **Line amounts.** The server computes every amount: `unit_price_with_taxes` is tax inclusive, and each line's base and taxes follow the same rule as invoice lines. On a credit note, a line with `source_line` takes its description, code, price and rates from the invoice line and the server ignores what the client sent for them. A debit note has free-form lines only.

Limits: `reason` 5 to 500 characters; 1 to 100 lines; `quantity` an integer from 1 to 10000; `unit_price_with_taxes` greater than 0, at most 1,000,000,000, at most 2 decimals; `vat_rate` one of `0`, `0.05`, `0.19`; `ico_rate` one of `0`, `0.08`; `description` 1 to 200 characters; `code` up to 50 characters (default `NOTA`).

---

## Get an Invoice for Notes

`GET /api/invoice-notes/invoices/:bill_id`

The invoice's credit position and the lines that were invoiced, for the notes page. It does not call the provider. A bill without a `tascode` answers `404 invoice_not_found`.

### Example Response (200 OK)

```json
{
  "bill_id": "0190a000-0000-7000-8000-0000000000b1",
  "tascode": "8f3a1c...",
  "cufe": "a1b2c3...",
  "pay_amount": "100000",
  "credited_amount": "30000",
  "remaining_credit": "70000",
  "voided": false,
  "lines_available": true,
  "lines": [
    {
      "index": 0,
      "description": "Mojarra frita",
      "code": "P1",
      "quantity": 2,
      "credited_quantity": 1,
      "unit_price_with_taxes": "50000",
      "vat_rate": "0",
      "ico_rate": "0.08",
      "total_with_taxes": "100000"
    }
  ]
}
```

- `lines_available` is `false` and `lines` is `[]` for an invoice issued before the submission queue (no stored payload). Credit notes then use free-form lines only, within the cap.
- `index` is the value to send as `source_line`. A delivery fee appears as a last line (`Domicilio`, `DOMICILIO`).
- `credited_quantity` counts the quantity already credited on that line by notes that were not rejected.

---

## Create a Credit or Debit Note

`POST /api/invoice-notes`

### Request Body

| Field                 | Type   | Required | Description                                                          |
| --------------------- | ------ | -------- | -------------------------------------------------------------------- |
| id                    | string | Yes      | Client-generated UUID; the idempotency key, sent to the provider as `intID` |
| bill_id               | string | Yes      | UUID of the invoice's bill                                           |
| kind                  | string | Yes      | `credit` or `debit`                                                  |
| discrepancy_code      | int    | Yes      | Concept: 1 to 5 for a credit note, 1 to 4 for a debit note           |
| reason                | string | Yes      | Why the note is issued (sent to the provider as `note2`)             |
| lines                 | array  | Yes      | 1 to 100 lines                                                       |
| lines[].source_line   | int    | No       | Credit note only: index of the invoice line being credited           |
| lines[].quantity      | int    | Yes      | Units                                                                |
| lines[].description   | string | Free-form lines | Line description                                              |
| lines[].code          | string | No       | Line code (default `NOTA`)                                           |
| lines[].unit_price_with_taxes | string | Free-form lines | Tax-inclusive unit price                              |
| lines[].vat_rate      | string | No       | `0`, `0.05` or `0.19` (default `0`)                                  |
| lines[].ico_rate      | string | No       | `0` or `0.08` (default `0`)                                          |

### Example Request

```json
{
  "id": "0190a000-0000-7000-8000-0000000000e1",
  "bill_id": "0190a000-0000-7000-8000-0000000000b1",
  "kind": "credit",
  "discrepancy_code": 1,
  "reason": "Devolución de un plato",
  "lines": [
    { "source_line": 0, "quantity": 1 },
    { "description": "Ajuste", "code": "AJUSTE", "quantity": 1, "unit_price_with_taxes": "5000.00", "vat_rate": "0", "ico_rate": "0.08" }
  ]
}
```

### Example Response (201 Created)

`200 OK` with the same body when the `id` already belongs to a stored note.

```json
{
  "id": "0190a000-0000-7000-8000-0000000000e1",
  "bill_id": "0190a000-0000-7000-8000-0000000000b1",
  "kind": "credit",
  "discrepancy_code": 1,
  "reason": "Devolución de un plato",
  "status": "pending",
  "document_number": "NCR-0000002",
  "cude": "9d8c7b...",
  "tascode": "5e6f7a...",
  "total_amount": "50925.93",
  "tax_amount": "4074.07",
  "pay_amount": "55000",
  "lines": [
    {
      "source_line": 0,
      "description": "Mojarra frita",
      "code": "P1",
      "quantity": 1,
      "unit_price_with_taxes": "50000",
      "vat_rate": "0",
      "ico_rate": "0.08",
      "total": "46296.3",
      "tax_amount": "3703.7"
    }
  ],
  "document_url": null,
  "provider_message": null,
  "created_by": "0190a000-0000-7000-8000-0000000000aa",
  "created_at": "2026-12-07T17:55:50Z"
}
```

`document_url` is the provider's PDF link once the note is `accepted`; `provider_message` carries the provider's text when it is `rejected`.

---

## Void an Invoice

`POST /api/invoice-notes/void`

Voids the whole invoice through the provider's "Anular Factura": a total credit note stored with `kind` `void`, whose `pay_amount` is the bill's, `lines` is `[]` and `discrepancy_code` is `null`.

### Request Body

| Field   | Type   | Required | Description                           |
| ------- | ------ | -------- | ------------------------------------- |
| id      | string | Yes      | Client-generated UUID (idempotency)   |
| bill_id | string | Yes      | UUID of the invoice's bill            |
| reason  | string | Yes      | Why the invoice is voided             |

```json
{
  "id": "0190a000-0000-7000-8000-0000000000e2",
  "bill_id": "0190a000-0000-7000-8000-0000000000b1",
  "reason": "Factura emitida por error"
}
```

The response has the shape of [Create a Credit or Debit Note](#create-a-credit-or-debit-note): `201` when created, `200` when the `id` already exists.

---

## List Notes

`GET /api/invoice-notes`

### Query Parameters

| Parameter | Type   | Required | Description                              |
| --------- | ------ | -------- | ---------------------------------------- |
| bill_id   | string | No       | Only the notes of this invoice           |
| page      | int    | No       | Page number (default: 1)                 |
| page_size | int    | No       | Items per page (default: 20, max: 100)   |

Newest first.

### Example Response (200 OK)

```json
{
  "items": [ { "id": "0190a000-0000-7000-8000-0000000000e1", "kind": "credit", "status": "pending", "...": "..." } ],
  "total_count": 1,
  "page": 1,
  "page_size": 20
}
```

---

## Errors

| Status | `code`                       | `error`                                              | When                                                        |
| ------ | ---------------------------- | ---------------------------------------------------- | ----------------------------------------------------------- |
| 400    | `invalid_request`            | `Invalid request body`                               | Malformed JSON, or an id that is not a UUID                 |
| 400    | `invalid_concept`            | `Invalid correction concept for this note type`      | Unknown `kind` or `discrepancy_code`                        |
| 400    | `reason_required`            | `Reason must be 5 to 500 characters`                 | Reason too short or too long                                |
| 400    | `invalid_line`               | `Invalid note line`                                  | A line breaks a limit, a debit note line has `source_line`, or `source_line` is out of range or the invoice has no stored lines |
| 401    |                              |                                                      | No valid session                                            |
| 403    |                              |                                                      | Missing `invoice-notes:read` or `invoice-notes:create`      |
| 403    | `plan_required`              |                                                      | The organization is below the `einvoicing` plan             |
| 404    | `invoice_not_found`          | `Invoice not found`                                  | The bill does not exist in the organization, or (on the read endpoint) has no `tascode` |
| 409    | `invoice_not_accepted`       | `The invoice is not accepted by the provider`        | No `tascode` yet, or the provider does not report it accepted |
| 409    | `invoice_voided`             | `The invoice is voided`                              | A note or void on an already voided invoice                 |
| 409    | `note_prefix_not_configured` | `Note numbering is not configured`                   | The organization has no prefix for this note type           |
| 422    | `quantity_exceeds_invoice`   | `Quantity exceeds what remains on the invoice line`  | More units than invoiced minus already credited on that line |
| 422    | `credit_exceeds_invoice`     | `Credit exceeds what remains on the invoice`         | The credits would pass the bill's `pay_amount`, or a void on an invoice with credits |
| 502    | `provider_error`             | the provider's own text                              | The provider refused the note                               |
| 502    | `provider_error`             | `The invoicing provider did not answer`              | The provider could not be reached or its status could not be checked |
| 500    |                              | `Internal server error`                              | Anything else                                               |
