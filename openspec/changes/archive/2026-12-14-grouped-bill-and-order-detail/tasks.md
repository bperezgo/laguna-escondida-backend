# Tasks

Backend commands run from `backend/`; frontend commands from `frontend/`. Run a single frontend test file with `node --disable-warning=MODULE_TYPELESS_PACKAGE_JSON --test <path>`.

## 1. Grouped thermal ticket (backend)

Before starting: confirm the user's approval to change the existing tests listed in design.md Implementation Map §1 (rule in `backend/AGENTS.md`).

- [x] 1.1 In `backend/internal/domain/service/print_service_test.go`, make `printTestProductDetail` set `Product.ID: "prod-" + name`. Then add four tests:
  - `TestPrintTicket_GroupsSameProduct`: two `Carnada` lines of quantity 1 at unit 32000 (vat 0, ico 0) give one item with `Quantity` 2 and `LineTotal` 64000.
  - `TestPrintTicket_GroupingKeepsFirstAppearanceOrder`: lines Cerveza×2, Limonada×1, Cerveza×1 give items `[Cerveza×3, Limonada×1]`.
  - `TestPrintTicket_GroupingKeepsTotals`: the same three lines give `Subtotal`, `VAT` and `ICO` equal to the per-line sums (8000×3 + 5000; 1520×3 + 950; 100).
  - `TestPrintTicket_OmitsNotes`: a Cerveza line with note "sin hielo" builds a ticket where no item carries the note. Assert that `fmt.Sprintf("%+v", captured.Items)` doesn't contain `"sin hielo"`.

  Verify: `go test ./internal/domain/service -run TestPrintTicket_` fails on the grouping and order assertions.
- [x] 1.2 Edit `backend/internal/domain/service/print_service.go` `buildTicket` to group by `detail.Product.ID` per design.md D1 and stop reading `detail.Notes`. Delete `Notes` from `dto.TicketItem` in `backend/internal/domain/dto/ticket.go`. In `TestPrintTicket_TicketMapping`, delete the two `Notes` asserts at lines 200 and 203. Verify: `go test ./internal/domain/service -run TestPrintTicket_` passes, including the four new tests.
- [x] 1.3 Delete the notes block at `backend/internal/platform/device/escpos/renderer.go:129-131`. Delete `Notes: "sin azúcar",` at `backend/internal/platform/device/escpos/renderer_test.go:35`. Regenerate the goldens with `go test ./internal/platform/device/escpos -run Golden -update`. Verify: `go test ./internal/platform/device/escpos` passes, and `git diff --stat internal/platform/device/escpos/testdata` shows only the two golden files changed.
- [x] 1.4 Add the "What the ticket shows" paragraph to `backend/docs/api/device.md` after the Print Ticket intro (design.md §1). Verify: the paragraph names grouping by product, summed quantity, first-appearance order, no notes or choices, and unchanged totals.
- [x] 1.5 Run `make lint` and `make test`. Verify: both exit 0. (`make lint` exit 2 means findings; fix them.)

## 2. Pin the browser grouping (parallel-safe with §1)

- [x] 2.1 Add tests to `frontend/lib/orders/receipt.test.ts` (new tests only; existing ones stay unchanged), importing `groupBillProducts` from `./receipt.ts`:
  - "the same plate ordered twice": two lines with product id `p1`, quantity 1 each, give one entry with `totalQuantity` 2.
  - "different products keep first-appearance order": lines `p1`×2, `p2`×1, `p1`×1 give `[p1 (3), p2 (1)]`.

  Verify: `node --disable-warning=MODULE_TYPELESS_PACKAGE_JSON --test lib/orders/receipt.test.ts` passes, since the browser path already groups.

## 3. Detail helper (parallel-safe with §1)

- [x] 3.1 Write `frontend/lib/orders/orderDetail.test.ts` before the module exists. Import `orderDetailLines` from `./orderDetail.ts`, and `setFormatSettings`/`resetFormatSettings` from `../format.ts`. Set `{ locale: "es-CO", currency: "COP", timeZone: "America/Bogota" }` and reset after each test. Cases:
  - "two rounds of the same plate": Carnada lines created `2026-11-30T01:20:00Z` and `2026-11-30T00:42:00Z`, given in that order, come back with the 00:42Z line first, with `time` matching `/^07:42\sp\.\s?m\.$/u`.
  - "a line with no added time": a line without `created_at` comes last and has `time` `null`.
  - "a plate with a choice and a note": `created_by_name` "Pedro", notes " sin cebolla ", choices `[{slot_name:"Acompañante", choice_name:"Papas"}]` give `addedBy` "Pedro", `notes` "sin cebolla", and `choices` `["Acompañante: Papas"]`.
  - "a line with no creator name": `created_by_name` "" gives `addedBy` `null`.

  Verify: the file fails with a missing-module error for `./orderDetail.ts`.
- [x] 3.2 Create `frontend/lib/orders/orderDetail.ts` per design.md D3. Verify: `node --disable-warning=MODULE_TYPELESS_PACKAGE_JSON --test lib/orders/orderDetail.test.ts` passes all four cases.

## 4. Cuenta/Detalle switch on the closed order (after §3)

- [x] 4.1 Edit `frontend/components/orders/ClosedOrderDetailModal.tsx` per design.md D4 and Implementation Map §4: `"use client"`, the `view` state defaulting to `"cuenta"`, the two `Button`s next to the "Artículos" heading, the existing grouped list for `"cuenta"`, and the `orderDetailLines` list for `"detalle"`. Totals, footer and `ReceiptPrintContent` stay unchanged. Verify: `pnpm exec tsc --noEmit`, `pnpm lint` and `pnpm test` all pass.
- [ ] 4.2 Check on the running app (`make run-edge` in `backend/`, `pnpm dev` in `frontend/`). Create a table order with Carnada, add a second Carnada later with a note and a plate choice, then pay it. Expected results:
  - **Opening a closed order:** under Pedidos → closed orders, the order opens on "Cuenta" with one Carnada ×2 row.
  - **Switching to the detail:** "Detalle" lists the two Carnada lines oldest first, each with its time and who added it, and the second shows the note and the choice. Totals are the same in both views.
  - **Reprinting from the detail:** reprinting from "Detalle" prints a grouped cuenta with no note.
  - **The same plate ordered twice:** printing on an edge box with a printer, or with the file transport (`backend/internal/platform/device/transport_file.go`), produces a single Carnada ×2 row.

## 5. Order lines come back sorted (backend, parallel-safe with §1, §2, §3 and §4)

- [x] 5.1 Add `TestAcceptance_OrderLines_ComeBackOldestFirst` to `backend/test/acceptance/composite/plate_option_slots_test.go` (design.md Implementation Map §5). It seeds one user and one product, then creates an order with four lines A, B, C, D and sets their `created_at` by SQL:
  - A `2026-11-30T01:20:00Z`, B `2026-11-30T00:42:00Z`, C `2026-11-30T01:05:00Z`, D `2026-11-30T00:42:00Z`.
  - B and D get ids `"01900000-0000-7000-8000-000000000001"` and `"01900000-0000-7000-8000-000000000002"` respectively, so the tie is decided by id.

  Subtests:
  - "open order": `FindByIDWithProducts` returns `OpenBillProductID`s in the order B, D, C, A.
  - "lines stored out of order": after `UPDATE open_bills SET deleted_at = now()`, `FindByIDIncludingDeletedWithProducts` returns B, D, C, A.
  - "same added time": in both results, B comes before D.

  Verify: `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/composite -run TestAcceptance_OrderLines_ComeBackOldestFirst -count=1` fails on the order assertion. Run it 3 times; if Postgres happens to return the right order every time, insert the lines in the order A, C, D, B and run again.
- [x] 5.2 Add `.Order("open_bills_products.created_at ASC, open_bills_products.id ASC")` before `Scan(&productResults)` in `FindByIDWithProducts` (line 1244) and `FindByIDIncludingDeletedWithProducts` (line 1514) of `backend/internal/platform/postgres/repository/open_bill_repository.go`. Verify: the 5.1 command passes, and `make test-acceptance` exits 0.
- [x] 5.3 Add the sentence from design.md Implementation Map §5 under "Get Order With Products" in `backend/docs/api/orders.md`. Run `make lint` and `make test`. Verify: both exit 0, and the doc states the oldest-first order with the id tiebreak.

## Workflow follow-up

- Run the spec-readiness skill on this change and fix every blocking question before implementing.
- Archive the change after review and merge.
