# Proposal

## Why

Cooks lose information on the kitchen board ("Comandas"). Since the per-line tab was removed (2026-07-28), a second round that joins an existing card shows no arrival time. On high-resolution screens, long plate names overlap the countdown. And when more cards exist than fit on screen, nothing says so: on macOS the scrollbar stays hidden, so an order already waiting 10 minutes went unnoticed below the fold.

## What Changes

- Every line on a kitchen card shows the time it arrived, in the restaurant's time zone, on its own row under the product name.
- The board uses the full screen width (the 1600px cap goes away) and its columns widen with the screen; plate names wrap instead of overflowing into the countdown.
- A bar fixed to the bottom of the screen appears whenever one or more cards are off screen. It shows how many are off screen and the most urgent one's table and countdown, takes that countdown's urgency color, and scrolls to that card when tapped.

## Capabilities

### New Capabilities
- `kitchen-board`: what the kitchen "Comandas" board shows cooks and how it stays readable: line arrival times, layout on wide screens, and the alert for cards that are off screen.

### Modified Capabilities
(none)

## Impact

- Frontend only, on the "Comandas" view of `/kitchen`. The "Listas" view (`KitchenReadyView`) is unchanged.
- No API, backend, or data change: `created_at` already arrives for every line.
- Trust boundary: none. The change is presentation only, over data the board already receives.

Touches: `frontend/components/kitchen/CommandCard.tsx`, `frontend/components/kitchen/KitchenCommandView.tsx`, `frontend/app/(main)/kitchen/page.tsx`, new `frontend/components/kitchen/OffscreenCommandsBar.tsx`, new `frontend/lib/kitchen/offscreen.ts` (+ test), new `frontend/lib/kitchen/boardLayout.ts` (+ test).

Depends on: none.
