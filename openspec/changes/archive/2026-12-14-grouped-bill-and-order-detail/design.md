# Design

## Context

See proposal.md (Why). There are two print paths for the cuenta:

| Path | Code | Groups? | Notes? |
|---|---|---|---|
| Edge thermal printer | `backend/internal/domain/service/print_service.go:71` `buildTicket` → `escpos/renderer.go:125` | no, one row per line | yes, `* note` |
| Browser print and closed-order screen | `frontend/lib/orders/receipt.ts:14` `groupBillProducts` | yes, by `product.id`, in first-appearance order (`Map` insertion order) | no |

`GET /api/orders/closed/:id` and the print service both load the order through `OpenBillRepository.FindByIDIncludingDeletedWithProducts`. For every line it returns `created_at`, `created_by_name`, `notes`, `choices`, `status` and the joined product, but its line query has **no `ORDER BY`**, so the line order isn't guaranteed. The price on each line comes from the joined `products` row, so every line of the same product carries the same price.

`ClosedOrderDetailModal` (`frontend/components/orders/ClosedOrderDetailModal.tsx`) already renders the grouped list under "Artículos" (lines 102-161) and reprints through `ReceiptPrintContent`, which also groups.

Frontend tests: Node test runner over `**/*.test.ts`, with no component tests. Relative imports in `lib/` use the `.ts` extension, and `@/` is only allowed for `import type`.

## Goals / Non-Goals

**Goals:**
- The thermal ticket groups exactly like `groupBillProducts`: key = product id, first-appearance order, quantity summed.
- A detail view built from data the endpoint already returns.

**Non-Goals:**
- No change to the response shape of `GET /api/orders/:id`, `GET /api/orders/closed/:id` or `POST /api/device/print`. Only the order of the lines changes (D5).
- The repository's `INNER JOIN products ... deleted_at IS NULL` (a product deleted after payment drops its line from the closed order) and its use of the product's current price are left for a separate ticket.
- `OpenBillRepository.FindByID` (line 538) is not sorted. It isn't behind either screen this change touches.
- The browser receipt (`ReceiptPrintContent`) doesn't change. It already groups and prints no notes. This change only adds tests that pin that behavior.
- The detail view doesn't show line status (completed/in progress). Closed orders' lines are all charged, and the board state isn't what's being explained.

## Decisions

### D1. Group by product id, in the domain
`buildTicket` keeps a `map[string]int` from `detail.Product.ID` to its index in `items`. For each line:
- When the product is already in the map, add `detail.Quantity` to that item's `Quantity` and recompute `LineTotal = UnitPrice × Quantity`.
- Otherwise, append a new `TicketItem`.

The subtotal, VAT and ICO accumulation stays per line, unchanged, so totals can't drift. *Alternative:* grouping in the ESC/POS renderer was rejected. Grouping is a business rule about what the cuenta says, and the renderer only lays out bytes.

The key is the product id alone, not id plus price: all lines of a product carry the same joined price (see Context). It's also exactly the browser's key, so both paths stay aligned.

### D2. Drop `Notes` from the ticket entirely
`dto.TicketItem.Notes` is deleted, along with the renderer's `if item.Notes != ""` block (`renderer.go:129-131`). *Alternative:* keeping the field and leaving it empty was rejected: a field no producer fills is dead code that invites someone to fill it again.

This changes existing tests (listed in Implementation Map §1). `backend/AGENTS.md` requires the user's approval before existing tests change, so that approval must be on record before §1 starts.

### D3. Detail rows are built by a pure helper
`frontend/lib/orders/orderDetail.ts`:

```ts
import type { OpenBillWithProducts } from "@/types/order";
import { formatTime, inBusinessTimeZone } from "../format.ts";

export interface OrderDetailLine {
  key: string;
  time: string | null;
  addedBy: string | null;
  quantity: number;
  productName: string;
  notes: string | null;
  choices: string[];
}

export function orderDetailLines(openBill: OpenBillWithProducts): OrderDetailLine[];
```

Rules:
- **Order:** the lines are sorted by `Date.parse(created_at)` ascending. Lines with a missing or unparseable `created_at` go after all timed lines, keeping their input order. JS `Array.prototype.sort` is stable.
- **`key`:** `open_bill_product_id`.
- **`time`:** `formatTime(created_at, inBusinessTimeZone({ hour: "2-digit", minute: "2-digit", hour12: true }))`, or `null` when missing.
- **`addedBy`:** `created_by_name` trimmed, or `null` when empty.
- **`notes`:** `notes` trimmed, or `null` when empty.
- **`choices`:** `` `${slot_name}: ${choice_name}` `` for each entry of `choices ?? []`.

### D4. Cuenta/Detalle switch in the modal
`ClosedOrderDetailModal` gets `const [view, setView] = useState<"cuenta" | "detalle">("cuenta")`, and the file becomes a client component (`"use client";` first line). It's rendered only from `ClosedOrdersPanel`, which is already a client component.

The "Artículos" `<h3>` (line 104-113) is replaced by a row holding that heading and two `Button`s from `@/components/ui`: "Cuenta" and "Detalle". The active one uses `variant="primary"`, the other `variant="secondary"`, both `size="sm"`.

- When `view === "cuenta"`, the existing grouped list (lines 114-161) renders unchanged.
- When `view === "detalle"`, a list of `orderDetailLines(openBill)` renders, one `sectionCard` per line:
  - Top row, `fontSize: "0.875rem"`, `color: "var(--color-text-muted)"`: `time` and `addedBy` joined by `" · "`, leaving out nulls. The row isn't rendered when both are null.
  - Main row, bold: `` `${quantity} × ${productName}` ``.
  - Then `notes` as `📝 {notes}` in italic `var(--color-warning)`, when present.
  - Then each choice as a chip styled like `CommandCard`'s choice chips (`var(--color-primary-light)` background, `var(--color-primary)` text).

Totals, the footer and `ReceiptPrintContent` don't change.

`Button` (`frontend/components/ui/Button.tsx:6-7`) supports `variant` `"primary" | "secondary" | "ghost" | "danger"` and `size` `"sm" | "md" | "lg"`.

### D5. Lines come back sorted from the repository
The line query in `FindByIDWithProducts` (Scan at line 1244) and in `FindByIDIncludingDeletedWithProducts` (Scan at line 1514) both get `.Order("open_bills_products.created_at ASC, open_bills_products.id ASC")`, chained right after their `Where(...)` and before `Scan`. Line ids are UUID v7, so the id tiebreak is also time-ordered and deterministic.

Both screens and the thermal ticket read through these two functions, so the closed-order "Cuenta", the reprint and the Detalle view all see the same order. The Detalle helper (D3) still sorts on the client: it's cheap and keeps the view correct if an older backend is answering (edge boxes lag cloud releases). *Alternative:* sorting only on the client was rejected, because the grouped bill's row order comes from the backend's line order.

## Implementation Map

### §1 Backend: grouped thermal ticket
- **Edit** `backend/internal/domain/service/print_service.go`, `buildTicket` (lines 71-98): grouping per D1, and delete the `notes` block (lines 85-88) and the `Notes:` field (line 95).
- **Edit** `backend/internal/domain/dto/ticket.go`: delete `Notes string` from `TicketItem` (line 26).
- **Edit** `backend/internal/platform/device/escpos/renderer.go`: delete lines 129-131.
- **Edit tests** (changes to existing tests, which need the user's approval first, see D2):
  - `backend/internal/domain/service/print_service_test.go`:
    - `printTestProductDetail` (line 32) also sets `Product.ID: "prod-" + name`; without it every product shares `""` and groups together.
    - `TestPrintTicket_TicketMapping` (lines 198-203) drops the two `Notes` asserts.
    - New tests are added: `TestPrintTicket_GroupsSameProduct`, `TestPrintTicket_GroupingKeepsFirstAppearanceOrder`, `TestPrintTicket_GroupingKeepsTotals`, `TestPrintTicket_OmitsNotes`.
  - `backend/internal/platform/device/escpos/renderer_test.go`: delete `Notes: "sin azúcar",` (line 35), and regenerate `testdata/ticket_80mm.golden` and `testdata/ticket_58mm.golden` with `go test ./internal/platform/device/escpos -run Golden -update`.
- **Edit** `backend/docs/api/device.md`: after the "Print Ticket" intro paragraph (lines 23-26), add a "What the ticket shows" paragraph: one row per product with summed quantity and total, in first-appearance order; no line notes or plate choices; totals unchanged.

### §2 Frontend: pin the browser grouping
- **Edit** `frontend/lib/orders/receipt.test.ts`: add `groupBillProducts` tests (new tests only; the existing ones stay as they are). Import `groupBillProducts` from `./receipt.ts` next to `calculateReceiptTotals`.

### §3 Frontend: detail helper
- **Create** `frontend/lib/orders/orderDetail.ts` (D3), modeled on `frontend/lib/orders/lineChoices.ts`.
- **Create** `frontend/lib/orders/orderDetail.test.ts`, modeled on `frontend/lib/orders/receipt.test.ts` (builds an `OpenBillWithProducts` literal).

### §4 Frontend: modal switch
- **Edit** `frontend/components/orders/ClosedOrderDetailModal.tsx`:
  - Add `"use client";` and `import { useState } from "react";`.
  - Import `orderDetailLines` from `@/lib/orders/orderDetail`.
  - Add the `view` state after line 25.
  - Replace the heading at lines 104-113 and wrap the list at lines 114-161 as in D4.

### §5 Backend: sorted lines
- **Edit** `backend/internal/platform/postgres/repository/open_bill_repository.go`: add the `.Order(...)` from D5 to the line queries ending at lines 1244 and 1514.
- **Edit** `backend/test/acceptance/composite/plate_option_slots_test.go` (it already holds the order-loading acceptance tests and their rig):
  - Add `TestAcceptance_OrderLines_ComeBackOldestFirst`. Copy the user seeding and `openBill.NewOpenBillProduct` / `openBill.NewAggregate` / `openBillRepo.Create` steps from `TestAcceptance_LineChoices_KeepTheirNamesAfterARename` (lines 154-185), and the product seeding from `newTilapiaRig` (`r.seedProduct`).
  - Rewrite each line's `created_at` with `edgeGDB.Exec("UPDATE open_bills_products SET created_at = ? WHERE id = ?", ...)`, and close the order with `edgeGDB.Exec("UPDATE open_bills SET deleted_at = now() WHERE id = ?", billID)`.
- **Edit** `backend/docs/api/orders.md`: under "Get Order With Products" (line 626), add "`products` are sorted by when each line was added, oldest first (ties by line id)." The closed-order paragraph (line 622) already refers to that shape.

## Security — N/A

No new endpoint, input, role or data: the detail shows fields `GET /api/orders/closed/:id` already returns to the same callers, and the ticket prints less than before.

## Risks / Trade-offs

- [Staff relied on the note printed on the ticket] → the note is still on the kitchen board, the order screen, and now the closed-order Detalle view.
- [Old edge boxes answer unsorted until they update] → the Detalle helper also sorts on the client (D5).
- [A product deleted after the order was paid drops out of the closed order] → the repository's `INNER JOIN products ... deleted_at IS NULL` already does this today, for both the cuenta and the detail. Not changed here; worth its own ticket.
- [Golden tickets regenerated] → review the golden diff in the PR. Only the "sin azúcar" row may disappear.

## Migration Plan

No data change. The backend part ships with the next edge release (the printer only exists on the edge). The frontend part ships with both releases. Rollback is a revert.
