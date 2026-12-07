# Tasks

Backend commands run from `backend/`, frontend commands from `frontend/`. Decisions D1–D14 and the Implementation Map are in design.md.

## 1. Provider adapter: credit note, debit note, void

- [x] 1.1 Write the adapter tests in `backend/internal/platform/httpclient/electronic_invoice_test.go`, using `createTestClient` and `httptest.NewServer`.
  - `TestCreateCreditNote_Success`: POST `/facturacion.v30/creditNote/`, Basic auth set, root key `creditNote`, `prefix`, `tascode`, `intID` = the note id, `discrepancyCode` `"1"`, `note2` = the reason, item `total`/`unitPrice`/`taxes[ID "04", percent "8.00"]`, and amounts with `extraAmount "0.00"`. The response is read from `document` (`tascode`, `document`, `CUDE`).
  - `TestCreateCreditNote_APIError`: body `status.code` 400 returns `*domainError.ProviderError` with the provider text.
  - `TestCreateDebitNote_Success`: POST `/facturacion.v30/debitNote/`, root `debitNote`, and `rangeKey` present when set.
  - `TestCreateDebitNote_NoRangeKey`: `rangeKey` key absent when empty.
  - `TestVoidInvoice_Success`: POST `/facturacion.v30/creditNote/` with root `deleteInvoice` and `{tascode,intID,description,prefix}`. The response has string `status.code` `"200"` and `documento`.
  - `TestGet_Process`: `Process` is 2 when the verify body has `process: 2`.

  Verify: `go test ./internal/platform/httpclient -run 'TestCreateCreditNote|TestCreateDebitNote|TestVoidInvoice|TestGet_Process'` fails to compile, citing the missing methods and DTOs.
- [x] 1.2 Create the provider-side DTOs (Implementation Map §1) and the errors:
  - `backend/internal/domain/dto/invoice_note.go`: `InvoiceNoteKind`, `InvoiceNoteStatus`, `InvoiceNoteLine`, `CreateInvoiceNoteProviderRequest`, `VoidInvoiceProviderRequest`, `IssuedInvoiceNote`.
  - `backend/internal/domain/error/invoice_note_error.go`: all D11 sentinels and `ProviderError{Text string}`, with `Error()` returning `"invoicing provider error: " + Text`.
  - Add `Process int` to `VerifyInvoiceStatusResponse` in `backend/internal/domain/dto/electronic_invoice.go`.

  Verify: `go build ./...` passes.
- [x] 1.3 Add `CreateCreditNote`, `CreateDebitNote` and `VoidInvoice` to `backend/internal/domain/ports/electronic_invoice_client.go`. Implement them in `backend/internal/platform/httpclient/electronic_invoice.go` per D6, D7 and D8:
  - `noteRequestData`, `noteAmounts`, `deleteInvoiceData`, `noteResult`, `flexibleInt`;
  - a shared `postNote`;
  - America/Bogota issue date and time;
  - `Get` sets `Process`.

  Verify: the six tests from 1.1 pass.
- [x] 1.4 Regenerate the mocks with `make generate-mocks`. Verify: `internal/domain/ports/mocks/mock_ElectronicInvoiceClient.go` has `CreateCreditNote`, `CreateDebitNote` and `VoidInvoice`, and `make test` passes.
- [x] 1.5 Run `make lint` and `make test`. Verify: both exit 0.

## 2. Schema, e-invoicing settings and note repository

- [x] 2.1 Write `backend/internal/platform/postgres/repository/invoice_note_repository_integration_test.go`, with testcontainers as in `bill_sync_applier_integration_test.go`. Run it with `DB_HOST=` empty. Tests:
  - `TestInvoiceNoteRepository_CreateLocked_StoresIssuedNote`: the row has `tascode`, `document_number` and `cude`, and `status` is `pending`.
  - `TestInvoiceNoteRepository_CreateLocked_IssueErrorStoresNothing`.
  - `TestInvoiceNoteRepository_CreateLocked_GuardErrorStoresNothing`.
  - `TestInvoiceNoteRepository_OtherOrganizationBill`: `GetInvoiceForNotes` and `CreateLocked` with org B's `bill_id` under org A's context return `ErrInvoiceNotFound`.
  - `TestInvoiceNoteRepository_Ledger`: covers credit plus void sums, `voided` for `void` and for `credit` with code 2, `credited_quantity` per `source_line`, and rejected notes excluded.
  - `TestInvoiceNoteRepository_ConcurrentCredits`: two goroutines, each with a guard enforcing the D4 cap and a 60.000 note on a 100.000 bill; exactly one succeeds.
  - `TestInvoiceNoteRepository_BillUnchanged`: after `CreateLocked`, the bill's `pay_amount`, `vat`, `ico` and `total_amount` are unchanged.
  - `TestInvoiceNoteRepository_ListPendingAndMark`: covers `ListPending` order and limit, `MarkAccepted`, `MarkRejected` and `UpdateStoragePaths`.
  - `TestPendingInvoiceRepository_FindSubmittedPayloadByBillID`: covers submitted → payload, none → `nil, nil`, and another org → `nil, nil`.

  Verify: `go test ./internal/platform/postgres/repository -run 'TestInvoiceNoteRepository|TestPendingInvoiceRepository_FindSubmittedPayloadByBillID'` fails to compile, citing the missing repository.
- [x] 2.2 Create the migrations `backend/internal/platform/postgres/migrations/cloud/000103_create_invoice_notes.up.sql` and `.down.sql`, exactly as in Implementation Map §2. Verify: `make test` passes `TestEdgeCloudSharedSchemaParity`, and the migration applies in the 2.1 test container.
- [x] 2.3 Add `CreditNotePrefix`, `DebitNotePrefix` and `DebitNoteRangeKey` to:
  - `backend/internal/domain/dto/einvoicing_settings.go`
  - `backend/internal/domain/dto/organization.go` (`SetEInvoicingRequest`)
  - `backend/internal/platform/postgres/repository/einvoicing_settings_repository.go` (model, `Upsert`, mapping)
  - `backend/internal/domain/service/organization_service.go` (`SetEInvoicing`, `validateEInvoicingPrefixes`: the new prefixes follow the existing prefix rule when non-empty; the range key is at most 64 characters)

  Verify: `go test ./internal/domain/service -run TestOrganizationService_SetEInvoicing` passes, with new cases for the note prefixes saved and an over-long range key refused.
- [x] 2.4 Create `backend/internal/domain/ports/invoice_note_repository.go` (Implementation Map §2 signatures) and the remaining DTOs in `backend/internal/domain/dto/invoice_note.go`: `InvoiceNote`, `CreateInvoiceNoteRequest`, `VoidInvoiceRequest`, `InvoiceNoteLedger`, `InvoiceForNotes`, `InvoiceLineForNotes`, `InvoiceNoteFilter`, `InvoiceNoteListResponse`. Add `FindSubmittedPayloadByBillID` to `backend/internal/domain/ports/pending_invoice_repository.go`, then run `make generate-mocks`. Verify: `go build ./...` passes.
- [x] 2.5 Implement `backend/internal/platform/postgres/repository/invoice_note_repository.go`, following D4 and D12 (ledger definitions):
  - `TenantTx`;
  - a `clause.Locking{Strength: "UPDATE"}` select on `bills`, tenant-scoped;
  - `postgres.TenantOwned` on the model.

  Implement `FindSubmittedPayloadByBillID` in `backend/internal/platform/postgres/repository/pending_invoice_repository.go`. Verify: every test from 2.1 passes, then `make lint` and `make test` exit 0.

## 3. Invoice note service

- [x] 3.1 Write `backend/internal/domain/service/invoice_note_service_test.go` with the mockery mocks. Context: `tenant.WithOrg`. Tests:
  - **Issuing:**
    - `TestCreateNote_CreditOnAcceptedInvoice`: `Get` returns `Process` 2; the provider receives the bill's `tascode`, the prefix and the id; `created` is true.
    - `TestCreateNote_InvoiceNotAccepted`: `Process` 1 returns `ErrInvoiceNotAccepted`, with no `CreateCreditNote` call.
    - `TestCreateNote_ProviderUnavailableOnCheck`: a `Get` error returns `ErrProviderUnavailable`.
    - `TestCreateNote_PrefixNotConfigured`: cases are an empty debit prefix and `ErrEInvoicingNotConfigured` from settings; both return `ErrNotePrefixNotConfigured`, with no `Get` and no create call.
    - `TestCreateNote_NoTascode`: `GetInvoiceForNotes` returns `Tascode ""`; the result is `ErrInvoiceNotAccepted`, with no `Get` and no create call.
    - `TestCreateNote_OtherOrganizationInvoice`: `GetInvoiceForNotes` returns `ErrInvoiceNotFound`; it is propagated, with no `Get` and no create call.
    - `TestCreateNote_SameIDReturnsExisting`: `FindByID` hit returns the note with `created` false, with no `Get` or create call.
    - `TestCreateNote_ProviderError`: `ProviderError` is propagated.
  - **Validation (D11):**
    - `TestCreateNote_InvalidConcept`: cases credit 0 and 6, debit 5.
    - `TestCreateNote_ReasonRequired`: cases `""` and `"abc"`.
    - `TestCreateNote_InvalidLine`: cases are a debit with `source_line`, an index out of range, `vat_rate` 0.10, quantity 0, and 101 lines.
  - **Line math (D2, D3):**
    - `TestCreateNote_CreditFromInvoiceLines`: 1 of 2 units of a 2×50.000 ICO 8% line gives base 46296.30, ICO 3703.70 and pay 50000.00.
    - `TestCreateNote_FullLineCopiesInvoiceAmounts`.
    - `TestCreateNote_FreeFormDebitLineICO`: ICO percent `8.00`.
    - `TestCreateNote_QuantityExceedsInvoice`: 2 invoiced, 1 credited, 2 requested.
  - **Cap and void:**
    - `TestCreateNote_CreditWithinRemaining`: 100.000 with 30.000 credited and 70.000 requested is OK.
    - `TestCreateNote_CreditAboveRemaining`: 70.001 returns `ErrCreditExceedsInvoice`.
    - `TestCreateNote_DebitNotCapped`.
    - `TestCreateNote_NoteOnVoidedInvoice`: returns `ErrInvoiceVoided`.
    - `TestVoidInvoice_IssuesTotalCredit`: kind `void`, `pay_amount` = the bill's.
    - `TestVoidInvoice_AfterPartialCredit`: returns `ErrCreditExceedsInvoice`.
    - `TestVoidInvoice_AlreadyVoided`: returns `ErrInvoiceVoided`.
  - **Reads:**
    - `TestInvoiceForNotes_LinesFromPayload`: includes a delivery-fee line at the last index.
    - `TestInvoiceForNotes_LinesUnavailable`: no payload gives `lines_available` false.
    - `TestInvoiceForNotes_NoTascode`: an empty `Tascode` returns `ErrInvoiceNotFound`.
  - **Status job:**
    - `TestUpdatePendingStatuses_Accepted`: `Process` 2 with a PDF gives `MarkAccepted` and storage uploads to `{org}/invoice_notes/{id}.pdf` and `.xml`.
    - `TestUpdatePendingStatuses_Rejected`: `Process` 95 gives `MarkRejected` with the status text.
    - `TestUpdatePendingStatuses_StillPending`: `Process` 1 makes no update.
    - `TestUpdatePendingStatuses_OneErrorDoesNotStopOthers`.

  Verify: `go test ./internal/domain/service -run 'TestCreateNote|TestVoidInvoice|TestInvoiceForNotes|TestUpdatePendingStatuses'` fails to compile, citing the missing `InvoiceNoteService`.
- [x] 3.2 Implement `InvoiceForNotes` and the line building in `backend/internal/domain/service/invoice_note_service.go` (D2, D3), using `bill.SplitLine` and `utils.NumberToWords`. Verify: the `TestInvoiceForNotes_*` tests and `TestCreateNote_CreditFromInvoiceLines`, `TestCreateNote_FullLineCopiesInvoiceAmounts` and `TestCreateNote_FreeFormDebitLineICO` pass.
- [x] 3.3 Implement `CreateNote` and `VoidInvoice` (D1, D4–D7, D11) in the same file, running the steps of D16 in order. Verify: all the `TestCreateNote_*` and `TestVoidInvoice_*` tests pass.
- [x] 3.4 Implement `ListNotes` and `UpdatePendingStatuses` (D9, limit 50) in `backend/internal/domain/service/invoice_note_service.go`. Verify: the `TestUpdatePendingStatuses_*` tests and `go test ./internal/domain/service` pass.
- [x] 3.5 Run `make lint` and `make test`. Verify: both exit 0.

## 4. HTTP, permissions, plan gate, wiring, cron and API docs

- [ ] 4.1 Write the tests first:
  - `backend/internal/platform/handler/invoice_note_handler_test.go`, copying the setup of existing handler tests and the `RequirePermission` usage:
    - `TestInvoiceNoteHandler_Unauthenticated`: 401 with no token.
    - `TestInvoiceNoteHandler_MissingPermission`: a Server role (1) on POST gives 403; a Manager on GET gives 200 and on POST gives 403.
    - `TestInvoiceNoteHandler_ErrorMapping`: a table over every D11 row, checking status, `code` and message; `ErrInvoiceNotFound` gives 404 `invoice_not_found`.
    - `TestInvoiceNoteHandler_CreateReturns201And200`: 201 when created, 200 when existing.
    - `TestInvoiceNoteHandler_MalformedBody`: 400 `invalid_request`.
  - A row in `backend/internal/domain/plans/plans_test.go` `TestFeatureForRoute_SpecTable`: `/api/invoice-notes/void` maps to `FeatureEInvoicing`.
  - The existing `TestStarterPlan_RefusedOnlyOnNonCoreRoutes` and `TestPlanTable_EveryPrefixMatchesACloudRoute` in `backend/internal/bootstrap/plan_routes_test.go` cover the four routes once they are registered; add an explicit assertion there that a starter organization gets `403` with `code` `plan_required` on `POST /api/invoice-notes`.
  - In `backend/internal/platform/cron/scheduler_test.go`: update `newReconcileScheduler` for the two new `NewScheduler` parameters (`nil`, `"*/10 * * * *"`), change the job count in `TestScheduler_RegistersStockReconciliationJob` from 4 to 5, and add `TestScheduler_RegistersInvoiceNoteStatusJob` (logs contain `Registered cron job: updateInvoiceNoteStatuses`).
  - In the config tests next to the `STOCK_RECONCILE_CRON` validation tests in `backend/internal/platform/config/`: `INVOICE_NOTE_STATUS_CRON="not a cron"` fails to load, and an unset value gives `*/10 * * * *`.
  - Rows in `backend/internal/domain/permissions/permissions_test.go` for `invoice-notes:read` and `invoice-notes:create`.
  - Cases in `role_permissions_test.go`: Manager and Accountant have read and not create; Admin has both.

  Verify: `go test ./internal/platform/handler ./internal/domain/plans ./internal/domain/permissions ./internal/platform/cron ./internal/platform/config ./internal/bootstrap` fails, citing the missing handler, constants, plan route, scheduler parameters and config field.
- [ ] 4.2 Add `InvoiceNotesRead` and `InvoiceNotesCreate` to `backend/internal/domain/permissions/permissions.go` and `AllPermissions()`, and grant read to Manager and Accountant in `role_permissions.go`. Add `{Prefix: "/api/invoice-notes", Feature: FeatureEInvoicing}` to `backend/internal/domain/plans/plans.go`. Verify: the permission and plan tests from 4.1 pass.
- [ ] 4.3 Create `backend/internal/platform/handler/invoice_note_handler.go` (D10, D11, D13). Wire it:
  - in `backend/internal/bootstrap/routes_cloud.go`: the `cloudHandlers` field and the four routes after `:107`;
  - in `backend/internal/bootstrap/cloud.go`: the repository and service after the submission service, plus the maintenance and handler arguments.

  Verify: the handler tests from 4.1 pass, and `go build ./...` passes.
- [ ] 4.4 Add `InvoiceNoteStatusCron` to `backend/internal/platform/config/cloud.go`, the two `NewScheduler` parameters and the `updateInvoiceNoteStatuses` job to `backend/internal/platform/cron/scheduler.go`, and the arguments in `backend/internal/bootstrap/cloud.go:192-201` (D9, Implementation Map §4). Verify: the scheduler, config and plan-route tests from 4.1 pass.
- [ ] 4.5 Write `backend/docs/api/invoice-notes.md` (headings as in `support-documents.md`, D13 shapes, D11 error table, the plan note as at the top of `invoices.md`). Add the create-credit-note and void examples to `backend/docs/examples/curl-examples.md`. Document the three settings fields in `backend/docs/api/organizations.md` (the e-invoicing sections near `:76` and `:123`), and the `invoice-notes:*` permissions in `backend/docs/api/invoice-notes.md`. Verify: every endpoint in `routes_cloud.go` under `/api/invoice-notes` appears in the doc, and `make lint` and `make test` exit 0.

## 5. Invoice list shows credits (parallel-safe with §6)

- [ ] 5.1 Write `TestBillRepository_FindByCriteria_CreditedAmount` in the new file `backend/internal/platform/postgres/repository/bill_repository_credits_integration_test.go` (testcontainers setup copied from `bill_sync_applier_integration_test.go`; run with `DB_HOST=` empty). Cases:
  - no notes gives 0 and false;
  - credit 30.000 plus a rejected 10.000 gives 30000 and false;
  - a void gives `voided` true.

  Verify: it fails on the missing `CreditedAmount` field.
- [ ] 5.2 Add `CreditedAmount` and `Voided` to `backend/internal/domain/dto/invoice_list.go`, and the lateral join to `FindByCriteria` in `backend/internal/platform/postgres/repository/bill_repository.go` (D12). Document both fields in `backend/docs/api/invoices.md`. Verify: the test from 5.1 passes, and `make test` exits 0.

## 6. Frontend: notes page, form and invoices link

- [ ] 6.1 Write the tests first:
  - `frontend/components/invoice-notes/noteTotals.test.ts`: covers the D3 cases from 3.1, with the same numbers (1 of 2 units at 50.000 ICO 8% gives 46296.30 / 3703.70 / 50000.00), a VAT 19% line, and a header sum.
  - `frontend/lib/api/invoiceNotes.test.ts`, stubbing `globalThis.fetch` as in `organizationApiKeys.test.ts`: `create` POSTs to `/api/invoice-notes` with the body; `void` POSTs to `/api/invoice-notes/void`; `invoice` GETs `/api/invoice-notes/invoices/<id>`; a 422 `credit_exceeds_invoice` surfaces the code.
  - `frontend/components/invoice-notes/noteErrors.test.ts`: each D15 code gives its message; `provider_error` includes the provider text; `plan_required` and an unknown code fall back to `apiErrorMessage`.
  - Cases in `frontend/lib/plans.test.ts` (`/invoice-notes` requires `einvoicing`) and `frontend/lib/home/navItems.test.ts` (the nav item is hidden without `INVOICE_NOTES_READ` and on the edge).

  Verify: `pnpm test` fails on the missing modules.
- [ ] 6.2 Create `frontend/types/invoice-note.ts`, `frontend/lib/api/invoiceNotes.ts`, `frontend/components/invoice-notes/noteTotals.ts`, `frontend/components/invoice-notes/noteErrors.ts` and `frontend/components/invoice-notes/labels.ts` (D15). Add `INVOICE_NOTES_READ` and `INVOICE_NOTES_CREATE` to `frontend/lib/permissions/constants.ts`, the page feature to `frontend/lib/plans.ts`, and the nav item to `frontend/lib/home/navItems.ts`. Add `credited_amount` and `voided` to `frontend/types/invoice.ts`. Verify: the tests from 6.1 pass.
- [ ] 6.3 Create the proxy routes `frontend/app/api/invoice-notes/route.ts`, `frontend/app/api/invoice-notes/void/route.ts` and `frontend/app/api/invoice-notes/invoices/[billId]/route.ts`, copying `frontend/app/api/invoices/route.ts`. Verify: `pnpm lint` and `pnpm build` pass.
- [ ] 6.4 Create the page and its parts, following D14:
  - `frontend/components/invoice-notes/InvoiceNoteForm.tsx`: credit and debit modes, concept select with the D15 labels, D15 button and confirmation copy, invoice-line rows with capped quantity, free-form rows with the tax select, totals preview from `noteTotals.ts`, confirmation modal, `crypto.randomUUID()` id.
  - `frontend/components/invoice-notes/InvoiceNotesPageClient.tsx`: invoice summary, notes list, the three buttons behind `INVOICE_NOTES_CREATE`, a void confirmation with a reason and the D15 copy, status and kind badges from `labels.ts`, and API errors shown through `noteErrorMessage`.
  - `frontend/app/(main)/invoice-notes/page.tsx`.

  Verify: `pnpm lint` and `pnpm build` pass.
- [ ] 6.5 In `frontend/components/invoices/InvoicesPageClient.tsx`, add the "Notas" link (rows with a `tascode`, `PermissionGate INVOICE_NOTES_READ`) and the `Anulada` / `Acreditado $X` badge. Verify: `pnpm lint`, `pnpm test` and `pnpm build` pass. Then run the app with `/run` against a backend whose LaFactura URL points at habilitación, and confirm a credit note of 1 unit shows the expected totals and appears in the notes list as `pending`.

## 7. Security review

- [ ] 7.1 Run the security-audit skill in guidance mode (a focused review, not the full audit) over this change's diff, against design.md "Security". Cover:
  - tenant scoping of every `invoice_notes`, `bills` and `pending_invoices` query added;
  - the lock and guard sitting in one transaction;
  - permission and plan on all four routes;
  - no credentials or provider bodies in logs or errors;
  - the diff adds no write to stock, payment, cash or `bills` tables (the "fiscal document only" requirement).

  Fix the confirmed findings, and record the needs-validation results in design.md "Security". Verify: the review report lists each Security row as checked, and `make lint` and `make test` (backend) plus `pnpm lint` and `pnpm test` (frontend) exit 0.

## Workflow follow-up

- Run the `spec-readiness` skill on this change before `/openspec-apply-change`, and fix every blocking question it reports.
- Before enabling the feature for an organization, activate its NC and ND ranges in LaFactura and set the note prefixes through `PUT /api/platform/organizations/:id/einvoicing`. Then validate the design.md "Needs validation" items in habilitación.
