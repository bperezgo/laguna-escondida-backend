# Verification: order-safeguards-kitchen-exceptions

Commit `f0eef5e` · base `origin/main` (`a6786ac`) · 2026-12-27

## Verdict
Ready for human review: the backend exception mark is proven end to end, but most of the order-form, payment and board-layout behavior has no automated test and I did not run the browser checks. Scenarios 16 proven, 16 weak,
12 missing. Tasks 25/25 checked, 0 false claims (7 tasks have browser checks I did not run). Checks: all green.

## Read these yourself
1. `backend/internal/platform/handler/routes.go`: line 19 is the only thing stopping a server from deleting an order, and no test protects it. I removed `RequirePermission(permissions.OrdersDelete)` in a scratch copy and every unit and acceptance test still passed. The line is correct today and this change does not edit it. `TestDeleteOrder_ServerRoleIsForbidden` builds its own route instead of using this one.
2. `frontend/components/orders/EditOrderForm.tsx`: lines 483-535 (dirty state, `leave`, `requestExit`, Esc) and every exit button. No test covers the wiring. The raw diff is mostly re-indentation; use `git diff -w`.
3. `frontend/components/orders/OrdersPageClient.tsx`: line 471 with `handlePayClick` (148). This decides which total is charged, and no test covers it. The comment at 184-185 is now wrong: it says the cloud removes with no PIN, but `frontend/Dockerfile:21` bakes in `1234`, so the cloud asks too.
4. `frontend/components/orders/CreateOrderForm.tsx`: lines 124-162, the same exit wiring for new orders, also untested.
5. `frontend/components/orders/UnsavedChangesModal.tsx`: hand-written Tab cycle (lines 24-40), initial focus, and the unlocked scroll. Untested.
6. `frontend/components/kitchen/KitchenCommandView.tsx`: lines 181-237, measuring and scrolling the row. The pure functions are tested; the effect that feeds them is not.
7. `frontend/components/kitchen/KitchenBoard.module.css`: the arrows' fixed position with no `left`/`right`. Only a browser can show they never cover a card.
8. `frontend/components/kitchen/CommandCard.tsx`: lines 246-460, the two-row line and wrapping chips. Only a browser can confirm the layout.
9. `backend/internal/platform/mcpserver/tools_customer.go`: lines 329-343. The MCP order view copies only slot and choice, so it drops the exception mark. The spec says "every read" carries it. Decide whether this read is exempt.
10. `backend/internal/platform/postgres/migrations/cloud/000107_add_line_choice_is_exception.up.sql` and `backend/internal/platform/postgres/migrations/edge/000091_add_line_choice_is_exception.up.sql`: one `NOT NULL DEFAULT FALSE` column each. Neither number is taken on `origin/main`.
11. `backend/internal/domain/dto/plate_option_slot.go` and `backend/docs/api/orders.md`: the new contract field; code and doc agree.
12. `backend/test/acceptance/sync/plate_option_slots_test.go`: flagged as a sync risk area; it only adds a test.

## Scenarios → tests
| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| plate-option-slots: One swapped side | proven | `backend/internal/domain/service/order_service_slots_test.go:206` MarksExceptions; `order_service_sse_test.go:131` CarriesLineChoices | `assert.Equal(t, tt.marked, exceptionNames(created.Products[0].Choices))` with `{"Papas"}`; `require.Equal(t, choices, captured.Choices)`. Fails when I force the mark to false |
| plate-option-slots: The default sent explicitly | proven | `order_service_slots_test.go:206` MarksExceptions | same assertion with `[]string{}`. Fails when I force the mark to true |
| plate-option-slots: Going back to the default | proven | `order_service_slots_test.go:368` DefaultClearsTheException | `assert.Empty(t, exceptionNames(payload.Products[0].Choices))` and the same on the event |
| plate-option-slots: The menu's default changes later | proven | `backend/test/acceptance/composite/plate_option_slots_test.go:202` KeepTheirExceptionAfterTheDefaultChanges | `assert.Equal(t, choices, withProducts.Products[0].Choices)` after the default moved |
| plate-option-slots: Replicated to the cloud | proven | `backend/test/acceptance/sync/plate_option_slots_test.go:168` LineChoiceExceptionLandsOnCloud | `cloudCount(..., "choice_name = 'Papas' AND is_exception = TRUE ...")` is 1 |
| plate-option-slots: A box that predates the mark | proven | same test | payload `NotContains` `"is_exception"`; `cloudCount(..., "choice_name = 'Canastas' AND is_exception = FALSE ...")` is 1 |
| plate-option-slots: A client tries to set the mark | proven | `backend/internal/platform/handler/order_handler_choices_test.go:76` ChoiceObjects_Returns400 | `assert.Equal(t, http.StatusBadRequest, rec.Code)`; the repository mock allows no calls. With plain string choices the test fails, so the object form causes the 400 |
| order-editing-safeguards: Clicking outside with a new line | weak | `frontend/lib/orders/unsavedChanges.test.ts:46,78` | `needsExitWarning("close", true)` is true and the copy is exact; nothing checks that the editor stays open |
| order-editing-safeguards: Keeping the changes | missing | none | |
| order-editing-safeguards: Discarding the changes | missing | none | |
| order-editing-safeguards: Nothing changed | weak | `unsavedChanges.test.ts:46` | only `needsExitWarning("close", false)` is false |
| order-editing-safeguards: Changes already saved | missing | none | the new baseline after a save (`EditOrderForm.tsx:423`) is untested |
| order-editing-safeguards: A change that was undone | weak | `unsavedChanges.test.ts:30` | the signature matches again; closing is not checked |
| order-editing-safeguards: Paying with an unsaved line | weak | `unsavedChanges.test.ts:46,78` | rule and copy only; "payment does not open" is not checked |
| order-editing-safeguards: Paying without changes | weak | `unsavedChanges.test.ts:46` | only `needsExitWarning("pay", false)` is false |
| order-editing-safeguards: Removing with unsaved changes | weak | `unsavedChanges.test.ts:46` | asserts `needsExitWarning("remove", true)` is false, but no component calls it with `"remove"`; the button skips the rule |
| order-editing-safeguards: Paying right after adding a product | missing | none | |
| order-editing-safeguards: Paying without the unsaved changes | missing | none | |
| order-editing-safeguards: The saved order cannot be loaded | missing | none | |
| order-editing-safeguards: A started order | weak | `unsavedChanges.test.ts:66,78` | `newOrderHasChanges(...)` is true and the copy is exact; the form staying open is not checked |
| order-editing-safeguards: An untouched form | weak | `unsavedChanges.test.ts:59` | false for each order type; switching type in the form and closing is not checked |
| order-editing-safeguards: Removing with the manager PIN | weak | `frontend/lib/orders/actionPin.test.ts:6` | only the constant equals `"4444"`; the prompt and removal are not exercised |
| order-editing-safeguards: Removing with the everyday PIN | weak | `actionPin.test.ts:16` | only that the constants differ; no refusal is checked |
| order-editing-safeguards: Paying keeps its PIN | weak | `actionPin.test.ts:11` | only the constant equals `"1234"` |
| order-editing-safeguards: A server without permission | weak | `backend/internal/platform/handler/order_delete_permission_test.go:17` | 403 and `ran` is false, but on a copy of the route with a stub handler; it passes even when the real route has no permission check |
| kitchen-board: One swap among defaults | proven | `frontend/lib/kitchen/exceptionStyle.test.ts:5,21` | `deepEqual` on `var(--color-exception)` and on the neutral style; applied at `CommandCard.tsx:443` (read, not tested) |
| kitchen-board: A plate as configured | proven | `exceptionStyle.test.ts:21` | `deepEqual(choiceChip({... is_exception: false}), neutral)` |
| kitchen-board: A line without marks | proven | `exceptionStyle.test.ts:25` | `deepEqual(choiceChip({ slot_name: "Acompañante" }), neutral)` |
| kitchen-board: A note on an urgent line | proven | `exceptionStyle.test.ts:29` | `NOTE_STYLE.color` is `var(--color-exception-text)`, no `--color-warning`; the style is constant whatever the urgency |
| kitchen-board: No note | missing | none | code: `CommandCard.tsx:424` |
| kitchen-board: A long choice name | missing | none | CSS only |
| kitchen-board: More orders than fit | weak | `frontend/lib/kitchen/boardScroll.test.ts:15` | right side is `["5", "6"]`; the single row and its order are not checked |
| kitchen-board: An order taller than the screen | missing | none | |
| kitchen-board: A new order arrives while scrolled | missing | none | |
| kitchen-board: An overdue order to the left | weak | `frontend/lib/kitchen/offscreen.test.ts:43` | `remainingMs` is `-120000`; the overdue color and the text `-2:00` are not checked |
| kitchen-board: Tapping the right arrow | proven | `boardScroll.test.ts:32` | `nextScrollLeft(view(0, 1300), cards(6), "right")` is `1260`, the fourth card's left edge |
| kitchen-board: Completed lines do not count | proven | `offscreen.test.ts:48` | `remainingMs` equals that of the 5-minute pending line |
| kitchen-board: A long single-word name | missing | none | CSS only |
| kitchen-board: A long name on the narrowest card | missing | none | CSS only |
| kitchen-board: A 2560px-wide screen | weak | `frontend/lib/kitchen/boardLayout.test.ts:5` | compares the CSS string; no width is measured |
| kitchen-board: A narrow screen | weak | `boardLayout.test.ts:9` | only that the string contains `100%` |
| kitchen-board: Four cards fit, two do not | proven | `boardScroll.test.ts:15`; `offscreen.test.ts:25` | `{ left: [], right: ["5", "6"] }`; `summary?.count` is 2 |
| kitchen-board: All cards visible | proven | `boardScroll.test.ts:11`; `offscreen.test.ts:21` | both sides empty; the summary of no cards is `null`, for which the arrow renders nothing |
| kitchen-board: Scrolled down past older cards | proven | `boardScroll.test.ts:19` | `{ left: ["1", "2"], right: [] }` |

## Task claims
Steps that say a test "fails first" cannot be replayed: tests and code are in the same commits. I checked only that those tests exist and pass now.

| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | `frontend/lib/orders/actionPin.test.ts:1` | tests fail first | tests pass now; failing first unverified |
| 1.2 | `frontend/lib/orders/actionPin.ts:5` | the four tests pass | ran, passed |
| 1.3 | `frontend/components/ui/PinConfirmModal.tsx:72`; `OrdersPageClient.tsx:490`; `PaymentModal.tsx:690` | `tsc`; grep prints nothing | ran, passed |
| 1.4 | `order_delete_permission_test.go:17` | `go test -run TestDeleteOrder_ServerRoleIsForbidden` | ran, passed; does not cover the real route |
| 2.1 | `frontend/lib/orders/unsavedChanges.test.ts:1` | tests fail first | tests pass now; failing first unverified |
| 2.2 | `frontend/lib/orders/unsavedChanges.ts:12` | tests pass; `tsc` | ran, passed |
| 2.3 | `frontend/components/ui/Modal.tsx:30`; `UnsavedChangesModal.tsx:14` | `tsc` | ran, passed |
| 2.4 | `EditOrderForm.tsx:486-535` | browser, 1280px and 375px | unverified: browser check not run; wiring read, all exits go through `requestExit` |
| 2.5 | `CreateOrderForm.tsx:124-162` | browser | unverified: browser check not run |
| 2.6 | `OrdersPageClient.tsx:471` | browser, including stopped backend | unverified: browser check not run; the code refetches and sets an error on failure |
| 3.1 | `order_service_slots_test.go:206,368`; `order_service_sse_test.go:139`; `order_handler_choices_test.go:76` | vet fails first; the 400 test passes | 400 test ran, passed; failing first unverified |
| 3.2 | `composite/plate_option_slots_test.go:202`; `sync/plate_option_slots_test.go:168` | vet fails first | tests pass now; failing first unverified |
| 3.3 | `line_choice_exception_migration_test.go:16`; migrations 107 and 91 | migration and schema-parity tests | ran, passed |
| 3.4 | `plate_option_slot.go:74`; `order_service.go:664`; `open_bill_repository.go:318,349,375` | service, handler, composite and sync tests | ran, passed |
| 3.5 | `backend/docs/api/orders.md:756,768` | grep prints both places | ran, passed |
| 4.1 | `frontend/lib/kitchen/exceptionStyle.test.ts:1` | tests fail first | tests pass now; failing first unverified |
| 4.2 | `globals.css:50,153`; `exceptionStyle.ts:1` | tests pass; grep count is 6 | ran, passed |
| 4.3 | `CommandCard.tsx:425,443`; `commandItem.ts:33`; `order.ts:73` | `tsc`; browser | `tsc` ran, passed; browser part unverified: not run |
| 5.1 | `boardScroll.test.ts`; `boardLayout.test.ts`; `offscreen.test.ts` | tests fail first | tests pass now; failing first unverified |
| 5.2 | `boardScroll.ts:23,35`; `boardLayout.ts:1`; `offscreen.ts` | kitchen tests pass | ran, passed |
| 5.3 | `CommandCard.tsx:246-423` | browser, 1440px | unverified: browser check not run |
| 5.4 | `BoardSideArrow.tsx`; `KitchenBoard.module.css`; `KitchenCommandView.tsx:181-237,740-783` | `tsc`; grep prints nothing; browser, 1920px and 375px | `tsc` and grep ran, passed; browser part unverified: not run |
| 6.1 | none (checks) | lint, tests, `tsc`, build | ran, passed; 13 lint warnings in touched files, the same as on `origin/main` |
| 6.2 | none (checks) | browser with PINs on | unverified: browser check not run |
| 7.1 | `design.md` "Security" | design.md records the result | ran, passed: it says there were none. The audit itself leaves no other evidence |

## Test integrity
- `frontend/lib/kitchen/boardLayout.test.ts:5`: expected value changed from the 380px grid string to the 400px card width; second test renamed — justified by D11 and task 5.1
- `frontend/lib/kitchen/offscreen.test.ts:35`: "scrolled down past older cards" renamed and its `direction === "above"` assertion removed; the helper lost its `direction` argument — justified by design §5; the side is now covered in `boardScroll.test.ts`
- `backend/internal/domain/service/order_service_sse_test.go:139`: `IsException: true` added to the input, so the existing equality check covers more — justified by task 3.1
- `backend/internal/domain/service/order_service_slots_test.go:329`: `IsException: true` added to the `takenWithPatacon` helper — justified by task 3.1
- No deleted tests, new skips, widened matchers or regenerated golden files.

## Checks run
Tracked changes outside this branch: only `docs/FACTURACION_ELECTRONICA_DIAN.md` is modified, which no check reads.

- `go -C backend build ./...` (from the repo root): passed
- `make -C backend lint` (from the repo root): passed, 0 issues
- `go -C backend test -count=1 ./internal/domain/... ./internal/platform/handler/... ./internal/platform/postgres/...` (from the repo root): passed
- `make -C backend test` (from the repo root): passed, 4543 tests, 377 skipped (cached results allowed; without `RUN_ACCEPTANCE_TESTS` the acceptance tests skip)
- `make -C backend test-acceptance DB_HOST=` (from the repo root): passed, 12 packages; one skip in `subscription_charges_test.go`, a file this branch does not touch
- `pnpm -C frontend lint` (from the repo root): passed, 0 errors, 71 warnings
- `pnpm -C frontend test` (from the repo root): passed, 649 tests
- `pnpm -C frontend exec tsc --noEmit` (from the repo root): passed
- `NEXT_PUBLIC_ORDER_ACTION_PIN=1234 pnpm -C frontend build` (from the repo root): passed
- `openspec validate order-safeguards-kitchen-exceptions --strict` (from the repo root): passed
- Mutations in a scratch copy of the backend: forcing the mark to false or true was caught; removing the permission from the real delete route was **not caught** by `./internal/...` or `./test/acceptance/...`

## Flow from the code
```
Order form        order_handler.go      order_service.go           open_bill_repository.go    Kitchen board
    |                    |                     |                             |                       |
    |-- POST /orders --->| bind :34            |                             |                       |
    |   choices: [ids]   |-- CreateOrder :55 ->| :212                        |                       |
    |                    |                     |-- resolveLineSelections     |                       |
    |                    |                     |     :321 -> :604            |                       |
    |                    |                     |-- resolveChoices :629       |                       |
    |                    |                     |     IsException = !IsDefault :664-667               |
    |                    |                     |-- SetChoices :340 --------->| replaceLineChoices    |
    |                    |                     |                             |   :329 (is_exception) |
    |                    |                     |-- sync payload :709 --> cloud applier               |
    |                    |                     |     open_bill_sync_applier.go:147                   |
    |                    |                     |-- created event, dto/order_event.go:34              |
    |                    |                     |-- HandleOrderCreatedSSE :1654                       |
    |                    |                     |-- NotifyArea :1760 -------------------------------->|
    |                    |                     |                   chip color, CommandCard.tsx:443   |
    |                    |                     |                                                     |
    |  (update: PUT, handler :154 -> UpdateOrder :792 -> :864 -> same resolveChoices;               |
    |   sideDishesChanged :1649 compares the mark too -> NotifyArea :1935)                          |

Editor exit
  overlay / back / Esc / Pagar -> requestExit  EditOrderForm.tsx:496
      unsaved changes -> UnsavedChangesModal   :526 -> "salir" -> leave :488
      none            -> leave                 :488
  leave("pay") -> onClose, then handlePayClick OrdersPageClient.tsx:471 -> :148
      -> getOpenBillById -> setPaymentBill, or setError on failure
  Eliminar -> onClose, then handleRemoveClick -> PIN 4444  OrdersPageClient.tsx:486-490
```

Differs from design.md:
- D13 says there is an arrow whenever the row can scroll that way. If the only cut-off cards on a side are fully completed (the 3-second "✓ Lista" flash), `summarizeOffscreen` returns `null` and there is no arrow (`frontend/lib/kitchen/offscreen.ts:28`). This is brief, and the spec only counts pending cards.
- Nothing else found in D1-D12 when reading the code. The visual results of D8 and D10-D12 were not checked in a browser.

## Out of plan
- Files no task covers: none.
- Tasks with no code: 6.1, 6.2 and 7.1, which are checks.
- Open questions in design.md: none.
- Spec gap no task covers: the MCP order view drops the exception mark (`backend/internal/platform/mcpserver/tools_customer.go:340`).
- Stale comment left behind: `frontend/components/orders/OrdersPageClient.tsx:184-185`.
