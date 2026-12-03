# Tasks

Backend commands run from `backend/`, frontend commands from `frontend/`. Acceptance tests need `RUN_ACCEPTANCE_TESTS=true` and an empty `DB_HOST` (`DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/...`), so testcontainers starts the databases.

## 1. Schema, model, aggregate and sync (core)

- [x] 1.1 Write the failing tests first.
  - In `backend/test/acceptance/sync/pull_test.go`, add `TestSync_Pull_CarriesAvailableToAgent`. Seed a cloud product with `available_to_agent = false` (a `cloudDB` `UPDATE products SET available_to_agent = false WHERE id = ?` after `r.seedCloudProducts(p)`), pull, and assert that the edge row has `available_to_agent = false`. Read it with `edgeDB.Raw("SELECT available_to_agent FROM products WHERE id = ?", p.ID)`.
  - Add `TestSync_Pull_MissingAvailableToAgentStoresTrue`. Call `repository.NewSyncReferenceRepository(edgeDB).UpsertProducts` directly with a `dto.ProductSyncPayload` whose `AvailableToAgent` is nil, and assert the stored value is `true`.
  - In `backend/internal/domain/service/product_service_test.go`, add:
    - `TestCreateProduct_AvailableToAgentDefaultsTrue`: nil gives `true`; explicit `false` gives `false`. Assert on the aggregate passed to `productRepo.Create`, through `mock.MatchedBy` on `ToDTO().AvailableToAgent`.
    - `TestUpdateProduct_AvailableToAgentNilKeepsValue`: a stored `false` plus a nil field gives an aggregate passed to `productRepo.Update` with `false`.
    - `TestUpdateProduct_AvailableToAgentSet`: a stored `true` plus `false` gives `false`.

  Verify: `go test ./internal/domain/service -run 'TestCreateProduct_AvailableToAgent|TestUpdateProduct_AvailableToAgent'` fails to compile on the missing `AvailableToAgent` field.
- [x] 1.2 Add the twin migrations exactly as in design.md §1 (D1, D2):
  - `backend/internal/platform/postgres/migrations/cloud/000102_add_product_available_to_agent.up.sql` and `.down.sql`
  - `backend/internal/platform/postgres/migrations/edge/000088_add_product_available_to_agent.up.sql` and `.down.sql`

  First run `ls backend/internal/platform/postgres/migrations/cloud backend/internal/platform/postgres/migrations/edge`, and use the next free number in each folder if 000102 or 000088 is taken.

  Verify: `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/migration -run 'TestEdgeCloudSharedSchemaParity|TestEdgeTrim_DownRestoresTheSharedSchema'` passes.
- [x] 1.3 Add the DTO fields in `backend/internal/domain/dto/product.go` (`Product.AvailableToAgent`, `Product.HasOptionSlots`, `CreateProductRequest.AvailableToAgent`, `UpdateProductRequest.AvailableToAgent`, `ListProductsRequest.OnlyAvailableToAgent`) and `backend/internal/domain/dto/sync.go` (`ProductSyncPayload.AvailableToAgent *bool`), with the tags from design.md §1. Then add the aggregate field and its four mappings in `backend/internal/domain/aggregate/product/product.go` per D3.

  Verify: `go test ./internal/domain/service -run 'TestCreateProduct_AvailableToAgent|TestUpdateProduct_AvailableToAgent'` passes.
- [x] 1.4 In `backend/internal/platform/postgres/repository/product_repository.go`, add `productModel.AvailableToAgent` with no `default` tag (D4), map it in `newProductModel` and `toDTO`, and add it to `Update`'s `updateData`. In `backend/internal/platform/postgres/repository/sync_reference_repository.go`, set it in the cloud read mapping (line 51) and in `UpsertProducts` (nil means `true`, plus the column added to `AssignmentColumns`) per D5.

  Verify: `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/sync -run 'TestSync_Pull_CarriesAvailableToAgent|TestSync_Pull_MissingAvailableToAgentStoresTrue|TestSync_Pull_ReplicatesNewProduct'` passes.
- [x] 1.5 Run the section checks.

  Verify: `go build ./... && make lint && go test ./... 2>&1 | tail -40` shows no failures. Lint exit 2 means findings; fix them.

## 2. Product reads by role and `has_option_slots`

- [x] 2.1 Write the failing tests first.
  - In `backend/internal/domain/service/product_service_test.go`, add:
    - `TestListProducts_AgentOnlyFiltersHidden`: an agent-only user (`RoleIDs: []int{permissions.RoleAgent}`) makes `FindAll` receive `OnlyAvailableToAgent: true`.
    - `TestListProducts_StaffSeesAll`: a manager makes `FindAll` receive `false`.
    - `TestListProducts_AgentAndManagerSeesAll`: roles `{RoleAgent, RoleManager}` give `false`.
    - `TestListProducts_SetsHasOptionSlots`: `FindIDsWithOptionSlots` returns `{"plate": true}`, so `plate` reads `true` and `soda` reads `false`.
    - `TestGetProductByID_AgentHiddenIsNotFound`: `errors.Is(err, domainError.ErrProductNotFound)`.
    - `TestGetProductByID_ManagerSeesHidden`.
  - In `backend/internal/domain/service/plate_option_slot_service_test.go`, add `TestPlateOptionSlotService_Get_AgentHiddenIsNotFound` and `TestPlateOptionSlotService_Get_ManagerSeesHidden`.
  - Update the existing call sites in `product_service_test.go` (`TestListProducts_*` at line 635, `TestGetProductByID_*` at line 716) and in `backend/internal/platform/handler/plate_option_slot_handler_test.go` to the new signatures. In `slotRouter`, add a test middleware that sets `c.Set("user_id", "manager-1")` and `c.Set("role_ids", []int{permissions.RoleManager})` before the handler.
  - Create `backend/test/acceptance/ordering/agent_menu_test.go`, using the existing harness (`newCloud`, `newRestaurant`, `withKey`), with:
    - `TestAgentMenu_ListOmitsHiddenProducts`: seed a second product, hide it with `cloudDB.Exec("UPDATE products SET available_to_agent = false WHERE id = ?", id)`, then confirm the agent key's `GET /api/products` lacks it and the manager's has it.
    - `TestAgentMenu_HiddenProductIs404ForAgent`: `GET /api/products/:id` and `/option-slots` with the agent key give `404`; with the manager key, `GET /api/products/:id` gives `200`.
    - `TestAgentMenu_AgentCannotUpdateFlag`: the agent key's `PUT /api/products/:id` gives `403`.
    - `TestAgentMenu_OtherOrganizationProductIs404`: the agent key of restaurant A asking for restaurant B's product id gives `404`.
    - `TestAgentMenu_ListReportsHasOptionSlots`: a composite with a slot inserted through `repository.NewPlateOptionSlotRepository(cloudDB).ReplaceForCompositeProduct` under `tenant.WithOrg` reads `has_option_slots: true`; the seeded sellable reads `false`.

  Verify: `go test ./internal/domain/service -run 'TestListProducts_|TestGetProductByID_|TestPlateOptionSlotService_Get_'` fails to compile on the missing `user` parameter.
- [x] 2.2 Add `FindIDsWithOptionSlots` to `backend/internal/domain/ports/product_repository.go`, run `make generate-mocks`, and implement it in `backend/internal/platform/postgres/repository/product_repository.go` through `postgres.TenantDB` (D7). Add the `OnlyAvailableToAgent` predicate to `FindAll`.

  Verify: `go build ./...` succeeds and `git status internal/domain/ports/mocks` shows `mock_ProductRepository.go` regenerated.
- [x] 2.3 Change `ProductService.ListProducts` and `GetProductByID` in `backend/internal/domain/service/product_service.go` and `PlateOptionSlotService.Get` in `backend/internal/domain/service/plate_option_slot_service.go` per D6/D7. Pass `user` from `currentUser(c)` in `backend/internal/platform/handler/product_handler.go` (`ListProductsHandler`, `GetProductByIDHandler`) and `backend/internal/platform/handler/plate_option_slot_handler.go` (`GetHandler`).

  Verify: `go test ./internal/domain/service -run 'TestListProducts_|TestGetProductByID_|TestPlateOptionSlotService_Get_' && go test ./internal/platform/handler -run TestPlateOptionSlotHandler_Get` passes.
- [x] 2.4 Run the acceptance tests for this section.

  Verify: `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/ordering -run TestAgentMenu_` passes all five tests.
- [x] 2.5 Run the section checks.

  Verify: `go build ./... && make lint && go test ./... 2>&1 | tail -40` shows no failures.

## 3. Agent order refusal

- [x] 3.1 Write the failing tests first.
  - In `backend/internal/domain/service/order_service_agent_test.go`, add:
    - `TestOrderService_CreateOrder_AgentRefusedHiddenProduct`: `FindByIDs` returns a product with `AvailableToAgent: false`, so `errors.Is(err, orderError.ErrProductNotAvailableToAgent)` holds and the open-bill repository `Create` is never called. Copy the setup of `TestOrderService_CreateOrder_AgentTakesOnlyTakeawayAndDelivery`.
    - `TestOrderService_CreateOrder_StaffMayOrderHiddenProduct`.
    - `TestOrderService_UpdateOrder_AgentRefusedHiddenProduct`: the agent's own unpaid takeaway order gets the same error, and no update is written. Copy the setup of `TestOrderService_UpdateOrder_AgentRefusedOnOrdersItDidNotCreate`.
  - In `backend/internal/platform/handler/order_handler_test.go`, add `TestOrderHandler_Create_ProductNotAvailableToAgent422`: a service error `orderError.ErrProductNotAvailableToAgent` gives `422` with body code `PRODUCT_NOT_AVAILABLE_TO_AGENT`.
  - In `backend/test/acceptance/ordering/agent_menu_test.go`, add:
    - `TestAgentMenu_AgentOrderWithHiddenProductRefused`: the agent key with `takeaway()` and a hidden product gives `422` with code `PRODUCT_NOT_AVAILABLE_TO_AGENT`, and `SELECT count(*) FROM open_bills WHERE organization_id = ?` is unchanged.
    - `TestAgentMenu_AgentUpdateToHiddenProductRefused`: create with the visible product, then `PUT /api/orders/:id` with the hidden one gives `422`, and the order still has the visible product's line.
    - `TestAgentMenu_ManagerOrdersHiddenProduct`: the manager key with `dineIn()` and the hidden product gives `201`.

  Verify: `go test ./internal/domain/service -run AgentRefusedHiddenProduct` fails to compile on the missing `ErrProductNotAvailableToAgent`.
- [x] 3.2 Add `ErrProductNotAvailableToAgent` to `backend/internal/domain/error/order_error.go`, and add the checks in `CreateOrder` and `UpdateOrder` in `backend/internal/domain/service/order_service.go` per D8.

  Verify: `go test ./internal/domain/service -run 'AgentRefusedHiddenProduct|StaffMayOrderHiddenProduct'` passes.
- [x] 3.3 Add the case to `respondAgentScopeError` in `backend/internal/platform/handler/order_handler.go` with the exact status, message and code from D8.

  Verify: `go test ./internal/platform/handler -run TestOrderHandler_Create_ProductNotAvailableToAgent422` passes.
- [x] 3.4 Run the acceptance tests for this section.

  Verify: `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/ordering` passes, including the existing `TestOrdering_*` tests.
- [x] 3.5 Run the section checks.

  Verify: `go build ./... && make lint && go test ./... 2>&1 | tail -40` shows no failures.

## 4. MCP customer tools (parallel-safe with §5)

- [x] 4.1 Write the failing tests first in `backend/internal/platform/mcpserver/tools_customer_test.go`.
  - Change `TestListMenu_OnlySellableWithOptionsFlag` (line 463). Set `HasOptionSlots` on the fake products (`plate`: true, `simple-plate`: false, `soda`: nil), and replace the last assertion with `assert.Empty(t, backend.requestsTo(http.MethodGet, "/api/products/plate/option-slots"))`, plus a check that exactly one `GET /api/products` request was made. The spec scenario "One backend call builds the menu" requires this change.
  - Add `TestCreateDeliveryOrder_ProductNotOffered`: the fake `POST /api/orders` answers `422 {"code":"PRODUCT_NOT_AVAILABLE_TO_AGENT"}` through `backend.override`. The tool result is an error whose text contains `not offered for takeaway or delivery` and `list_menu`, and does not contain `outside delivery zone`.
  - Add `TestUpdateMyOrder_ProductNotOffered`: the same check for `PUT /api/orders/{id}`.

  Verify: `go test ./internal/platform/mcpserver -run 'TestListMenu_OnlySellableWithOptionsFlag|ProductNotOffered'` fails on those assertions.
- [x] 4.2 In `backend/internal/platform/mcpserver/tools_customer.go`:
  - Remove the composites/errgroup block from `listMenu` and set `HasSideDishOptions` from `p.HasOptionSlots` (D7).
  - Add `errProductNotOffered` and `refusalCode`, check the code first in `createRefusal`, and handle the 422 in `update_my_order` (D8).

  Verify: `go test ./internal/platform/mcpserver` passes.
- [x] 4.3 Run the section checks.

  Verify: `make lint && go test ./internal/platform/mcpserver/... 2>&1 | tail -20` shows no failures.

## 5. Frontend product form (parallel-safe with §4)

- [x] 5.1 Write the failing tests first in `frontend/lib/products/agentAvailability.test.ts` (node:test, same style as `frontend/lib/products/sku.test.ts`):
  - `showAgentAvailability(true, "full")` is `false` (edge).
  - `showAgentAvailability(false, "starter")` is `false`.
  - `showAgentAvailability(false, "full")` is `true`.
  - `showAgentAvailability(false, null)` is `true`.
  - `initialAgentAvailability(null)` is `true`; `initialAgentAvailability({available_to_agent: false})` is `false`.
  - `withAgentAvailability({name: "x"}, false, false)` has no `available_to_agent` key.
  - `withAgentAvailability({name: "x"}, true, false).available_to_agent === false`.

  Verify: `pnpm test` fails on the missing module `agentAvailability`.
- [x] 5.2 Create `frontend/lib/products/agentAvailability.ts` with the three functions from design.md §5. `showAgentAvailability` returns `!isEdge && featureVisible("agents", plan, false)`.

  Verify: `pnpm test` passes.
- [x] 5.3 Update `frontend/types/product.ts` and `frontend/lib/api/transform.ts` per design.md §5.

  Verify: `pnpm exec tsc --noEmit` passes.
- [x] 5.4 In `frontend/components/products/ProductForm.tsx`, add the `showAgentAvailability` prop, the `availableToAgent` state from `initialAgentAvailability(product)`, and the checkbox labelled "Disponible para el agente (domicilios y para llevar)" (rendered only when the prop is true, styled like the responsibility checkbox). Wrap `submitData` with `withAgentAvailability(submitData, showAgentAvailability, availableToAgent)`. In `frontend/components/products/ProductsPageClient.tsx`, pass `showAgentAvailability={showAgentAvailability(isEdge, organization?.plan)}`.

  Verify: `pnpm lint && pnpm exec tsc --noEmit && pnpm test` passes.
- [x] 5.5 Check the UI by hand with the run skill against a local cloud backend. Open Productos, edit a product, untick the checkbox and save, then reopen it: the box is unchecked and `GET /api/products/:id` shows `"available_to_agent": false`.

  Verify: a screenshot of the reopened form with the box unchecked.

## 6. Docs

- [x] 6.1 Update the docs per design.md §6:
  - `backend/docs/api/products.md`: the request/response fields, `has_option_slots`, and a new "The agent role" section.
  - `backend/docs/api/orders.md`: the `PRODUCT_NOT_AVAILABLE_TO_AGENT` bullet under "### The agent role" (line 28), and the 422 on create/update.
  - `backend/docs/mcp-server.md`: the `list_menu` row (line 166).
  - `backend/docs/examples/curl-examples.md`: a `PUT /api/products/:id` with `"available_to_agent": false`.

  Verify: `grep -n "available_to_agent\|PRODUCT_NOT_AVAILABLE_TO_AGENT\|has_option_slots" backend/docs/api/products.md backend/docs/api/orders.md backend/docs/mcp-server.md backend/docs/examples/curl-examples.md` shows each file.

## 7. Security review

- [x] 7.1 Run the security-audit skill in guidance mode (a focused review, not the full audit) over `git diff main...HEAD`, checking it against design.md "## Security". Check in particular that `FindIDsWithOptionSlots` goes through `postgres.TenantDB`, that no handler reads `OnlyAvailableToAgent` from the request, and that hidden and missing products return identical 404 bodies. Fix confirmed findings, and record any needs-validation item in design.md.

  Verify: the review's findings list is empty or every finding is fixed, and `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/ordering ./test/acceptance/sync` passes.

## Workflow follow-up

- Run the spec-readiness skill on this change before `/openspec-apply-change`.
- After implementing: `/pr-verify`, then `/pr-description`.
