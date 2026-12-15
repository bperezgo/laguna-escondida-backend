# Tasks

All commands run from `frontend/`. The test runner is `pnpm test` (Node test runner over `**/*.test.ts`); run one file with `node --disable-warning=MODULE_TYPELESS_PACKAGE_JSON --test lib/kitchen/<file>.test.ts`.

## 1. Arrival time on every line and wrapping names

- [x] 1.1 Write `frontend/lib/kitchen/clock.test.ts` before the module exists. Import `formatKitchenClock` from `./clock.ts` and `setFormatSettings`/`resetFormatSettings` from `../format.ts`. Cases: (a) "device in another time zone": with `setFormatSettings({ locale: "es-CO", currency: "COP", timeZone: "America/Bogota" })`, `formatKitchenClock("2026-11-30T01:42:00Z")` matches `/^08:42\sp\.\s?m\.$/u`; (b) "a 19:42 line": `formatKitchenClock("2026-11-30T00:42:00Z")` matches `/^07:42\sp\.\s?m\.$/u`. Call `resetFormatSettings()` after each test. Verify: the file fails with a missing-module error for `./clock.ts`.
- [x] 1.2 Create `frontend/lib/kitchen/clock.ts` exporting `formatKitchenClock` as in design.md D1. Verify: `node --disable-warning=MODULE_TYPELESS_PACKAGE_JSON --test lib/kitchen/clock.test.ts` passes both cases.
- [x] 1.3 Edit `frontend/components/kitchen/CommandCard.tsx` as in the Implementation Map §1: replace the local `formatClock` with `formatKitchenClock` (header at line 181, struck line at line 309), and add `overflowWrap: "anywhere"` to the name span. Verify: `pnpm exec tsc --noEmit` reports no errors.
- [x] 1.4 In the same file, insert the arrival row before `{item.notes && (` (line 409): `<div style={{ paddingLeft: "3.5rem", fontSize: "0.8rem", color: "var(--color-text-secondary)" }}>🕐 {formatKitchenClock(item.created_at)}</div>`. Verify: `pnpm exec tsc --noEmit` and `pnpm lint` report no errors.

## 2. Board uses the screen width (parallel-safe with §3)

- [x] 2.1 Write `frontend/lib/kitchen/boardLayout.test.ts` before the module exists. Import `KITCHEN_GRID_COLUMNS` from `./boardLayout.ts`. Cases: (a) it equals `"repeat(auto-fill, minmax(min(clamp(380px, 22vw, 520px), 100%), 1fr))"`; (b) it contains `"100%"` so a screen narrower than 380px gets one full-width column. Verify: the file fails with a missing-module error for `./boardLayout.ts`.
- [x] 2.2 Create `frontend/lib/kitchen/boardLayout.ts` exporting `KITCHEN_GRID_COLUMNS` (design.md D2). Verify: `node --disable-warning=MODULE_TYPELESS_PACKAGE_JSON --test lib/kitchen/boardLayout.test.ts` passes.
- [x] 2.3 Edit `frontend/components/kitchen/KitchenCommandView.tsx`: delete `maxWidth: "1600px",` at line 490, set `gridTemplateColumns: KITCHEN_GRID_COLUMNS` at lines 659-660, and import it from `@/lib/kitchen/boardLayout`. Edit `frontend/app/(main)/kitchen/page.tsx`: delete `maxWidth: "1600px",` at line 26. Verify: `pnpm exec tsc --noEmit` reports no errors.

## 3. Off-screen summary (parallel-safe with §2)

- [x] 3.1 Write `frontend/lib/kitchen/offscreen.test.ts` before the module exists. Import `summarizeOffscreen` from `./offscreen.ts` and `calculateRemainingMs` from `./countdown.ts`. Use a fixed `now = Date.parse("2026-11-30T01:00:00Z")` and lines built with priority 0 (30-minute target). Cases:
  - "no cards" returns `null`.
  - "four cards fit, two do not": two below cards, created 10 and 25 minutes before `now`, give `count` 2, the target is the 25-minute card, and `remainingMs` equals `calculateRemainingMs(0, itsCreatedAt, now)`.
  - "scrolled down past older cards": an above card created 32 minutes ago and a below card created 5 minutes ago give a target with `direction` `"above"`.
  - "overdue order below the fold": one below card created 32 minutes ago gives `remainingMs` −120000.
  - "completed lines do not count": a card whose 40-minute-old line is `completed` and whose other line is 5 minutes old has urgency from the 5-minute line.
  - "a card with only completed lines is not counted": returns `null` when it is the only card.
  - "tie keeps board order": two cards with equal urgency target the first.

  Verify: the file fails with a missing-module error for `./offscreen.ts`.
- [x] 3.2 Create `frontend/lib/kitchen/offscreen.ts` with the types and `summarizeOffscreen` from design.md D5. Verify: `node --disable-warning=MODULE_TYPELESS_PACKAGE_JSON --test lib/kitchen/offscreen.test.ts` passes all seven cases.

## 4. Off-screen bar on the board (after §2 and §3)

- [x] 4.1 Create `frontend/components/kitchen/OffscreenCommandsBar.tsx` exactly as design.md D6: props `summary` and `onGo`, renders nothing for `null`, fixed 56px button with countdown colors and the text/aria-label format given there. Verify: `pnpm exec tsc --noEmit` reports no errors.
- [x] 4.2 Edit `frontend/components/kitchen/KitchenCommandView.tsx` per the Implementation Map §4:
  - Add `cardElsRef`, the `offscreen` state and the observer effect keyed on `commandIdsKey` (D4).
  - Add the `offscreenSummary` memo (D5).
  - Wrap each `CommandCard` in `<div key={command.id} data-command-id={command.id} ref={...} style={{ minWidth: 0 }}>`; the ref callback sets or deletes the map entry.
  - Change the outer padding to `"1rem 1rem 5rem 1rem"`.
  - Render `<OffscreenCommandsBar summary={offscreenSummary} onGo={scrollToCommand} />`, where `scrollToCommand` calls `scrollIntoView({ behavior: "smooth", block: "center" })` on the card's wrapper.

  Verify: `pnpm exec tsc --noEmit`, `pnpm lint` and `pnpm test` all pass.

## 5. Check on the running board

- [ ] 5.1 Run `pnpm dev` with the backend running (`make run-edge` in `backend/`), open `/kitchen`, and create orders from the orders page. Expected results:
  - **Second round:** add a line to an existing table a minute later. Both lines show their own 🕐 time.
  - **Completed line:** strike a line. It keeps its 🕐 arrival time and shows ✓ with its completion time.
  - **Long name:** a product with a long single-word name wraps, and the countdown stays fully visible.
  - **Wide screen:** in a 2560px-wide window, every card is wider than 500px.
  - **Narrow screen:** below 380px wide, there is one full-width column.
  - **Off screen, below:** with more cards than fit, the bar appears with the count, the most urgent table and its countdown in that countdown's color.
  - **Tapping the bar:** scrolls that card into view.
  - **All visible:** the bar disappears when every card is visible.
  - **Off screen, above:** scrolled to the bottom with an urgent card above, the bar shows ↑.

## Workflow follow-up

- Run the spec-readiness skill on this change and fix every blocking question before implementing.
- Archive the change after review and merge.
