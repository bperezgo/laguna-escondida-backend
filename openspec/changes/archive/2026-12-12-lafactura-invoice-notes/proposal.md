# Proposal

## Why

An invoice that went out wrong (wrong amount, a returned item, a later discount, an invoice that should not exist) cannot be corrected today: there is no nota crédito or nota débito, and the DIAN requires one. It is urgent, so notes ship on LaFactura first; `dian-direct-einvoice` plugs into them later.

## What Changes

- Issue a **nota crédito** (Colombia, `facturacion.v30/creditNote/`) against an invoice LaFactura reports as accepted, with a correction concept (DIAN codes 1–5) and a reason. Its lines start from the invoice's lines with quantities capped to what was invoiced; extra lines are allowed.
- Issue a **nota débito** (`facturacion.v30/debitNote/`) against an accepted invoice, with a concept (codes 1–4), a reason and free-form lines with a tax picker.
- **Void** a whole invoice in one step through LaFactura's Anular Factura (`deleteInvoice`), which issues a total credit note.
- The backend enforces the credit cap: the credits on one invoice never exceed its total, and a voided invoice takes no further notes. Debit notes have no cap.
- Each note is stored with its `tascode`, number, CUDE and status; a job verifies it and stores its PDF and XML.
- New manual page in the operations UI to pick the invoice, choose the note type, edit the lines and see the totals before sending; the invoices list links to it and shows what was credited per invoice.
- E-invoicing settings (set through the platform admin route, as the invoice prefix is today) gain the credit-note prefix, the debit-note prefix and the debit-note range key.
- Cloud only, behind the `einvoicing` plan and a new `invoice-notes:create` permission.

Out of scope (follow-up change): returning the values to stock, cash, refunds and dashboard revenue. A note is a fiscal document only in this change.

## Capabilities

### New Capabilities

- `invoice-notes`: credit and debit notes on electronic invoices: who may issue them, which invoices are eligible, the correction concepts, how note lines and totals are built, the credit cap, voiding, and the status recorded per note.

### Modified Capabilities

None. The `electronic-invoicing` line-tax requirements apply to note lines unchanged.

## Impact

- **Backend**: the `ElectronicInvoiceClient` port gains `CreateCreditNote`, `CreateDebitNote` and `VoidInvoice`; new `invoice_notes` table, repository, service, handler (`/api/invoice-notes`) and status job.
- **API contract**: new `backend/docs/api/invoice-notes.md`; `backend/docs/api/invoices.md` documents the credited amount on the list.
- **Frontend**: new notes page and form, a nav entry, an action and the credited amount on the invoices list, types and API proxy routes.
- **External**: the LaFactura account must have active credit-note and debit-note ranges; whether `rangeKey` is required on the credit note is checked in habilitación.
- **Trust boundaries**: roles (new permission), tenant (organization) scoping of invoices and notes (a note must never reference another organization's invoice), and an outbound call to the fiscal provider with existing credentials. No edge↔cloud sync, public endpoints, webhooks or MCP tools.

Touches: `backend/internal/domain/ports/electronic_invoice_client.go`, `backend/internal/platform/httpclient/electronic_invoice.go`, `backend/internal/domain/service/` (new invoice note service, document URL maintenance), `backend/internal/domain/dto/` (invoice notes, einvoicing settings, invoice list), `backend/internal/domain/permissions/`, `backend/internal/domain/plans/plans.go`, `backend/internal/platform/postgres/repository/` (invoice notes, einvoicing settings, bills, pending invoices), `backend/internal/platform/cron/scheduler.go`, cloud migration `000103`, `backend/internal/bootstrap/`, `backend/docs/api/`, `frontend/app/(main)/invoices`, new `frontend/app/(main)/invoice-notes`, `frontend/components/invoices`, new `frontend/components/invoice-notes`, `frontend/lib/{permissions,plans.ts,home/navItems.ts,api}`, `frontend/types`.

Depends on: none. `dian-direct-einvoice` depends on this change for its note endpoints.
