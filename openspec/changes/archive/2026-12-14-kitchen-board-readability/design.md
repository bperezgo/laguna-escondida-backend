# Design

## Context

See proposal.md (Why). The "Comandas" board is `KitchenCommandView`, which groups the SSE lines into one `GroupedCommand` per `temporal_identifier` and renders a `CommandCard` for each in a CSS grid. Today:

- The card header shows only the first line's `created_at` (`CommandCard.tsx:181`). Each line shows a countdown, or the completion time once struck. No line shows its own arrival time.
- The board is capped at `maxWidth: 1600px` (`KitchenCommandView.tsx:490`, and the tabs header at `app/(main)/kitchen/page.tsx:26`), with columns of `minmax(min(380px, 100%), 1fr)` (`KitchenCommandView.tsx:659`). On wide screens the extra width is wasted, so cards stay at about 385px.
- A line row is `[xN badge][name flex:1][countdown][📌][✓]`. The name has `minWidth: 0` but no wrapping rule, so a long single word is drawn under the countdown.
- The page scrolls the window (the app shell doesn't add a scroll container). On macOS the scrollbar is hidden until the user scrolls.

Frontend tests run on the Node test runner over `**/*.test.ts` only, with no component tests. So everything testable lives in pure `lib/` modules, and components stay thin. Relative imports inside `lib/` use the `.ts` extension (e.g. `lib/plans.ts`), and `@/` is only allowed for `import type`, because the test runner can't resolve the alias.

## Goals / Non-Goals

**Goals:**
- Pure, tested helpers for the arrival clock, the grid columns and the off-screen summary.
- One `IntersectionObserver` for the whole board, not one per card.

**Non-Goals:**
- The "Listas" view (`KitchenReadyView`, `ReadyCommandCard`) and the "En Progreso" strip don't change.
- No change to card order (still oldest first) or to the countdown thresholds.
- No backend or API change.

## Decisions

### D1. Arrival time on its own row, on every line
Under each line's main row, before notes, a small row shows `🕐 <time>`. It's indented `3.5rem` (the 3rem badge plus the 0.5rem gap) so it lines up with the name, at `fontSize: "0.8rem"`, `color: "var(--color-text-secondary)"`. It shows on every line, pending or struck, because the user didn't ask to limit it. *Alternative:* putting the time in the main row was rejected: the row is already the cause of the overlap.

The clock format moves out of the component into `formatKitchenClock(value: string): string` in `lib/kitchen/clock.ts`. It returns `formatTime(value, inBusinessTimeZone({ hour: "2-digit", minute: "2-digit", hour12: true }))`, exactly what `formatClock` does today. `CommandCard` uses it for the header, struck lines and the new row.

### D2. Grid columns grow with the screen
`lib/kitchen/boardLayout.ts` exports
`KITCHEN_GRID_COLUMNS = "repeat(auto-fill, minmax(min(clamp(380px, 22vw, 520px), 100%), 1fr))"`.
At 1440px wide that gives 3 columns (same as today). At 1920px, 4 columns of about 460px. At 2560px, 4 columns of about 617px. Below 380px, 1 full-width column. The `maxWidth: "1600px"` is deleted in `KitchenCommandView.tsx:490` and `app/(main)/kitchen/page.tsx:26`, keeping `margin: "0 auto"`. *Alternative:* raising the cap to 2400px was rejected: any cap brings the waste back on the next larger screen.

### D3. Names wrap
The name span at `CommandCard.tsx:282-291` gets `overflowWrap: "anywhere"`. The countdown and buttons already have fixed widths and `flexShrink: 0`, so a long name wraps instead of covering them.

### D4. Off-screen detection with one IntersectionObserver
In `KitchenCommandView`, each `CommandCard` is wrapped in `<div data-command-id={command.id} ref={...} style={{ minWidth: 0 }}>`, and the elements are kept in `cardElsRef = useRef(new Map<string, HTMLDivElement>())`. A `useEffect` keyed on `commandIdsKey = commands.map(c => c.id).join("|")` does the following:
1. Disconnects the previous observer and resets `offscreen` state (`Map<string, "above" | "below">`) to empty.
2. Creates `new IntersectionObserver(cb, { root: null, rootMargin: "0px 0px -56px 0px", threshold: 0 })`. The `-56px` treats a card hidden behind the bar as off screen.
3. Observes every element in `cardElsRef`.

The callback copies the map. For each entry it deletes the id when `isIntersecting`; otherwise it sets `"above"` when `entry.boundingClientRect.top < 0`, else `"below"`. The observer fires once for every element right after it's observed, so the state is correct from the first paint. The cleanup disconnects.

*Alternative:* scroll listener plus `getBoundingClientRect` per card was rejected as more work per frame and more code.

### D5. Off-screen summary is a pure function
`lib/kitchen/offscreen.ts`:

```ts
import type { OpenBillProductStatus } from "@/types/commandItem";
import { calculateRemainingMs } from "./countdown.ts";

export type OffscreenDirection = "above" | "below";

export interface OffscreenCard {
  id: string;
  temporal_identifier: string;
  direction: OffscreenDirection;
  items: { status: OpenBillProductStatus; priority: number; created_at: string }[];
}

export interface OffscreenSummary {
  count: number;
  target: {
    id: string;
    temporal_identifier: string;
    direction: OffscreenDirection;
    remainingMs: number;
  };
}

export function summarizeOffscreen(cards: OffscreenCard[], now: number): OffscreenSummary | null;
```

Rules:
- Lines with `status === "completed"` are ignored. A card with no other lines (it's flashing "✓ Lista" and leaving) isn't counted.
- If no card is left, it returns `null`.
- A card's urgency is the minimum `calculateRemainingMs(priority, created_at, now)` over its counted lines. The target is the card with the lowest urgency; on a tie, the earlier card in the input (board order).
- `count` is the number of cards counted.

`KitchenCommandView` builds the input from `commands.filter(c => offscreen.has(c.id))` in board order, with `direction: offscreen.get(c.id)!`, and calls it with the shared `now`.

`countdown.ts` has no imports, so `offscreen.ts` stays runnable under the test runner.

### D6. The bar
`components/kitchen/OffscreenCommandsBar.tsx` (client component, inline styles like the rest of `components/kitchen/`):

```ts
interface OffscreenCommandsBarProps {
  summary: OffscreenSummary | null;
  onGo: (commandId: string) => void;
}
```

It renders nothing when `summary` is `null`. Otherwise it renders a `<button type="button">` with:
- Position: `position: "fixed"`, `left: 0`, `right: 0`, `bottom: 0`, `height: "56px"`, `zIndex: 50`.
- Layout: `width: "100%"`, `border: "none"`, `display: "flex"`, `alignItems: "center"`, `justifyContent: "center"`, `gap: "0.75rem"`.
- Look: `fontSize: "1.1rem"`, `fontWeight: "bold"`, `cursor: "pointer"`, `boxShadow: "var(--shadow-md)"`.
- Colors: `backgroundColor` and `color` from `getCountdownColor(summary.target.remainingMs)`.

The text is `` `${arrow} ${count} ${count === 1 ? "comanda" : "comandas"} fuera de pantalla · más urgente: ${temporal_identifier} ${formatCountdown(remainingMs)}` ``, where `arrow` is `"↑"` for `"above"` and `"↓"` for `"below"`. `aria-label` is the same text. Clicking calls `onGo(summary.target.id)`.

`KitchenCommandView` passes `onGo = (id) => cardElsRef.current.get(id)?.scrollIntoView({ behavior: "smooth", block: "center" })` and renders the bar as the last child of its outer div. The outer div's `padding: "1rem"` becomes `padding: "1rem 1rem 5rem 1rem"`, so the last card can scroll clear of the bar.

## Implementation Map

### §1 Arrival time and wrapping names
- **Create** `frontend/lib/kitchen/clock.ts`. Model it on `frontend/lib/kitchen/tabAttention.ts` (a small pure module). It exports `formatKitchenClock(value: string): string` (D1) and imports `formatTime` and `inBusinessTimeZone` from `"../format.ts"`.
- **Create** `frontend/lib/kitchen/clock.test.ts`, modeled on `frontend/lib/format.test.ts`.
- **Edit** `frontend/components/kitchen/CommandCard.tsx`:
  - Delete the local `formatClock` (lines 48-53) and the `formatTime, inBusinessTimeZone` import (line 12). Import `formatKitchenClock` from `@/lib/kitchen/clock` and use it at line 181 and line 309.
  - Add `overflowWrap: "anywhere"` to the name span style (lines 282-289).
  - Insert the arrival row (D1) right before `{item.notes && (` at line 409.

### §2 Board width
- **Create** `frontend/lib/kitchen/boardLayout.ts` with `KITCHEN_GRID_COLUMNS` (D2), and `frontend/lib/kitchen/boardLayout.test.ts`.
- **Edit** `frontend/components/kitchen/KitchenCommandView.tsx`: delete `maxWidth: "1600px",` (line 490), and set `gridTemplateColumns: KITCHEN_GRID_COLUMNS` (lines 659-660).
- **Edit** `frontend/app/(main)/kitchen/page.tsx`: delete `maxWidth: "1600px",` (line 26).

### §3 Off-screen summary (pure)
- **Create** `frontend/lib/kitchen/offscreen.ts` (D5), modeled on `frontend/lib/kitchen/newOrderTracker.ts`.
- **Create** `frontend/lib/kitchen/offscreen.test.ts`, modeled on `frontend/lib/kitchen/newOrderTracker.test.ts`.

### §4 Off-screen bar and wiring
- **Create** `frontend/components/kitchen/OffscreenCommandsBar.tsx` (D6), styled the way `frontend/components/kitchen/InProgressStrip.tsx` is.
- **Edit** `frontend/components/kitchen/KitchenCommandView.tsx`:
  - Add `cardElsRef`, the `offscreen` state, `commandIdsKey` and the observer effect (D4) after the `commands` memo (line 95-152).
  - Add `offscreenSummary = useMemo(() => summarizeOffscreen(..., now), [commands, offscreen, now])`.
  - Wrap `<CommandCard>` (line 665) in the ref'd div, with `key` moved to the wrapper.
  - Change the outer `padding` (line 485).
  - Render `<OffscreenCommandsBar summary={offscreenSummary} onGo={scrollToCommand} />` just before the closing `</div>` of the outer container, before `<style jsx global>`.

## Security — N/A

Presentation-only change over data the board already receives. No new input, endpoint, role or storage.

## Risks / Trade-offs

- [The bar covers the bottom 56px of the board] → bottom padding of 5rem, plus the observer's `-56px` root margin, so a card hidden behind the bar counts as off screen.
- [Re-creating the observer whenever the card set changes] → it changes only when a card is added or removed (a few times a minute at most). Observing ~20 elements is cheap.
- [Wider cards on huge screens may look sparse] → the minimum width tops out at 520px. On very wide screens auto-fill adds columns instead of stretching cards forever.
- [The `es-CO` formatter may use a narrow no-break space before "p. m."] → tests match the time with a regex (`/^08:42\sp\.\s?m\.$/u`), not a literal string.

## Migration Plan

Frontend-only and stateless: ships with the next cloud release and the next edge release. Rollback is a revert.
