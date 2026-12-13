# invoice-notes Specification

## Purpose
TBD - created by archiving change lafactura-invoice-notes. Update Purpose after archive.

## Requirements

### Requirement: Notes are issued only against an accepted invoice of the caller's organization

A credit note, a debit note or a void SHALL reference exactly one invoice by its bill. The invoice SHALL belong to the caller's organization, SHALL have a `tascode`, and LaFactura SHALL report it accepted (`process` = 2) when queried at the moment the note is requested. Otherwise the request SHALL be refused and no note SHALL be sent to the provider. The organization SHALL have the prefix for the note's type configured.

#### Scenario: Credit note on an accepted invoice

- **WHEN** a user with `invoice-notes:create` requests a credit note for an accepted invoice of their organization
- **THEN** the note is sent to LaFactura with the invoice's `tascode`, and the note is stored with its `tascode`, number, CUDE and status

#### Scenario: Invoice not accepted

- **WHEN** a note is requested for an invoice that is still pending, rejected or has no `tascode`
- **THEN** it is refused with `409 invoice_not_accepted`, and nothing is sent to LaFactura

#### Scenario: Note prefix not configured

- **WHEN** a debit note is requested and the organization has no debit-note prefix
- **THEN** it is refused with `409 note_prefix_not_configured`, and nothing is sent to LaFactura

#### Scenario: Another organization's invoice

- **WHEN** a note is requested for a bill that belongs to another organization
- **THEN** it is refused with `404`, as if the invoice did not exist, and nothing is sent to LaFactura

#### Scenario: Missing permission

- **WHEN** a user without `invoice-notes:create` requests a note
- **THEN** it is refused with `403`

#### Scenario: Unauthenticated caller

- **WHEN** a request without a valid session reaches the note endpoints
- **THEN** it is refused with `401`

#### Scenario: Organization without the e-invoicing plan

- **WHEN** an organization below the `einvoicing` plan requests a note
- **THEN** it is refused with `403 plan_required`

### Requirement: A note request is idempotent and atomic

Each note request SHALL carry a client-generated id, sent to LaFactura as `intID`. A request whose id already belongs to a stored note of the caller's organization SHALL return that note and SHALL NOT send anything. A note SHALL be stored only when LaFactura accepted the request; when LaFactura answers with an error or cannot be reached, nothing SHALL be stored.

#### Scenario: Same request sent twice

- **WHEN** a credit note request is repeated with the same id after the first one succeeded
- **THEN** the stored note is returned with `200`, and LaFactura is called only once

#### Scenario: Provider refuses the note

- **WHEN** LaFactura answers the note request with a status code other than 200
- **THEN** the request fails with `502 provider_error` carrying LaFactura's text, and no note is stored

### Requirement: Each note carries a valid correction concept and a reason

A credit note SHALL carry a DIAN correction concept from 1 to 5 (1 partial return, 2 invoice void, 3 discount, 4 price adjustment, 5 other). A debit note SHALL carry a concept from 1 to 4 (1 interest, 2 charges receivable, 3 value change, 4 other). Every note SHALL carry a non-empty reason.

#### Scenario: Unknown concept

- **WHEN** a credit note is requested with concept `6`, or a debit note with concept `5`
- **THEN** it is refused with `400`, and nothing is sent to LaFactura

#### Scenario: Missing reason

- **WHEN** a note is requested with an empty reason
- **THEN** it is refused with `400`

### Requirement: Note lines and totals follow the invoice tax rules

Each note line SHALL have a description, a positive quantity, a tax-inclusive unit price and its taxes. Line tax, line base and header amounts SHALL be computed as the `electronic-invoicing` capability defines for invoice lines. A note SHALL have at least one line.

#### Scenario: Credit note from invoice lines

- **WHEN** a credit note returns 1 of the 2 units of an invoiced line
- **THEN** the note line carries that line's invoiced tax-inclusive unit price and tax rates for quantity 1, and the header equals the sum of the lines

#### Scenario: Invoice lines not available

- **WHEN** the invoice has no stored submission payload (it was issued before the submission queue)
- **THEN** the invoice is reported with `lines_available` false, and a credit note can still be issued with free-form lines within the credit cap

#### Scenario: Credit line quantity above the invoiced quantity

- **WHEN** a credit note line taken from the invoice asks for more units than were invoiced minus the units already credited on that line
- **THEN** it is refused with `422 quantity_exceeds_invoice`

#### Scenario: Free-form debit line

- **WHEN** a debit note adds an interest line with a price and ICO 8%
- **THEN** the line is sent with its base, its ICO amount and percent `8.00`

### Requirement: Credits on an invoice never exceed its total

The sum of the `pay_amount` of an invoice's credit notes and voids that were not rejected SHALL NOT exceed the bill's `pay_amount`. The check SHALL hold under concurrent requests for the same invoice. Debit notes SHALL NOT be capped.

#### Scenario: Credit within the remaining amount

- **WHEN** an invoice of 100.000 already has 30.000 credited and a credit note of 70.000 is requested
- **THEN** the note is issued

#### Scenario: Credit above the remaining amount

- **WHEN** an invoice of 100.000 already has 30.000 credited and a credit note of 70.001 is requested
- **THEN** it is refused with `422 credit_exceeds_invoice`, and nothing is sent to LaFactura

#### Scenario: Two credits at the same time

- **WHEN** two credit notes of 60.000 each are requested at the same time for an invoice of 100.000 with nothing credited
- **THEN** one is issued and the other is refused with `422 credit_exceeds_invoice`

### Requirement: A voided invoice takes no further notes

Voiding an invoice SHALL issue a total credit note through LaFactura's Anular Factura. An invoice with a void or a credit note of concept 2 that was not rejected SHALL refuse any further credit note, debit note or void.

#### Scenario: Void an invoice

- **WHEN** a user voids an accepted invoice with a reason
- **THEN** a total credit note is issued through `deleteInvoice` and stored as a void whose amount is the bill's `pay_amount`

#### Scenario: Void after a partial credit

- **WHEN** an invoice of 100.000 that already has 30.000 credited is voided
- **THEN** it is refused with `422 credit_exceeds_invoice`; the remaining 70.000 can be credited with a credit note of concept 2

#### Scenario: Note on a voided invoice

- **WHEN** a note or a void is requested for an invoice already voided
- **THEN** it is refused with `409 invoice_voided`

### Requirement: Note status is verified like invoices

A stored note SHALL start as `pending`. The status verification job SHALL query LaFactura by the note's `tascode` and record `accepted` (with CUDE, PDF and XML) when `process` = 2, or `rejected` when `process` > 90. A rejected note SHALL NOT count toward the credit cap or voiding.

#### Scenario: Note accepted

- **WHEN** verification returns `process` 2 for a pending note
- **THEN** the note is `accepted` and its PDF and XML are stored

#### Scenario: Note rejected

- **WHEN** verification returns `process` 95 for a pending credit note
- **THEN** the note is `rejected`, and its amount no longer counts toward the invoice's credited total

### Requirement: A note is a fiscal document only

Issuing a note SHALL NOT change stock, cash, payments, the bill's amounts or dashboard revenue.

#### Scenario: Credit note leaves stock and sales untouched

- **WHEN** a credit note for a returned item is issued
- **THEN** stock, the bill's stored amounts and the dashboard figures are unchanged
