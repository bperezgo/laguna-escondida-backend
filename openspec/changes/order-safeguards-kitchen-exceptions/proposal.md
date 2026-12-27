# Proposal

## Why

Staff lose order edits when they click outside the order modal, anyone who knows the everyday PIN can remove an order, and cooks miss swapped sides, notes and long plate names on the kitchen board. Each one ends in a wrong plate, a wrong bill or an order removed without a manager.

## What Changes

- Leaving the order editor or the create-order form with unsaved changes (click outside, Esc, close/back button) asks for confirmation in Spanish first. Going to pay from the editor with unsaved changes asks too, saying they won't be charged.
- Paying from the editor right after saving charges the saved order; today the payment screen and its cash change use the total from when the order was opened.
- Removing an order asks for a manager PIN, `4444`, in the cloud and on the box. Paying keeps the current PIN, `1234`.
- Each choice an order line records says whether it is an exception, meaning it was not the slot's default when the line was taken or last changed. The flag is stored, replicated and sent to the kitchen.
- On the kitchen's pending board, exceptions stand out in a color no other state uses, defaults turn neutral, and notes use the exception color with more weight and size.
- On the same board, a plate's name gets the line's full width in larger text, and long choice names wrap.
- The board becomes one row that scrolls sideways, oldest order first. Small arrows at its left and right edges show, only when orders are cut off on that side, how many there are and the most urgent countdown. They replace the bar at the bottom of the screen.

**Not included**

- A PIN for removing lines from an order; the 5-minute line lock stays as it is.
- PINs per organization or checked by the backend.
- Any change to the "Listas" view or the in-progress strip, and highlighting on lines taken before the upgrade.
- A warning when the browser tab is closed or reloaded.

## Capabilities

### New Capabilities

- `order-editing-safeguards`: the confirmations staff go through before losing unsaved order changes, paying an order or removing one.

### Modified Capabilities

- `plate-option-slots`: a line's recorded choices also say whether each one is an exception.
- `kitchen-board`: exceptions and notes stand out, names get more room, and the board scrolls sideways with edge arrows.

## Impact

- **API:** `choices[]` on order reads and the kitchen feed gains an optional `is_exception`. Additive; documented in `backend/docs/api/orders.md`.
- **Data:** one new column on `open_bill_product_choices`, cloud and edge migrations.
- **Release:** needs a cloud and an edge release, cloud first. `min_cloud` does not change.
- **Trust boundary:** edge↔cloud sync carries one more display-only field. The PIN is not a security control; `orders:delete` stays the one that decides who removes an order.
- **Touches:** `backend/internal/domain/dto/plate_option_slot.go`, `backend/internal/domain/service/order_service.go`, `backend/internal/platform/postgres/repository/open_bill_repository.go`, cloud and edge migrations, `backend/docs/api/orders.md`, `frontend/components/orders`, `frontend/components/kitchen`, `frontend/components/ui`, `frontend/lib/orders`, `frontend/lib/kitchen`, `frontend/app/globals.css`.
- **Depends on:** none.
