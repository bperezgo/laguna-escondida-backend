# Verification: agent-menu-visibility

Commit `50522ab` · base `origin/main` · 2026-12-02

## Verdict
Ready for human review: the agent-facing controls (filtered reads, identical 404s, order refusal, MCP wording) are proven end to end, but a staff-side persistence path and one edge-box regression risk are covered only by mocks or not at all. Scenarios 15 proven, 8 weak, 1 missing. Tasks 25/25 checked, 0 false claims (8 unverified). Checks: all green.

## Read these yourself
1. `backend/internal/domain/service/product_service.go:177-233`: `ListProducts` now always runs `FindIDsWithOptionSlots` against `plate_option_slots`. That table comes from `edge/000076`, not from the shared migrations (≤71). On an edge box whose trim was blocked (left at v71, which design D5 treats as a supported state), `GET /api/products` would now fail with 500 where it used to work. D5 guarded the sync upsert for this case but not this read. No test lists products on an untrimmed box. I did not reproduce this; check whether such boxes still exist.
2. `backend/internal/platform/postgres/repository/product_repository.go:44,150-190`: D4 (no GORM `default` tag, so a `false` is really written) and the `available_to_agent` entry in `Update`'s map. No test saves the flag through `POST`/`PUT /api/products` and reads it back from the database. The service tests mock the repository, and the acceptance tests hide products with raw `UPDATE` SQL.
3. `backend/internal/platform/postgres/repository/sync_reference_repository.go:20-45,290-325,450-458`: the new `schemaProbe` refactor (it also rewrites the suppliers check) and the conditional `Omit` / conflict columns. Its effect on the untrimmed box is covered by `TestEdgePull_AppliesOnTrimmedAndUntrimmedBoxes` (passed).
4. `backend/internal/domain/service/order_service.go:271,783`: the refusal sits after `FindByIDs` and before anything is written. On an untrimmed edge every product reads `AvailableToAgent=false` (there is no column there), so an agent-only caller on such a box would be refused for everything. That is harmless only if agent users can't act on the edge. That fits `TestEdgeRoutes_IgnoreTheAdminAPIKey`, but I did not confirm it.
5. `frontend/components/products/ProductForm.tsx:72,142,286,596-620`: how the checkbox and its submit wiring are hooked up. Only the pure helpers are tested, and the manual UI check (5.5) left no screenshot.

## Scenarios → tests
| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| customer-agent-access: Ingredients are hidden | proven | `backend/internal/platform/mcpserver/tools_customer_test.go:463` TestListMenu_OnlySellableWithOptionsFlag | `assert.NotContains(t, byID, "tomato", "an ingredient is never on the menu")` |
| customer-agent-access: Products not sold by the agent are hidden | weak | `backend/test/acceptance/ordering/agent_menu_test.go:36` TestAgentMenu_ListOmitsHiddenProducts | The backend list is proven (`assert.NotContains(t, agentList, hidden)`), but no test calls `list_menu` itself with a hidden product. The MCP fake backend never filters. |
| customer-agent-access: One backend call builds the menu | proven | `tools_customer_test.go:463` TestListMenu_OnlySellableWithOptionsFlag | `assert.Equal(t, 1, productReads, ...)`; `assert.Len(t, backend.recorded(), 1, "and nothing else")`; `assert.True(t, byID["plate"].HasSideDishOptions)`; `assert.False(t, byID["simple-plate"].HasSideDishOptions)` |
| customer-agent-access: The tilapia's options | proven | `backend/internal/platform/mcpserver/tools_customer_slots_test.go:48` TestGetSideDishOptions_TheTilapiasSlots | `assert.JSONEq(t, `{"slots":[{"name":"Arroz",...}]}`, text, "no quantities")` (existing test, unchanged) |
| customer-agent-access: A drink has nothing to choose | proven | `tools_customer_test.go:552` TestGetSideDishOptions_NothingToChoose | `assert.JSONEq(t, `{"slots":[]}`, text)` (existing test, unchanged) |
| customer-agent-access: The agent's product list omits hidden products | proven | `agent_menu_test.go:36` TestAgentMenu_ListOmitsHiddenProducts | `assert.Contains(t, agentList, r.productID)`; `assert.NotContains(t, agentList, hidden)` |
| customer-agent-access: A hidden product reads as not found for the agent | proven | `agent_menu_test.go:52` TestAgentMenu_HiddenProductIs404ForAgent | `assert.Equal(t, http.StatusNotFound, resp.status, path)`; `assert.JSONEq(t, string(missing.body), string(resp.body), "hidden reads exactly like missing")` for both `/:id` and `/:id/option-slots` |
| customer-agent-access: Staff still see hidden products | proven | `agent_menu_test.go:36` TestAgentMenu_ListOmitsHiddenProducts | `require.Contains(t, managerList, hidden)`; `assert.False(t, managerList[hidden].AvailableToAgent)`; `assert.True(t, managerList[r.productID].AvailableToAgent)` |
| customer-agent-access: Another organization's product | weak | `agent_menu_test.go:85` TestAgentMenu_OtherOrganizationProductIs404 | Only `assert.Equal(t, http.StatusNotFound, resp.status, ...)`. The body (`Product not found`) is not checked. |
| customer-agent-access: The list says which products have option slots | proven | `agent_menu_test.go:95` TestAgentMenu_ListReportsHasOptionSlots; `backend/internal/domain/service/product_service_test.go:341` TestListProducts_SetsHasOptionSlots | `assert.True(t, *list[plate].HasOptionSlots)`; `assert.False(t, *list[r.productID].HasOptionSlots)`. The test uses one slot (not two), the slotless product is a SELLABLE (not a second composite), and there is no soft-deleted slot case for "live". |
| customer-agent-access: The agent orders a hidden product | proven | `agent_menu_test.go:135` TestAgentMenu_AgentOrderWithHiddenProductRefused | `assert.Equal(t, http.StatusUnprocessableEntity, ...)`; `assert.Equal(t, "PRODUCT_NOT_AVAILABLE_TO_AGENT", errorCode(t, resp))`; `assert.Equal(t, before, countOrders(t, r.orgID), "no order was written")` |
| customer-agent-access: The agent changes an order to include a hidden product | proven | `agent_menu_test.go:149` TestAgentMenu_AgentUpdateToHiddenProductRefused | 422 + code; `assert.Equal(t, []string{r.productID}, lines, "the order keeps its previous lines")` |
| customer-agent-access: Staff can still order a hidden product | proven | `agent_menu_test.go:171` TestAgentMenu_ManagerOrdersHiddenProduct | `assert.Equal(t, http.StatusCreated, resp.status, ...)` with `dineIn()` |
| customer-agent-access: The tool explains the refusal | proven | `tools_customer_test.go:526` TestCreateDeliveryOrder_ProductNotOffered (+ `:542` TestUpdateMyOrder_ProductNotOffered) | `require.True(t, isErr)`; `assert.Contains(t, text, "not offered for takeaway or delivery")`; `assert.Contains(t, text, "list_menu")`; `assert.NotContains(t, text, "outside delivery zone")` |
| product-agent-availability: Existing products stay on the agent's menu | missing | none | No test runs the migration over pre-existing product rows. Acceptance seeds products through `UpsertProducts` (nil → `true` in code), not through the column default. The evidence is the SQL itself: `DEFAULT true` in `cloud/000102_...up.sql:5`. |
| product-agent-availability: A new product defaults to available | weak | `product_service_test.go:220` TestCreateProduct_AvailableToAgentDefaultsTrue | `mock.MatchedBy(... p.ToDTO().AvailableToAgent == tc.want)`; `assert.Equal(t, tc.want, result.AvailableToAgent)`. The repository is mocked, so "reads with" is never checked against the database. |
| product-agent-availability: A product created hidden | weak | same test, case `explicit false hides it` | Same as above. D4 (GORM silently dropping `false`) is exactly the risk, and no DB-backed test exercises it. |
| product-agent-availability: Switching a product off | weak | `product_service_test.go:272` TestUpdateProduct_AvailableToAgentSet | `assert.False(t, result.AvailableToAgent)`. The repository `Update` map is not exercised. |
| product-agent-availability: An update without the field keeps the value | weak | `product_service_test.go:250` TestUpdateProduct_AvailableToAgentNilKeepsValue | `assert.False(t, result.AvailableToAgent)`. Same: the repository is mocked. |
| product-agent-availability: The agent cannot change the flag | proven | `agent_menu_test.go:69` TestAgentMenu_AgentCannotUpdateFlag | `assert.Equal(t, http.StatusForbidden, ...)`; DB read `assert.True(t, available)` |
| product-agent-availability: Editing in the cloud | weak | `frontend/lib/products/agentAvailability.test.ts` (helpers only) | `initialAgentAvailability({available_to_agent:false}) === false`; `withAgentAvailability({name:"x"}, true, false).available_to_agent === false`. Neither the form rendering nor the stored round trip is tested. Manual check 5.5 has no screenshot. |
| product-agent-availability: No checkbox on the edge | weak | `agentAvailability.test.ts` | `showAgentAvailability(true, "full") === false`; `"available_to_agent" in withAgentAvailability(..., false, false) === false`. The ProductForm wiring is untested. |
| product-agent-availability: A hidden product reaches the edge hidden | proven | `backend/test/acceptance/sync/pull_test.go:220` TestSync_Pull_CarriesAvailableToAgent | `assert.False(t, available, "the edge stores the cloud's flag")` (read from `edgeDB`) |
| product-agent-availability: An older cloud's payload | proven | `pull_test.go:232` TestSync_Pull_MissingAvailableToAgentStoresTrue | `assert.True(t, available, "a payload without the flag is stored as available")` |

## Task claims
| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | tests in `pull_test.go:220-243`, `product_service_test.go:220-293` | the red-phase compile failure | unverified: red state can't be reproduced at HEAD; the named tests exist and pass |
| 1.2 | `migrations/cloud/000102_add_product_available_to_agent.*.sql`, `migrations/edge/000088_*.sql` | parity + trim-down acceptance | ran, passed (TestEdgeCloudSharedSchemaParity, TestEdgeTrim_DownRestoresTheSharedSchema) |
| 1.3 | `dto/product.go:49-51,68,87,100`; `dto/sync.go:129`; `aggregate/product/product.go:30,139,203,277,340` | `go test ./internal/domain/service -run 'TestCreateProduct_AvailableToAgent\|TestUpdateProduct_AvailableToAgent'` | ran, passed (as part of the package run) |
| 1.4 | `product_repository.go:44,167,192,287`; `sync_reference_repository.go:70,89,297,306` | sync acceptance tests | ran, passed |
| 1.5 | — | build + lint + test | ran, passed (tests on changed packages, not `./...`) |
| 2.1 | `product_service_test.go:295-401`, `plate_option_slot_service_test.go:118-145`, `agent_menu_test.go` | red-phase compile failure | unverified: red state can't be reproduced at HEAD; tests exist and pass |
| 2.2 | `ports/product_repository.go:30`; `product_repository.go:230,247`; `mocks/mock_ProductRepository.go` | `go build ./...` + regenerated mock | ran, passed; the mock diff adds `FindIDsWithOptionSlots` |
| 2.3 | `product_service.go:177,197,213`; `plate_option_slot_service.go:32-39`; `product_handler.go:131,162`; `plate_option_slot_handler.go:24` | service + handler tests | ran, passed |
| 2.4 | — | `TestAgentMenu_` acceptance (five tests) | ran, passed |
| 2.5 | — | build + lint + test | ran, passed |
| 3.1 | `order_service_agent_test.go:182-236`, `order_handler_test.go:186`, `agent_menu_test.go:116-180` | red-phase compile failure | unverified: red state can't be reproduced at HEAD |
| 3.2 | `order_error.go:31`; `order_service.go:271,744,783` | `-run 'AgentRefusedHiddenProduct\|StaffMayOrderHiddenProduct'` | ran, passed |
| 3.3 | `order_handler.go:553-554` | `TestOrderHandler_Create_ProductNotAvailableToAgent422` | ran, passed |
| 3.4 | — | `./test/acceptance/ordering` | ran, passed |
| 3.5 | — | build + lint + test | ran, passed |
| 4.1 | `tools_customer_test.go:463-550` | fails on assertions first | unverified: red state can't be reproduced at HEAD |
| 4.2 | `tools_customer.go:227,583,594-608,803-804` | `go test ./internal/platform/mcpserver` | ran, passed |
| 4.3 | — | lint + mcpserver tests | ran, passed |
| 5.1 | `frontend/lib/products/agentAvailability.test.ts` | `pnpm test` fails on the missing module | unverified: red state can't be reproduced at HEAD |
| 5.2 | `frontend/lib/products/agentAvailability.ts` | `pnpm test` | ran, passed (552/552) |
| 5.3 | `frontend/types/product.ts:58-60,79,97`; `frontend/lib/api/transform.ts:24` | `pnpm exec tsc --noEmit` | ran, passed |
| 5.4 | `ProductForm.tsx:28,39,72,142,286,596`; `ProductsPageClient.tsx:26,247` | lint + tsc + test | ran, passed (lint: 0 errors, 73 warnings) |
| 5.5 | — | screenshot of the reopened form, box unchecked | unverified: no screenshot found. A leftover `cloud.log` in the scratchpad shows `PUT /api/products/{id}` 200 then `GET /api/products/{id}` 200, but it records no response bodies |
| 6.1 | `backend/docs/api/products.md`, `orders.md`, `mcp-server.md`, `examples/curl-examples.md` | grep shows each file | ran, passed (14 / 3 / 2 / 2 matches) |
| 7.1 | — | security review findings empty or fixed; acceptance ordering + sync pass | unverified: no review output was recorded. The acceptance part ran and passed. I checked its three named points myself: `FindIDsWithOptionSlots` goes through `postgres.TenantDB` (`product_repository.go:252`); `OnlyAvailableToAgent` is `json:"-"` and the handler builds the filter with `ProductTypes` only; identical 404 bodies are asserted by `agent_menu_test.go` (JSONEq against a missing id) |

## Test integrity
- `backend/internal/platform/mcpserver/tools_customer_test.go:500`: removed `assert.Empty(..."/api/products/soda", "only composites are asked for options")`, replaced by a stronger "no option-slot request, exactly one recorded request". Justified by the spec scenario "One backend call builds the menu" and design §4.
- `backend/internal/platform/mcpserver/tools_customer_slots_test.go:36-37`: `TestListMenu_FlagsPlatesWithSlots` no longer seeds `backend.slots[tilapia]`; the flag now comes from `HasOptionSlots` on the product. Justified by D7.
- `backend/internal/domain/service/order_service_test.go:82`: the shared fixture `createTestProduct` now sets `AvailableToAgent: true`. This is needed so existing agent-order tests aren't refused by the zero value. Justified by D1 (default true).
- `product_service_test.go:161,172` and others: existing `TestListProducts_*` tests gain a new `FindIDsWithOptionSlots(ctx, mock.Anything)` expectation. This is a new call, not a widened existing matcher. Justified by D7.
- Signature-only updates (`managerUser()` / `dto.UserDomain` added) in `product_service_test.go`, `plate_option_slot_service_test.go`, `test/acceptance/composite/plate_option_slots_test.go:151`, plus a manager-role middleware in `plate_option_slot_handler_test.go:38`. Justified by D6.
- No deleted tests, no new `t.Skip`/`.skip`/`.only`, no golden files. The one acceptance skip (`TestSubscriptionCharges_AManagerCannotManageBilling`) predates this diff.

## Checks run
- `go -C backend build ./...` (from repo root): passed
- `go -C backend test -count=1 ./internal/domain/... ./internal/platform/handler/... ./internal/platform/mcpserver/... ./internal/platform/postgres/...`: passed
- `make -C backend lint`: passed (0 issues; tenant-scope check ok)
- `make -C backend test-acceptance DB_HOST=`: passed (all 11 packages ok, including migration, ordering and sync)
- `pnpm -C frontend lint`: passed (0 errors, 73 warnings)
- `pnpm -C frontend test`: passed (552/552)
- `pnpm -C frontend exec tsc --noEmit`: passed
- Results are from committed `HEAD`. The only uncommitted tracked change is `docs/FACTURACION_ELECTRONICA_DIAN.md`, which no check reads.

## Flow from the code
```
list_menu (agent, lgk_ key)
MCP listMenu ──GET /api/products?product_type=SELLABLE,COMPOSITE,BOTH──▶ ListProductsHandler   (tools_customer.go:205 → product_handler.go:130)
  ListProductsHandler ──currentUser(c)──▶ user{RoleIDs}                                          (product_handler.go:131, order_handler.go:531)
  ──▶ ProductService.ListProducts(filter, user)                                                   (product_handler.go:139)
      filter.OnlyAvailableToAgent = IsAgentOnly(user.RoleIDs)                                     (product_service.go:178)
      ──▶ ProductRepository.FindAll: WHERE available_to_agent = true (if set)                     (product_repository.go:230)
      ──▶ attachResponsibilities                                                                  (product_service.go:~183)
      ──▶ attachHasOptionSlots ──▶ FindIDsWithOptionSlots (TenantDB, plate_option_slots)          (product_service.go:188,217 → product_repository.go:247)
  ◀── products[] with available_to_agent, has_option_slots
MCP: skip INGREDIENT, HasSideDishOptions = *p.HasOptionSlots                                      (tools_customer.go:216-227)

create_delivery_order / update_my_order
MCP ──POST|PUT /api/orders──▶ OrderService.CreateOrder / UpdateOrder
  agent := IsAgentOnly(user.RoleIDs)                                                              (order_service.go:217)
  FindByIDs → len check → if agent && anyHiddenFromAgent → ErrProductNotAvailableToAgent          (order_service.go:263-273 / 775-785)
  ◀── respondAgentScopeError: 422 {"code":"PRODUCT_NOT_AVAILABLE_TO_AGENT"}                        (order_handler.go:553)
MCP createRefusal: refusalCode == PRODUCT_NOT_AVAILABLE_TO_AGENT → errProductNotOffered            (tools_customer.go:583)
MCP update_my_order: 422 + code → toolError(errProductNotOffered)                                  (tools_customer.go:801-804)

sync pull (cloud → edge)
FindChangedProducts: AvailableToAgent=&copy                                                       (sync_reference_repository.go:70,89)
UpsertProducts: nil→true; probe column; add to conflict cols or Omit                              (sync_reference_repository.go:297,306-318,450)
```

Differs from design.md:
- D5 hardens the untrimmed (v71) edge box for the sync upsert only. The new `FindIDsWithOptionSlots` in `ListProducts` (D7) queries `plate_option_slots`, which is not in the shared schema, so `GET /api/products` on such a box likely now fails. design.md does not discuss this.
- The spec says "Edge boxes SHALL NOT use the flag". The order refusal (`order_service.go:271,783`) is shared code and runs on the edge too, gated only by `IsAgentOnly`. It is a no-op unless an agent-only user can call the edge.
- D5's `schemaProbe` also refactors the existing suppliers check (`sync_reference_repository.go:20-45,438-445`). design.md mentions the mechanism, but not that the suppliers code is rewritten.
- `TestListProducts_OptionSlotLookupFails` (`product_service_test.go:361`) is extra, not in the task list. Harmless.
- Otherwise D1–D9 are followed as written (migration numbers 000102/000088 were free; the error messages and codes match D8 verbatim).

## Out of plan
- Files no task covers: none beyond the `schemaProbe` refactor of the suppliers check inside a file 1.4 already names.
- Tasks with no code: 5.5 (manual UI check, no screenshot) and 7.1 (security review, no recorded output).
- Open questions in design.md: none ("Needs validation: none"). New question from this verification: are there edge boxes still at schema v71 (trim blocked)? If so, item 1 under "Read these yourself" is a production 500 on the POS product list.

## After verification (2026-12-02)

What the author changed in response to the report above (the sections above still describe `50522ab`):

- **"Read these yourself" 1 — fixed.** Reproduced first: on an edge box at schema v71, `FindIDsWithOptionSlots` failed with `relation "plate_option_slots" does not exist` (the table comes from `edge/000076`). It now checks once per process that the table exists (the same `schemaProbe` as the sync upsert) and reports no slots when it doesn't. New test `TestEdgeProducts_ListOnTrimmedAndUntrimmedBoxes` (`backend/test/acceptance/migration/edge_products_test.go`) runs on a v71 box and an up-to-date box; it failed before the fix and passes after. design.md D7 records the decision.
- **"Read these yourself" 2 — covered.** New `TestAgentMenu_FlagPersistsThroughCreateAndUpdate` (`backend/test/acceptance/ordering/agent_menu_test.go`) goes through the real `POST`/`PUT /api/products` and reads the stored column: `false` on create is stored as `false` (D4), an update without the field keeps it, `true` switches it back, and a create without the field stores `true`. This also covers the weak "A new product defaults to available", "A product created hidden", "Switching a product off" and "An update without the field keeps the value" scenarios.
- **"Read these yourself" 4 — mostly settled.** `lgk_` keys are accepted only by the cloud (`JWTService.AcceptAPIKeys` is called only in `backend/internal/bootstrap/cloud.go:307`), so the agent's normal path never reaches an edge box. Not ruled out: an agent service user signing in on the box with email and password. Impact would be limited to that user's orders on the box.
- **Task 5.5 evidence.** Ran against a throwaway local cloud (this branch) and frontend on a `full`-plan organization: the checkbox shows checked, unticking and saving stores it, `GET /api/products/:id` returns `"available_to_agent": false` without `has_option_slots`, and after a reload the reopened form shows it unchecked. Screenshot kept outside the repo.
- **Task 7.1 evidence.** Focused review against design.md "## Security": tenant scoping of the new query, the filter decided only by role, identical 404 bodies, refusal before writes, no cloud path that re-enables a hidden product through the nil-means-true upsert (only the edge pull calls `UpsertProducts`). No findings.

Checks after these changes: backend lint 0 issues, `go test ./...` passes, the full acceptance suite (11 packages) passes.
