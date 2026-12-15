# Proposal

## Why

The bill ("cuenta") printed by the edge box's thermal printer has one row per order line. A table that orders a Carnada, then another, gets "1 CARNADA / 1 CARNADA". The browser-printed cuenta already groups lines by product, so the two print paths disagree. Grouping the thermal ticket loses the one place that still shows a closed order's lines in the order they were taken, with their notes. The closed-order screen already shows only the grouped list, so staff can't answer "why is this on my bill?".

## What Changes

- The thermal cuenta printed by the edge box groups lines of the same product into one row (summed quantity and total), and no longer prints line notes. The printed totals don't change.
- Reading one order, open or closed, returns its lines oldest first. Today their order is whatever the database returns.
- The closed-order screen gets two views:
  - **Cuenta**: today's grouped list.
  - **Detalle**: every line in the order it was taken, with its time, who added it, quantity, product, notes and plate choices.

## Capabilities

### New Capabilities
- `bill-printing`: what the printed cuenta contains and how its lines are grouped, for both the edge thermal printer and the browser print.
- `closed-order-detail`: what staff can see about a closed order's lines after it's paid, to explain its charges.

### Modified Capabilities
(none)

## Impact

- Backend: `PrintService.buildTicket` groups lines by product. `dto.TicketItem` loses `Notes`, and the ESC/POS renderer stops printing it. The `POST /api/device/print` request and response don't change; `backend/docs/api/device.md` describes the grouped ticket.
- Frontend: `ClosedOrderDetailModal` gets a Cuenta/Detalle switch, plus a pure helper that orders and formats the lines. `GET /api/orders/closed/:id` already returns `created_at`, `created_by_name`, `notes` and `choices` for every line, so the API doesn't change.
- Existing tests change: `TestPrintTicket_TicketMapping` (it asserts a printed note), `escpos/renderer_test.go` (its fixture sets `Notes`), and the two golden tickets, which are regenerated.
- Trust boundary: none. The data shown and printed is the same, for the same roles, through the same endpoints.

Touches: `backend/internal/domain/service/print_service.go` (+ `print_service_test.go`), `backend/internal/domain/dto/ticket.go`, `backend/internal/platform/device/escpos/renderer.go` (+ `renderer_test.go`, `testdata/*.golden`), `backend/docs/api/device.md`, `backend/internal/platform/postgres/repository/open_bill_repository.go`, `backend/test/acceptance/composite/plate_option_slots_test.go`, `backend/docs/api/orders.md`, `frontend/components/orders/ClosedOrderDetailModal.tsx`, new `frontend/lib/orders/orderDetail.ts` (+ test).

Depends on: none. It shares no file with `kitchen-board-readability`, so the two can be implemented in parallel.
