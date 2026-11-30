# Verification: grouped-bill-and-order-detail

Commit `d8b98f1` · base `origin/main` · 2026-11-30

## Verdict
Needs work: the backend grouping, the note removal and the sorted lines are proven by tests that fail without the fix, but the Cuenta/Detalle switch in the modal has no test and the manual check (task 4.2) hasn't been done. Scenarios 8 proven, 3 weak, 3 missing (at the commit; uncommitted test edits in the working tree would make the 3 weak ones proven). Tasks 12/13 checked, 0 false claims. Checks: all green.

## Read these yourself
1. `frontend/components/orders/ClosedOrderDetailModal.tsx`: the whole Cuenta/Detalle switch (lines 28, 104-258). It has no test, and the manual check (4.2) is still unchecked. Confirm it opens on `"cuenta"` (line 28), the totals block doesn't depend on `view`, and the reprint uses `ReceiptPrintContent` (line 345), which always groups.
2. `backend/internal/domain/service/print_service.go:71-100`: the grouping. `LineTotal` is recomputed as `UnitPrice × summed Quantity`, which assumes every line of a product has the same price (design D1 relies on the price coming from the joined product). The total is `bill.TotalAmount`, not the line sum.
3. `backend/internal/domain/dto/ticket.go`: removing `TicketItem.Notes` changes a type `risk-areas.sh` flags as `contract`. The print endpoint's request and response are unchanged; the field is internal to the ticket.
4. `backend/internal/platform/postgres/repository/open_bill_repository.go:1246,1517`: the two `ORDER BY`s also change the line order seen by other callers in `order_service.go` (UpdateOrder :746, DeleteOrder :1234, order expiry :1274, HandleOrderUpdatedSSE :1764, HandleOrderDeletedSSE :1876). It looks harmless, but the plan doesn't mention it.
5. Working tree: `backend/internal/domain/service/print_service_test.go` and `frontend/lib/orders/orderDetail.test.ts` have uncommitted edits made while this check ran (not by this checker). They add assertions and both pass. Commit them or drop them.

## Scenarios → tests
| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| bill-printing: The same plate ordered twice | proven | `backend/internal/domain/service/print_service_test.go:233` TestPrintTicket_GroupsSameProduct | `require.Len(t, captured.Items, 1)`; `assert.Equal(t, 2, captured.Items[0].Quantity)`; `captured.Items[0].LineTotal.Equal(decimal.NewFromInt(64000))` |
| bill-printing: Different products keep first-appearance order | proven | `print_service_test.go:245` TestPrintTicket_GroupingKeepsFirstAppearanceOrder; browser: `frontend/lib/orders/receipt.test.ts:51` | `Items[0]` = Cerveza ×3, `Items[1]` = Limonada ×1; browser `[["p1", 3], ["p2", 1]]` |
| bill-printing: Totals are unchanged by grouping | weak | `print_service_test.go:259` TestPrintTicket_GroupingKeepsTotals | At the commit it asserts subtotal, VAT and ICO but not `Total`, which the THEN names. An uncommitted edit adds `captured.Total.Equal(decimal.NewFromInt(9520*3+6050))` and passes. |
| bill-printing: A line with a note | proven | `print_service_test.go:272` TestPrintTicket_OmitsNotes; goldens | `assert.NotContains(t, fmt.Sprintf("%+v", captured.Items), "sin hielo")`; the `Notes` field no longer exists, and the goldens lose only the `* sin azúcar` row (checked byte by byte) |
| closed-order-detail: Opening a closed order | missing | none | No component tests. The code defaults to `useState(... "cuenta")` (modal :28). |
| closed-order-detail: Switching to the detail | missing | none | No test. In the code, the totals are computed outside the `view` branch. |
| closed-order-detail: Reprinting from the detail | missing | none | No test. In the code, the hidden `ReceiptPrintContent` (modal :345) doesn't depend on `view`. |
| closed-order-detail: Two rounds of the same plate | proven | `frontend/lib/orders/orderDetail.test.ts` "two rounds of the same plate" | `assert.deepEqual(lines.map((l) => l.key), ["early", "late"])`; `assert.match(lines[0].time ?? "", /^07:42\sp\.\s?m\.$/)` |
| closed-order-detail: A line with no added time | proven | `orderDetail.test.ts` "a line with no added time" | `["timed", "untimed"]`; `assert.equal(lines[1].time, null)` |
| closed-order-detail: Lines stored out of order | proven | `backend/test/acceptance/composite/plate_option_slots_test.go:274` TestAcceptance_OrderLines_ComeBackOldestFirst | `assert.Equal(t, want, lineIDs(closedOrder))` with `want = [b, d, c, a]`; fails 3/3 with the ORDER BY removed |
| closed-order-detail: Open order | proven | `plate_option_slots_test.go:267` | `assert.Equal(t, want, lineIDs(openOrder))` |
| closed-order-detail: Same added time | proven | `plate_option_slots_test.go:278` | `assert.Less(t, slices.Index(ids, b), slices.Index(ids, d))` for both reads |
| closed-order-detail: A plate with a choice and a note | weak | `orderDetail.test.ts` "a plate with a choice and a note" | At the commit it checks only `addedBy`, `notes` and `choices`; the time `08:20 p. m.`, the quantity and the product aren't asserted. The uncommitted edit adds them and passes. |
| closed-order-detail: A line with no creator name | weak | `orderDetail.test.ts` "a line with no creator name" | At the commit it checks only `addedBy === null`. The fixture has no `created_at`, so "shows its time" isn't covered. The uncommitted edit adds a time and product assert and passes. |

## Task claims
| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | `print_service_test.go:43` (`ID: "prod-" + name`), tests :233-279 | new tests fail before 1.2 | unverified: red state not reproduced; they pass now |
| 1.2 | `print_service.go:73-99`, `dto/ticket.go:21-26` | `go test ./internal/domain/service -run TestPrintTicket_` passes | ran, passed (10/10) |
| 1.3 | `escpos/renderer.go:126-129`, `renderer_test.go` | `go test ./internal/platform/device/escpos`; only the 2 goldens change | ran, passed; the golden diff is exactly the removed note row |
| 1.4 | `backend/docs/api/device.md:29-34` | paragraph names grouping, sum, order, no notes/choices, totals | ran (read), passed |
| 1.5 | n/a | `make lint`, `make test` exit 0 | lint ran, passed; `make test` unverified: I ran the changed packages only, all ok |
| 2.1 | `frontend/lib/orders/receipt.test.ts:36-57` | node test on receipt.test.ts passes | ran (`pnpm test`), passed |
| 3.1 | `frontend/lib/orders/orderDetail.test.ts` | fails with missing module first | unverified: red state not reproduced |
| 3.2 | `frontend/lib/orders/orderDetail.ts:22-38` | node test on orderDetail.test.ts passes 4 cases | ran, passed (4/4) |
| 4.1 | `ClosedOrderDetailModal.tsx:4,9,28,106-258` | `tsc --noEmit`, `pnpm lint`, `pnpm test` | ran, passed |
| 4.2 | unchecked | manual run on the app | not claimed; not done |
| 5.1 | `plate_option_slots_test.go:223-283` | fails on the order assertion before 5.2 | ran, passed: with the ORDER BYs removed (temporary worktree) it failed 3/3 |
| 5.2 | `open_bill_repository.go:1246,1517` | 5.1 passes; `make test-acceptance` exit 0 | ran, passed |
| 5.3 | `backend/docs/api/orders.md:633` | `make lint`, `make test`; doc states order + tiebreak | lint and doc passed; `make test` same as 1.5 |

## Test integrity
- `print_service_test.go:200,203` (old): two `Notes` asserts removed from `TestPrintTicket_TicketMapping`. Justified by D2 (the field is deleted). Notes removal is now checked by `TestPrintTicket_OmitsNotes`.
- `print_service_test.go:43`: the fixture helper now sets `Product.ID`. Justified by Implementation Map §1; without it every product shares `""` and groups together.
- `escpos/renderer_test.go:35` (old): `Notes: "sin azúcar"` removed from the fixture. Justified by D2.
- `escpos/testdata/ticket_58mm.golden`, `ticket_80mm.golden`: regenerated. Justified by D2. Byte comparison: old minus the 13-byte `* sin az\xa3car\n` row equals the new file, for both widths.
- No new `t.Skip`/`.skip`/`.only`, no matcher widened to `mock.Anything` in existing tests (the new helper uses `mock.Anything` for the context and the ticket it captures, as the existing tests do), no existing expected value changed.
- Uncommitted edits in the working tree (not in `d8b98f1`) to `print_service_test.go` and `orderDetail.test.ts` only add assertions; they don't loosen any.

## Checks run
The checks ran on the working tree. During the run, uncommitted edits appeared in `backend/internal/domain/service/print_service_test.go` and `frontend/lib/orders/orderDetail.test.ts` (they only add assertions), plus an unrelated `docs/FACTURACION_ELECTRONICA_DIAN.md`.
- `go -C backend build ./...` (from repo root): passed
- `make -C backend lint` (from repo root): passed, 0 issues, tenant-scope check ok
- `go -C backend test -count=1` on `internal/domain/service`, `internal/platform/device/...`, `internal/platform/postgres/repository`, `internal/domain/dto`: passed
- `make -C backend test-acceptance DB_HOST=` (from repo root): passed, all 11 packages ok, 0 FAIL
- `TestAcceptance_OrderLines_ComeBackOldestFirst` with the two `.Order(...)` lines removed (temporary worktree, since removed): failed 3/3, as it should
- `pnpm -C frontend lint`: passed (exit 0; 73 warnings, none in the changed files)
- `pnpm -C frontend exec tsc --noEmit`: passed
- `pnpm -C frontend test`: passed, 533/533

## Flow from the code
```
Thermal cuenta (edge)
Client ──POST /api/device/print──> PrintService.PrintTicket   print_service.go:45
PrintService ──FindByIDIncludingDeletedWithProducts──> OpenBillRepository   print_service.go:51
OpenBillRepository ──SELECT lines ... ORDER BY created_at, id──> Postgres   open_bill_repository.go:1517
PrintService ──buildTicket: per line add subtotal/VAT/ICO; group by product.ID──>   print_service.go:79-99
PrintService ──Print(ticket) × copies──> ReceiptPrinter   print_service.go:57
ReceiptPrinter ──escpos.Render: name / qty x unit / line total (no notes)──> bytes   renderer.go:125-130

Closed-order screen
ClosedOrdersPanel ──openBill──> ClosedOrderDetailModal   ClosedOrdersPanel.tsx:189
  (openBill comes from GET /api/orders/closed/:id → FindByIDIncludingDeletedWithProducts, order_service.go:1201)
Modal ──view = "cuenta" (default)──> groupBillProducts(openBill)   ClosedOrderDetailModal.tsx:28,143
Modal ──view = "detalle"──> orderDetailLines(openBill): sort by Date.parse(created_at), untimed last   ClosedOrderDetailModal.tsx:193 → orderDetail.ts:22-38
Modal ──reprint button──> useReceiptPrint.print → ReceiptPrintContent (grouped, independent of view)   ClosedOrderDetailModal.tsx:27,53,345
```

Differs from design.md:
- D4 says to add `"use client";`. The file already had it at origin/main, so the change only adds `useState`.
- D4: the detail top row color, bold main row, italic warning note and primary chip all match. The only addition is `marginTop`/`marginBottom` spacing.
- No other difference found: D1 (group by product id in the domain, totals per line), D2 (field and renderer block deleted), D3 (helper rules: sort, key, time format, trimming, `slot: choice`) and D5 (both line queries ordered by `created_at ASC, id ASC`) are followed.

## Out of plan
- `backend/scripts/print_smoke/main.go`: drops `Notes:` from a fixture so it compiles after D2. It's a needed knock-on change, but no task lists it.
- Sorting side effect: the oldest-first order in `FindByIDWithProducts` and `FindByIDIncludingDeletedWithProducts` also reaches UpdateOrder, DeleteOrder, order expiry and the order SSE handlers (`order_service.go:746,1234,1274,1764,1876`). Not covered by any task, probably harmless.
- Task 4.2 (manual check on the running app) is unchecked and has no code. It's the only coverage planned for the 3 modal scenarios.
- Open questions in design.md: none marked open. Deferred on purpose: the `INNER JOIN products ... deleted_at IS NULL` drops lines whose product was deleted after payment, and lines use the current product price ("a separate ticket").
- Uncommitted edits in the working tree to two of this change's test files (see Checks run), and an unrelated modified `docs/FACTURACION_ELECTRONICA_DIAN.md`.
