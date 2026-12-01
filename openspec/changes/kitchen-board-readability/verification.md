# Verification: kitchen-board-readability

Commit `f9b00be` · base `origin/main` · 2026-11-30

## Verdict
Ready for human review: the pure helpers match the design and are well tested, but most scenarios depend on rendering and an IntersectionObserver that no test covers, and the manual board check (5.1) is not done. Scenarios 2 proven, 7 weak, 3 missing. Tasks 11/12 checked, 0 false claims. Checks: all green.

## Read these yourself
1. `frontend/components/kitchen/KitchenCommandView.tsx:160-211, 720-746`: the observer effect, the summary memo, the ref'd card wrappers and the bar. None of it is tested. The effect resets the map with a `first` flag inside the first callback instead of clearing state at effect start (D4 step 1). Check that this is right when the board goes empty or a card is added while scrolled.
2. `frontend/components/kitchen/OffscreenCommandsBar.tsx:12-46`: the bar text, the arrow, the colors and `onGo`. No test covers them. The fixed `zIndex: 50` bar sits over the whole viewport width, including any app-shell sidebar.
3. `frontend/components/kitchen/CommandCard.tsx:281, 403`: `overflowWrap: "anywhere"` and the new arrival row. Only manual check 5.1 would show the layout works (long names, struck lines).

## Scenarios → tests
| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| kitchen-board: A second round joins an existing card | weak | `frontend/lib/kitchen/clock.test.ts:15` "a 19:42 line reads 07:42 p. m." | `assert.match(formatKitchenClock("2026-11-30T00:42:00Z"), /^07:42\sp\.\s?m\.$/)`: only the formatter. Nothing checks that each line renders its own time (`CommandCard.tsx:403`), and the 08:20 value is never tested |
| kitchen-board: Completed line keeps its arrival time | missing | none | The arrival row at `CommandCard.tsx:403` renders for every line, struck or not, but no test checks it |
| kitchen-board: Device in another time zone | proven | `frontend/lib/kitchen/clock.test.ts:10` "device in another time zone shows the restaurant's time" | `assert.match(formatKitchenClock("2026-11-30T01:42:00Z"), /^08:42\sp\.\s?m\.$/)`. This machine's zone is America/Bogota, so the normal run alone proves nothing. It also passed with `TZ=UTC` and `TZ=Asia/Tokyo`, which I ran |
| kitchen-board: A long single-word name | missing | none | CSS only (`CommandCard.tsx:281`), no test |
| kitchen-board: A 2560px-wide screen | weak | `frontend/lib/kitchen/boardLayout.test.ts:5` | `assert.equal(KITCHEN_GRID_COLUMNS, "repeat(auto-fill, minmax(min(clamp(380px, 22vw, 520px), 100%), 1fr))")`: checks the string, not the card width. By arithmetic it gives about 617px cards at 2560px |
| kitchen-board: A narrow screen | weak | `frontend/lib/kitchen/boardLayout.test.ts:12` | `assert.ok(KITCHEN_GRID_COLUMNS.includes("100%"))`: checks a substring, not the layout |
| kitchen-board: Four cards fit, two do not | weak | `frontend/lib/kitchen/offscreen.test.ts:26` | `assert.equal(summary?.count, 2); assert.equal(summary?.target.id, "b")`: the pure summary is proven. Which cards count as off screen (the IntersectionObserver) and the bar text are untested |
| kitchen-board: All cards visible | weak | `frontend/lib/kitchen/offscreen.test.ts:22` "no cards" | `assert.equal(summarizeOffscreen([], now), null)`: proves the null path only. The observer marking every card as visible and the bar returning null are untested |
| kitchen-board: Scrolled down past older cards | weak | `frontend/lib/kitchen/offscreen.test.ts:36` | `assert.equal(summary?.target.direction, "above")`: the direction is proven. The "↑" arrow (`OffscreenCommandsBar.tsx:15`) and the observer's `top < 0` rule are untested |
| kitchen-board: Overdue order below the fold | weak | `frontend/lib/kitchen/offscreen.test.ts:45` | `assert.equal(summary?.target.remainingMs, -120000)`. No test checks the overdue color or the "-2:00" text, and `countdown.ts` has no test file. Run by hand: `formatCountdown(-120000)` = `-2:00` and `getCountdownColor` = `var(--color-danger)`/white |
| kitchen-board: Tapping the bar | missing | none | `scrollIntoView` at `KitchenCommandView.tsx:208-211`, untested; manual 5.1 is not done |
| kitchen-board: Completed lines do not count | proven | `frontend/lib/kitchen/offscreen.test.ts:50` (and :58) | `assert.equal(summary?.target.remainingMs, calculateRemainingMs(0, minutesAgo(5), now))`; for a card with only completed lines, `summarizeOffscreen(...)` equals `null` |

## Task claims
| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | `frontend/lib/kitchen/clock.test.ts:1-18` | test fails first with a missing-module error | unverified: test and module arrived in one commit, so the red step can't be reproduced. The test exists and matches the task's cases (no `/u` flag, which doesn't matter for `\s`) |
| 1.2 | `frontend/lib/kitchen/clock.ts:3` | `node --test lib/kitchen/clock.test.ts` | ran, passed (2/2) |
| 1.3 | `frontend/components/kitchen/CommandCard.tsx:12,174,281,303` | `pnpm exec tsc --noEmit` | ran, passed |
| 1.4 | `frontend/components/kitchen/CommandCard.tsx:403` | `tsc --noEmit`, `pnpm lint` | ran, passed (lint has 0 errors; its 73 warnings are in files this change doesn't touch) |
| 2.1 | `frontend/lib/kitchen/boardLayout.test.ts:1-14` | test fails first | unverified: same reason as 1.1 |
| 2.2 | `frontend/lib/kitchen/boardLayout.ts:1` | `node --test lib/kitchen/boardLayout.test.ts` | ran, passed (2/2) |
| 2.3 | `frontend/components/kitchen/KitchenCommandView.tsx:19,717` (maxWidth removed); `frontend/app/(main)/kitchen/page.tsx:26` (maxWidth removed) | `tsc --noEmit` | ran, passed |
| 3.1 | `frontend/lib/kitchen/offscreen.test.ts:1-71` | test fails first | unverified: same reason as 1.1. All 7 named cases are present |
| 3.2 | `frontend/lib/kitchen/offscreen.ts:23-48` | `node --test lib/kitchen/offscreen.test.ts` | ran, passed (7/7) |
| 4.1 | `frontend/components/kitchen/OffscreenCommandsBar.tsx:11-48` | `tsc --noEmit` | ran, passed |
| 4.2 | `frontend/components/kitchen/KitchenCommandView.tsx:160-211, 544, 720-730, 746` | `tsc --noEmit`, `pnpm lint`, `pnpm test` | ran, passed |
| 5.1 (unchecked) | none | manual check on the running board | not done: the box is unchecked. This is the only check for 3 missing scenarios and much of the weak ones |

## Test integrity
none. No existing test was deleted, changed or loosened, and none was skipped. The three test files are new, and no mocks or golden files changed.

## Checks run
The working tree has one modified tracked file, `docs/FACTURACION_ELECTRONICA_DIAN.md`, plus untracked `openspec/changes/dian-direct-einvoice/` and `openspec/changes/tips/`. None of them is frontend code, so they don't affect these results.
- `pnpm -C frontend lint` (from repo root): passed (exit 0; 0 errors, 73 warnings, none in files this change touches)
- `pnpm -C frontend test` (from repo root): passed (544 pass, 0 fail)
- `pnpm -C frontend exec tsc --noEmit` (from repo root): passed (exit 0)
- `node --test lib/kitchen/{clock,boardLayout,offscreen}.test.ts` (from `frontend/`): passed (2, 2 and 7)
- `TZ=UTC` and `TZ=Asia/Tokyo` runs of `lib/kitchen/clock.test.ts` (from `frontend/`): passed
- `scripts/risk-areas.sh origin/main`: no risk areas reported
- Backend: not run, because nothing under `backend/` changed.

## Flow from the code
```
SSE products ──> KitchenCommandView.commands (useMemo, grouped)   KitchenCommandView.tsx:~95-158
   │
   ├─ render grid: <div data-command-id ref=cb> per card           KitchenCommandView.tsx:720-730
   │     ref cb ──> cardElsRef.set/delete(id, el)                  KitchenCommandView.tsx:726-727
   │     <CommandCard> ──> per line: 🕐 formatKitchenClock(created_at)  CommandCard.tsx:403
   │                                  └─> formatTime(.., inBusinessTimeZone(..))  lib/kitchen/clock.ts:3-8
   │
   ├─ useEffect [commandIdsKey]                                   KitchenCommandView.tsx:166-190
   │     new IntersectionObserver(rootMargin -56px bottom)        :171,185
   │     observe every cardElsRef el                              :188
   │     callback ──> setOffscreen: first call starts empty;
   │                  intersecting→delete, else top<0 ? above : below   :173-183
   │
   ├─ offscreenSummary = summarizeOffscreen(                       KitchenCommandView.tsx:192-205
   │        commands ∩ offscreen (board order), now)
   │        └─> skip completed lines; min calculateRemainingMs;
   │            strict < keeps first on tie                        lib/kitchen/offscreen.ts:31-46
   │
   └─ <OffscreenCommandsBar summary onGo=scrollToCommand>          KitchenCommandView.tsx:746
         null → render nothing                                     OffscreenCommandsBar.tsx:12
         else fixed 56px button, getCountdownColor + text          OffscreenCommandsBar.tsx:14-46
         click ──> onGo(target.id) ──> el.scrollIntoView(center)   KitchenCommandView.tsx:208-211
```

Differs from design.md:
- D4 step 1 says to reset the `offscreen` state to empty when the effect starts. The code instead resets it inside the observer's first callback (a `first` flag). When the board goes from some cards to none, no callback fires and stale ids stay in the map. This is harmless because the summary filters by the current `commands`.
- D1/tests: the tests' regexes don't have the `/u` flag the design's Risks section names. `\s` still matches U+202F without it, so this doesn't matter.
- Otherwise D1 through D6 are followed as written: the exact grid string, the 56px root margin, the bar styles and text, the `5rem` bottom padding, and the bar placed before `<style jsx global>`.

## Out of plan
- Files no task covers: none. Every changed file is in the Implementation Map. The uncommitted or untracked files in the working tree (`docs/FACTURACION_ELECTRONICA_DIAN.md`, `openspec/changes/dian-direct-einvoice/`, `openspec/changes/tips/`) are not in the commit.
- Tasks with no code: 5.1 (manual check, unchecked).
- Open questions: design.md has none. The "Workflow follow-up" asks for a spec-readiness run before implementing; nothing in the branch shows whether it was done.
