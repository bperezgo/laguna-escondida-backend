# Design

## Context

See proposal.md for motivation. What shapes the approach:

- `EditOrderForm.tsx` already derives `isDirty` from `orderSignature` against a baseline re-taken after each save; every exit calls `onClose` directly and ignores it. `CreateOrderForm.tsx` has no dirty state.
- One PIN, `NEXT_PUBLIC_ORDER_ACTION_PIN`, is inlined at build time as `1234` in `frontend/Dockerfile` (cloud) and `.github/workflows/release-edge.yml` (box). `PinConfirmModal` compares against it for both paying and removing. When it is unset (local dev), no PIN is asked.
- `resolveChoices` in `order_service.go` is the only place that builds a `dto.LineChoice` from the menu. That struct is what is stored, replicated, sent in events and returned by reads. It runs for every line on every create and update.
- Frontend tests run on node's test runner over `*.test.ts` only; there is no component test setup. Logic that must be tested lives in `frontend/lib/`.

## Goals / Non-Goals

**Goals:**
- Put every rule that can be a pure function in `frontend/lib/`, with tests; components only wire them.
- Record the exception mark once, on the server, and let it travel inside `LineChoice`.

**Non-Goals:**
- Component or browser test tooling.
- The editor's browser-print fallback, which still prints the order as it was opened. The box's printer reads the saved order by id and is not affected.

## Decisions

**D1. The mark is a snapshot on the line, `is_exception`, `false` when absent.** Joining the live menu at read time would change old tickets when a default changes, and a removed choice would have no answer. The JSON tag is `is_exception,omitempty`: a box that predates the change sends nothing, which reads as "not an exception". A field named `is_default` would read as `false` there and highlight every choice.

**D2. An update recomputes the mark for every line it sends**, because `resolveChoices` already re-resolves them all (names behave the same way). `sideDishesChanged` compares `Choices` with `slices.Equal`, so a line whose mark changes re-notifies the kitchen with no extra code.

**D3. The manager PIN is a constant, `ORDER_REMOVE_PIN = "4444"`, next to `ORDER_ACTION_PIN`.** A second env var would have to be set in the Dockerfile, two workflows and the edge env template for a value the user asked to hardcode. `isOrderActionPinRequired` still decides whether any PIN is asked, so local dev without the env var keeps skipping both.

**D4. `PinConfirmModal` takes a required `expectedPin: string`** and an optional `pinLabel` (default `"PIN"`). Required, so a new caller cannot silently get the wrong PIN. Removal passes `pinLabel="PIN de gerente"`. The error text stays "PIN incorrecto. Intenta de nuevo."

**D5. One warning component, `UnsavedChangesModal`, over the existing `Modal`.** `window.confirm` blocks the page and cannot be styled or labeled. Copy:

| Exit | Message | Confirm |
|---|---|---|
| `close`, editor | Tienes cambios sin guardar. ¿Seguro que quieres salir? | Salir sin guardar |
| `pay`, editor | Tienes cambios sin guardar que no se cobrarán. ¿Seguro que quieres continuar al pago? | Pagar sin guardar |
| `close`, new order | No has guardado esta orden. ¿Seguro que quieres salir? | Salir sin guardar |

Title: "Cambios sin guardar". Cancel: "Seguir editando" (`secondary` variant). Confirm uses the `danger` variant. The warning's own overlay, Esc and ✕ mean "Seguir editando".

**D6. Notes on wiring the warning:**
- Render it as a sibling of the form's overlay `<div>`, inside a fragment, never inside it. React events bubble through portals, so a click on the warning's backdrop would reach the form's `onClick` and reopen the warning.
- `Modal` gets `lockScroll?: boolean`, default `true`; the warning passes `false`. The forms already lock the body. Two nested locks unmounting together can leave `document.body.style.overflow` at `"hidden"`, and the orders page stops scrolling.
- No `z-index` change is needed: the warning and the forms all use 1000, and the warning's portal comes later in `body`.
- The forms' Esc listener does nothing while the warning is open; `Modal` handles Esc then.
- "Seguir editando" takes focus when the warning opens. Otherwise focus stays on the form's input or product button, and Enter saves the order or adds a line behind the warning. The form's overlay is `inert` while the warning is open, and Tab and Shift+Tab cycle through the warning's own buttons, so neither the form nor the page behind can be reached. The cycle lives in `UnsavedChangesModal`; the shared `Modal` still has no focus trap.

**D7. A new order counts as started** when it has at least one line, a non-blank description, any non-blank contact field, a delivery pin, or a trimmed identifier that is neither empty nor equal to `identifierPrefix(orderType)`. Changing only the order type does not count.

**D8. Exceptions are violet.** Amber and red are urgency, blue is in progress, green is ready and teal is the quantity badge. New tokens in `globals.css`:

| Token | Light | Dark |
|---|---|---|
| `--color-exception` (solid chip, white text) | `#6d28d9` | `#7c3aed` |
| `--color-exception-text` | `#6d28d9` | `#c4b5fd` |
| `--color-exception-light` (note background) | `rgba(109, 40, 217, 0.1)` | `rgba(139, 92, 246, 0.2)` |

- Exception chip: background `var(--color-exception)`, color `#ffffff`, weight 800, `title` = `Cambio en {slot_name}`.
- Default chip: background `var(--color-neutral-bg)`, color `var(--color-neutral-text)`, weight 600, `title` = `{slot_name}`.
- Note: color `var(--color-exception-text)`, background `var(--color-exception-light)`, weight 800, font size `1.25rem` (the product name's, D10), no italics, left border `4px solid var(--color-exception)`, padding `0.35rem 0.6rem`, radius `var(--radius-sm)`, `marginTop` `0.25rem` as today, `overflowWrap: "anywhere"`. It keeps the 📝 icon.
- Chip size and padding stay. All chips, including the `side_dishes` fallback, change `whiteSpace` to `"normal"` and gain `overflowWrap: "anywhere"` and `maxWidth: "100%"`.

**D9. Paying from the editor reloads the order.** `OrdersPageClient` passes `PaymentModal` the `editingBill` it fetched when the editor opened, and a save never refreshes it. The editor's pay action calls the existing `handlePayClick(editingBill)`, the one the order cards use, which fetches the order by id, shows the loading overlay and reports a failed fetch in the page's error. Refreshing `editingBill` after each save was rejected: `EditOrderForm` rebuilds its lines whenever `openBill.products` changes, which would drop edits made while the refresh is in flight.

**D10. A pending line gets two rows.** Today the badge, name, countdown, 📌 and ✓ share one row; on a 380px card that leaves about 50px for the name, so it breaks mid-word. The first row becomes badge and name (`fontSize: "1.25rem"`, up from `1.1rem`, `alignItems: "flex-start"`). The second holds the arrival time on the left (indent `3.5rem`, as today) and the countdown or completion time, 📌 and ✓ on the right (`marginLeft: "auto"`, `flexWrap: "wrap"`, gap `0.5rem`). Buttons keep their `2.75rem` size. Wider cards alone were rejected: they fit fewer orders and still squeeze the name.

**D11. One row of fixed-width cards.** The cards sit in a flex scroller (`overflow-x: auto; overflow-y: hidden; align-items: flex-start; gap: 1.25rem; position: relative; padding-bottom: 0.5rem`), each `flex: 0 0 min(clamp(400px, 22vw, 520px), 100%)`. Card heights are not capped: a scroll area inside a card would hide lines from the cook, so a tall order scrolls the page. The mouse wheel is not hijacked; touch, trackpad, the scrollbar, the keyboard (`tabIndex={0}`) and the arrows move the row. No scroll snapping, which would move the row when cards come and go.

**D12. Arrows live in reserved space, not over the cards.** The board is a grid, `56px minmax(0, 1fr) 56px` with no gap, with an arrow slot on each side. The slots stay reserved while there are cards, so an arrow appearing never moves a card, and it never covers a card's buttons. Each arrow is `position: fixed; top: 50vh; transform: translateY(-50%); z-index: 40`, so it stays in reach beside a tall order. It sets neither `left` nor `right`: a fixed element then keeps the horizontal place it has in its slot, which works with the sidebar open, closed or absent. `position: sticky` does not work here, because `globals.css` sets `overflow-x: hidden` on `html` and `body`; changing that rule would also change every other page.

Under 768px wide the slots move to one 48px row above the cards, left and right, and the arrows are `position: static`: they scroll away with the page instead of covering a card.

An arrow is a 48px-wide button (min height 48px) with three stacked lines, side by side under 768px: `‹` or `›`, the count, and the countdown (`0.8rem`, monospace; `0.65rem` from `-100:00` on, so it stays inside the button). Its text color comes from `getCountdownColor`. That function's backgrounds are translucent, so the arrow layers them over an opaque one: `backgroundColor: "var(--color-surface)"` and `backgroundImage: linear-gradient(bg, bg)`, with `bg` its background. `aria-label` and `title`: `Comandas a la izquierda: 2 · más urgente: Mesa 4 -2:00`, or `a la derecha`.

**D13. Positions are measured, not observed.** The board now uses an `IntersectionObserver`, which does not fire when a card jumps from one side to the other in one frame, and would leave it counted on the wrong side. Instead the scroller's `scroll` event and a `ResizeObserver` on it, both throttled to one `requestAnimationFrame`, plus every change of the card set, read `scrollLeft`, `clientWidth` and each card's `offsetLeft` and `offsetWidth`, and pass them to pure functions. State is set only when the ids on a side change. A card counts as cut off when it is not wholly visible, with 1px of tolerance for fractional widths, so whenever the row can scroll that way there is an arrow.

## Implementation Map

### §1 PINs
- Edit `frontend/lib/orders/actionPin.ts`: add `export const ORDER_REMOVE_PIN = "4444";`. Rewrite the header comment: the PINs are on in the cloud and on the box, off when the env var is unset, and are not a security control.
- Create `frontend/lib/orders/actionPin.test.ts` (copy the imports of `lib/orders/lineChoices.test.ts`).
- Edit `frontend/components/ui/PinConfirmModal.tsx`: props at lines 12-23, comparison at line 69 (`entered !== expectedPin`), label at line 118; drop the `ORDER_ACTION_PIN` import.
- Edit `frontend/components/orders/OrdersPageClient.tsx`: `<PinConfirmModal` at line 486 gets `expectedPin={ORDER_REMOVE_PIN}` and `pinLabel="PIN de gerente"`; import at line 21.
- Edit `frontend/components/orders/PaymentModal.tsx`: `<PinConfirmModal` at line 686 gets `expectedPin={ORDER_ACTION_PIN}`; import at line 10.
- Create `backend/internal/platform/handler/order_delete_permission_test.go` (copy the JWT rig of `invoice_note_handler_test.go`, lines 28-75; route as in `routes.go:19`).

### §2 Unsaved changes
- Create `frontend/lib/orders/unsavedChanges.ts` (runtime imports relative with `.ts`, as in `lib/orders/lineChoices.ts`):
  - `interface SignedLine { product: { id: string }; quantity: number; notes: string; choices: string[] }`
  - `orderSignature(identifier: string, descriptor: string, lines: SignedLine[]): string`, moved unchanged from `EditOrderForm.tsx:67-79`
  - `type OrderExit = "close" | "pay" | "remove"`
  - `needsExitWarning(exit: OrderExit, hasUnsavedChanges: boolean): boolean`, false for `"remove"`
  - `newOrderHasChanges(draft: { identifier: string; orderType: OrderType; descriptor: string; lineCount: number; contact: OrderContact }): boolean` (D7)
  - `type ExitWarning = "close-edit" | "pay-edit" | "close-create"`, the three rows of D5 in order
  - `exitWarningCopy(warning: ExitWarning): { message: string; confirmLabel: string }`
  - Imports: `identifierPrefix` and type `OrderContact` from `./orderTypePayload.ts` (lines 23 and 40), type `OrderType` from `../../types/commandItem.ts` (line 13)
- Create `frontend/lib/orders/unsavedChanges.test.ts` (copy `lib/orders/lineChoices.test.ts`).
- Edit `frontend/components/ui/Modal.tsx`: `lockScroll` prop; the overflow code in the effect at lines 35-47 runs only when it is true.
- Create `frontend/components/orders/UnsavedChangesModal.tsx` (copy the structure of `components/ui/PinConfirmModal.tsx`): props `{ open: boolean; message: string; confirmLabel: string; onKeepEditing: () => void; onDiscard: () => void }`.
- Edit `frontend/components/orders/EditOrderForm.tsx`: state `pendingExit: "close" | "pay" | null`; `requestExit(exit: "close" | "pay")` opens the warning when `needsExitWarning(exit, isDirty)`, otherwise leaves; leaving calls `onClose()`, then `onPayClick?.()` for `"pay"`. Hooks: Esc effect at 165-176 (move it below `isDirty`, line 514), overlay clicks at 793 and 1202, back buttons at 823 and 1235, pay buttons at 1105 and 1321. Remove buttons at 1120 and 1351 stay. Both returns (784, 1190) become fragments with the warning after the overlay.
- Edit `frontend/components/orders/CreateOrderForm.tsx`: state `showExitWarning: boolean`; Esc effect at 118-130, overlay clicks at 515 and 867, back buttons at 543 and 900, returns at 506 and 855. `onClose()` after a successful create (line 371) stays direct.

- Edit `frontend/components/orders/OrdersPageClient.tsx:471`: `onPayClick={() => handlePayClick(editingBill)}` (D9). `handlePayClick` is at line 148 and does not change.

### §3 Exception mark
- Create, in `backend/internal/platform/postgres/migrations/`, `cloud/000107_add_line_choice_is_exception.{up,down}.sql` and `edge/000091_add_line_choice_is_exception.{up,down}.sql` (copy `cloud/000105_add_product_photo_key.*`). Up: `ALTER TABLE open_bill_product_choices ADD COLUMN IF NOT EXISTS is_exception BOOLEAN NOT NULL DEFAULT FALSE;`. Down: `ALTER TABLE open_bill_product_choices DROP COLUMN IF EXISTS is_exception;`. If another change took a number first, use that folder's next one.
- Edit `backend/internal/domain/dto/plate_option_slot.go:68`: `IsException bool` tagged `json:"is_exception,omitempty"`.
- Edit `backend/internal/domain/service/order_service.go:664`: `IsException: !choice.IsDefault`.
- Edit `backend/internal/platform/postgres/repository/open_bill_repository.go`: model field at 309 (`gorm:"not null;column:is_exception"`), write in `replaceLineChoices` (340), read in `loadChoicesByLine` (368). The sync applier uses `replaceLineChoices` and needs no edit.
- Edit `backend/internal/platform/mcpserver/tools_customer.go`: `lineChoiceView` gains `is_exception,omitempty`, from the stored mark when reading an order and from the slot's default when writing one.
- Edit `backend/docs/api/orders.md`: the example at 754-758 (Papas gets `"is_exception": true`) and the paragraph at 768.
- Create `backend/test/acceptance/migration/line_choice_exception_migration_test.go` (copy `delivery_fee_ico_rate_migration_test.go` in the same folder, which runs cloud and edge from one table, with its own database name for each).
- Tests in existing files: `backend/internal/domain/service/order_service_slots_test.go`, `backend/internal/domain/service/order_service_sse_test.go`, `backend/internal/platform/handler/order_handler_choices_test.go`, `backend/test/acceptance/composite/plate_option_slots_test.go`, `backend/test/acceptance/sync/plate_option_slots_test.go`.

### §4 Kitchen board
- Edit `frontend/app/globals.css`: D8 tokens after line 37 (light) and after line 136 (dark).
- Create `frontend/lib/kitchen/exceptionStyle.ts` (copy the shape of `getCountdownRowStyle` in `lib/kitchen/countdown.ts`): `choiceChip(choice: { slot_name: string; is_exception?: boolean }): { title: string; style: { backgroundColor: string; color: string; fontWeight: number } }` and `NOTE_STYLE`, a constant with D8's note values.
- Create `frontend/lib/kitchen/exceptionStyle.test.ts` (copy the imports of `lib/kitchen/clock.test.ts`).
- Edit `frontend/types/commandItem.ts:33` and `frontend/components/kitchen/KitchenCommandView.tsx:78`: choices gain `is_exception?: boolean`. Edit `frontend/types/order.ts` `LineChoice` the same way.
- Edit `frontend/components/kitchen/CommandCard.tsx`: note block at 404-417, choice chips at 433-449, `side_dishes` chips at 468-486 (wrapping only).

### §5 Sideways board (read `frontend/lib/kitchen/countdown.ts` for `getCountdownColor` and `formatCountdown`)
- Edit `frontend/components/kitchen/CommandCard.tsx`: line layout per D10, main row at 238-401 and arrival time at 403.
- Edit `frontend/lib/kitchen/boardLayout.ts`: replace `KITCHEN_GRID_COLUMNS` with `export const KITCHEN_CARD_WIDTH = "min(clamp(400px, 22vw, 520px), 100%)";`, and rewrite `frontend/lib/kitchen/boardLayout.test.ts` for it.
- Create `frontend/lib/kitchen/boardScroll.ts` and `boardScroll.test.ts` (copy the shape of `lib/kitchen/offscreen.ts` and its test):
  - `type BoardSide = "left" | "right"`
  - `interface BoardView { scrollLeft: number; width: number }`
  - `interface CardBox { id: string; left: number; width: number }`, cards in board order
  - `cutOffCards(view: BoardView, cards: CardBox[]): Record<BoardSide, string[]>`: left when `left < scrollLeft - 1`, otherwise right when `left + width > scrollLeft + view.width + 1`
  - `nextScrollLeft(view: BoardView, cards: CardBox[], side: BoardSide): number`. Right: the `left` of the first card with `left > scrollLeft + 1` and `left + width > scrollLeft + view.width + 1`. Left: `Math.max(0, left + width - view.width)` of the last card with `left < scrollLeft - 1`. With no such card, the current `scrollLeft`. The browser clamps the right end.
- Edit `frontend/lib/kitchen/offscreen.ts`: delete `OffscreenDirection` and the two `direction` fields. `summarizeOffscreen` is called once per side. Update `offscreen.test.ts`: the `card` helper loses its `direction` argument, and "scrolled down past older cards" becomes "the most urgent card wins whatever its order", without the direction assertion.
- Create `frontend/components/kitchen/BoardSideArrow.tsx`: props `{ side: BoardSide; summary: OffscreenSummary | null; onScroll: (side: BoardSide) => void }`; it renders nothing when `summary` is null. Copy the structure of `frontend/components/kitchen/OffscreenCommandsBar.tsx`, then delete `frontend/components/kitchen/OffscreenCommandsBar.tsx`.
- Create `frontend/components/kitchen/KitchenBoard.module.css` (copy the conventions of `components/layout/TopBar.module.css`): `.board`, `.slot`, `.arrow`, `.row`, `.card`, with the D11 and D12 rules and the `max-width: 767px` layout. `.card` sets only `min-width: 0`; the component sets the width inline on the card wrapper, ``style={{ flex: `0 0 ${KITCHEN_CARD_WIDTH}` }}``.
- Edit `frontend/components/kitchen/KitchenCommandView.tsx`: imports at 19-24; replace the observer, summary and `scrollToCommand` at 160-211 with the D13 measuring and one summary per side; replace the grid at 711-742; delete the bar at 746; outer padding `1rem 1rem 5rem 1rem` becomes `1rem`. The arrow calls `scroller.scrollTo({ left: nextScrollLeft(...), behavior })`, where `behavior` is `"auto"` under `prefers-reduced-motion: reduce` and `"smooth"` otherwise. The scroller gets `role="region"`, `aria-label="Comandas pendientes"` and `tabIndex={0}`.

## Manual check setup

A throwaway cloud stack, used by the `pnpm dev` checks in tasks.md. Variables on the command line win over `backend/.env`, which must exist and is not read by agents. The e-invoicing URL points nowhere so that no invoice leaves the machine.

1. Database: `docker run -d --rm --name laguna-manual -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=laguna_escondida -p 127.0.0.1:5434:5432 postgres:16-alpine`.
2. Backend, from `backend/`: `DB_HOST=localhost DB_PORT=5434 DB_USER=postgres DB_PASSWORD=postgres DB_NAME=laguna_escondida DB_MIGRATION_USER=postgres DB_MIGRATION_PASSWORD=postgres PORT=8080 PUBLIC_API_URL=http://localhost:8080 ADMIN_API_KEY=local-admin ELECTRONIC_INVOICE_URL=http://127.0.0.1:9 make run-cloud`. Migrations run at startup.
3. Organization and admin, both with the header `X-API-Key: local-admin`: `POST /api/platform/organizations` with `{"name":"Prueba","slug":"prueba"}`, then `POST /api/users` with `{"organization":"prueba","username":"admin","name":"Admin","email":"admin@example.com","password":"password123","role_ids":[2]}`.
4. Frontend, from `frontend/`: `NEXT_PUBLIC_API_URL=http://localhost:8080/api pnpm dev`. Sign in as `admin@example.com`. No PIN is asked; prefix `NEXT_PUBLIC_ORDER_ACTION_PIN=1234` to turn the PINs on.
5. Menu, as that admin through the catalog import (`backend/docs/api/catalog-import.md`): a beer, and a tilapia prepared in the kitchen area with the slots of the "Configuring the tilapia" scenario in `openspec/specs/plate-option-slots/spec.md`.
6. Create a "Para llevar" order. The cloud form offers no table orders; the editor behaves the same. An unpaid takeaway does not reach the kitchen board: pay it, or create a table order through the API, for the board checks.
7. Afterwards: `docker stop laguna-manual`.

## Security

Attack classes considered: missing function-level authorization, client-side control bypass, mass assignment and forged sync payloads (WEB-PROTOCOL-AND-AUTH, CLIENT-SIDE, DATA-ISOLATION-AND-LIFECYCLE, PROTOCOLS-RPC-AND-MESSAGING).

- **Removing an order.** Lower-trust principal: a logged-in user without delete rights. They control the `DELETE /api/orders/:id` request and can read both PINs in the page's JavaScript. Control: `RequirePermission(permissions.OrdersDelete)` in `backend/internal/platform/handler/routes.go:19`, unchanged. Protected: open orders and their stock. If it failed, anyone could void an order. The PIN is a guard against slips, not a control: a manager's session left open can still remove an order through the API without it.
- **Setting the mark.** Lower-trust principal: an authenticated client or agent creating or updating an order. Control: `OrderProductItem.Choices` is `[]string` and `ResolvedChoices` is `json:"-"` (`backend/internal/domain/dto/open_bill.go:182-184`), so a request cannot carry a mark; objects fail to decode. Protected: the kitchen's reading of a ticket.
- **Edge to cloud push.** Lower-trust principal: an enrolled box. It already controls the names and ids of its own orders' choices; the mark adds one boolean used only for display. Tenant scoping stays in the open-bill sync applier and `postgres.TenantOwned`. If a box sent a wrong mark, its own organization would see a wrong color.

Nothing here depends on facts outside the repo.

**Review of the implemented diff (source review, 2026-12-27).** No confirmed findings and no needs-validation items. Checked:

- `DELETE /api/orders/:id` has one registration, still behind `RequirePermission(permissions.OrdersDelete)`; `TestDeleteOrder_ServerRoleIsForbidden` covers the 403, the 401 and the allowed role.
- `resolveChoices` is the only code that computes the mark. Create and update requests carry choices as `[]string`, and `ResolvedChoices` stays `json:"-"`; `TestOrderHandler_CreateOrder_ChoiceObjects_Returns400` covers a forged mark.
- The sync applier stores a pushed mark with the line, whose upsert keeps `postgres.SameOrganization`, and the choice rows stay `postgres.TenantOwned`.
- The new UI renders notes, choice names and labels as React text and attributes, with no raw HTML.

## Risks / Trade-offs

- [During the upgrade, an open line with a swap shows it in neutral gray] → The names are still right, and saving any edit to the order recomputes the mark. Release outside service hours.
- [A new box pushes to an older cloud] → The cloud ignores the unknown field and stores no mark; nothing fails. Release the cloud first.
- [4444 is in the page's JavaScript] → Accepted; see Security.
- [One row shows fewer orders at once than the grid: about 4 on a 1920px screen, where two rows of short orders fit before] → The arrows keep the count and the most urgent countdown in view. The card width is one constant if more must fit.
- [When an order on the left finishes, the ones after it slide left under the cook's finger] → The grid already reflows this way, and the "✓ Lista" flash gives notice.
- [A tall in-progress strip can push the row below the screen] → The arrows only announce left and right; the strip stays as it is. At mid-screen an arrow can overlap the strip's outer edge, never a card.
- [UI wiring has no automated test] → Rules are tested in `lib/`; tasks.md lists the manual checks.

## Migration Plan

1. Release the cloud (`cloud/vX.Y.Z`): its migration adds a column with a default, so old and new tasks can run side by side.
2. Release the edge (`edge/vX.Y.Z`). `edge/compat.json` stays unchanged.
3. Rollback: redeploy the previous version; the extra column is harmless and the down migration drops it.
