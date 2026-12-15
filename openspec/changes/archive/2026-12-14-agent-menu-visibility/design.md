# Design

## Context

See proposal.md for the motivation. Here is the current state that shapes the approach:

- `list_menu` (`backend/internal/platform/mcpserver/tools_customer.go:205`) calls `GET /api/products?product_type=SELLABLE,COMPOSITE,BOTH` and then `GET /api/products/:id/option-slots` once per composite, 8 at a time.
- `products` has no secondary index. `ProductRepository.FindAll` filters by `organization_id` (through `postgres.TenantDB`) and `deleted_at IS NULL`.
- The agent is a role, not a toolset flag: `permissions.IsAgentOnly(roleIDs)` (`backend/internal/domain/permissions/role_permissions.go:168`) already keeps agent orders to takeaway/delivery (`order_service.go:217`) and to orders the agent created (`ensureAgentMayChange`, `order_service.go:1924`).
- `shared/` migrations are frozen at v71 (`migrations/embed.go`). A column on a table both binaries keep needs twin migrations in `cloud/` and `edge/`, and `TestEdgeCloudSharedSchemaParity` compares columns, defaults and indexes.
- Products reach edge boxes through `ProductSyncPayload` (`dto/sync.go:111`) and `SyncReferenceRepository.UpsertProducts`. Acceptance harnesses seed products through that same upsert.
- `PUT /api/products/:id` is a full replace (`dto.UpdateProductRequest`). The staff MCP tools and the catalog import also call it.

## Goals / Non-Goals

**Goals:**
- Filter the agent's products in the backend, keyed on the caller's role, so the MCP server cannot be asked for more.
- Make `list_menu` a single backend call.
- Change nothing for staff callers that don't send the new field.

**Non-Goals:**
- Hiding products from the POS or any other non-agent reader.
- Filtering `GET /api/products/categories`, `GET /api/products/:id/ingredients` or `GET /api/product-responsibilities/:id` for the agent. The flag is menu curation, not secrecy. A hidden product is not confidential, and these endpoints are not used by any customer tool.
- Caching the menu in the MCP server.
- Hiding option-slot *choices* whose product is hidden. A slot choice inside a visible plate stays orderable as part of that plate.

## Decisions

### D1. Column `available_to_agent BOOLEAN NOT NULL DEFAULT true`, twin migrations

`ADD COLUMN` with a constant default only changes metadata on Postgres 11+ (no table rewrite). `NOT NULL` avoids a third state. The default is `true`, so deploying changes no agent's menu; staff curate by switching products off.

The same SQL goes in the next free `cloud/` and `edge/` migration numbers. When this was planned, those were `cloud/000102` and `edge/000088`. Take whatever is free when implementing, since `tips` and `dian-direct-einvoice` may add cloud migrations first. Parity needs the column and the index to be identical in both.

*Alternative:* cloud-only column. Rejected: products are shared by both binaries, so the parity test would fail, and the sync upsert writes into the edge's products table.

### D2. Index `idx_products_org_live ON products (organization_id) WHERE deleted_at IS NULL`

Every product read filters on both of these columns. A boolean index would be low-selectivity, and the planner would not use it. The agent predicate is applied to the few rows this index returns.

Use a plain `CREATE INDEX IF NOT EXISTS`, not `CONCURRENTLY`. The table is small (hundreds of rows per organization), so the write lock lasts milliseconds. No migration in this repo uses `CONCURRENTLY`, and golang-migrate's postgres driver can run it only as the sole statement of a file. That would mean a separate migration pair in each binary just for the index.

### D3. Update uses `*bool`; create uses `*bool` defaulting to `true`

`UpdateProductRequest.AvailableToAgent *bool`: nil keeps the stored value. This mirrors `PreparationResponsibility` ("absent = leave as-is"), so older clients and MCP staff tools that omit the field can't switch a product off. `CreateProductRequest.AvailableToAgent *bool`: nil means `true`. Bulk create and the catalog import build `CreateProductRequest` without the field, so they create available products and need no change.

### D4. The GORM model field has no `default` tag

`productModel.AvailableToAgent bool` is tagged `gorm:"not null;column:available_to_agent"` with no `default:true`. GORM leaves a zero value out of an INSERT when the field has a default tag, so `false` would be stored as `true`. Without the tag, GORM writes `false` explicitly.

### D5. `ProductSyncPayload.AvailableToAgent *bool` with `omitempty`; nil means `true` on upsert

The cloud always sets it. `UpsertProducts` writes `true` when it is nil and adds `available_to_agent` to the conflict update columns. Nil covers a cloud older than the edge, and also the acceptance harnesses that seed products through `UpsertProducts` without the field (`test/acceptance/ordering/harness_test.go:234`). With a plain `bool`, every seeded product would be hidden and the existing agent-order acceptance tests would break.

A box whose trim was blocked stays at schema version 71 (`UpEdge`) and never runs `edge/000088`, so its `products` table has no `available_to_agent`. `UpsertProducts` checks once per process whether the column exists (a `schemaProbe`, the same mechanism as the existing suppliers-table check) and, when it is absent, leaves the column out of the insert and the conflict update. Without this the whole pull transaction fails on such a box, and products, users and suppliers stop syncing (`TestEdgePull_AppliesOnTrimmedAndUntrimmedBoxes`). Product reads there use `SELECT *` and see the field as `false`, which is harmless because the edge never reads it.

### D6. The role decides the filter in the service layer

The handlers pass `dto.UserDomain` (from the existing `currentUser(c)`, `order_handler.go:531`, same package) to the services. The rule stays in the domain:

- `ProductService.ListProducts(ctx, filter, user)`: when `permissions.IsAgentOnly(user.RoleIDs)`, it sets `filter.OnlyAvailableToAgent = true` and ignores any value the handler put there. The handler never reads it from the query string.
- `ProductService.GetProductByID(ctx, id, user)` and `PlateOptionSlotService.Get(ctx, id, user)`: when the caller is agent-only and the product has `AvailableToAgent == false`, they return `domainError.ErrProductNotFound`. The handlers already map that to `404 {"error": "Product not found"}`.

*Alternative:* filter in the MCP server. Rejected: a leaked `lgk_` key or a prompt-injected agent could call the REST API, and the backend is the barrier the spec relies on.

### D7. `has_option_slots` on list responses only

`dto.Product.HasOptionSlots *bool` (`json:"has_option_slots,omitempty"`) is set by `ListProducts` for every listed product, from one query: `ProductRepository.FindIDsWithOptionSlots(ctx, ids) (map[string]bool, error)`. That query is `SELECT DISTINCT composite_product_id FROM plate_option_slots WHERE composite_product_id IN ? AND deleted_at IS NULL`, tenant-scoped, and a product absent from the map is `false`. `GetProductByID` leaves it nil, so a single read omits the field. It lives on `ProductRepository` and not on `PlateOptionSlotRepository`, so `ProductService`'s constructor and DI wiring stay unchanged. A box whose trim was blocked stays at schema version 71 and has no `plate_option_slots` table (`edge/000076`), so the query first checks once per process that the table exists (the same `schemaProbe` as D5) and reports every product without slots when it doesn't. Without this, `GET /api/products` answers 500 on such a box (`TestEdgeProducts_ListOnTrimmedAndUntrimmedBoxes`).

`list_menu` sets `HasSideDishOptions` from `p.HasOptionSlots != nil && *p.HasOptionSlots` and drops its errgroup loop. The constant `slotLookupWorkers` stays, because `lineChoices` (`tools_customer.go:388`) still uses it.

### D8. Order refusal: `422 PRODUCT_NOT_AVAILABLE_TO_AGENT`

New error `orderError.ErrProductNotAvailableToAgent = errors.New("the agent cannot sell a product that is not available to it")` in `backend/internal/domain/error/order_error.go`, next to the other agent errors.

- `CreateOrder` checks it right after the `len(products) != len(uniqueProductIDs)` check (`order_service.go:269`), using the existing `agent` variable. The check sits after the duplicate-identifier check and before anything is written.
- `UpdateOrder` checks it at the same point (`order_service.go:774`), with `permissions.IsAgentOnly(user.RoleIDs)`.
- The rule: any product in `products` with `!p.AvailableToAgent` returns the error.

`respondAgentScopeError` (`order_handler.go:547`) gains a case:

```
422 {"error": "A product in the order is not offered for takeaway or delivery", "code": "PRODUCT_NOT_AVAILABLE_TO_AGENT"}
```

It is 422 and not 403 because the caller may create orders; this order's content is what's refused.

MCP: a new `errProductNotOffered = errors.New("a product in the order is not offered for takeaway or delivery; no order was created or changed. Call list_menu and offer the customer something from it")`.

- `createRefusal` checks the code first, before `PAYMENT_LINKS_NOT_CONFIGURED`, because its fallback for an unknown 422 is "outside delivery zone".
- `update_my_order` checks for an `*APIError` with status 422 and that code after its `c.Put` (`tools_customer.go:804`) and returns `toolError(errProductNotOffered)`. Every other error keeps `backendFailure`.
- The code is read by a new helper, `refusalCode(apiErr *APIError) string`, which unmarshals `{"code"}` and returns `""` on failure.

### D9. Frontend: checkbox only in the cloud and on plans with agents

`ProductForm` gets a prop `showAgentAvailability: boolean`. `ProductsPageClient` passes `!isEdge && featureVisible("agents", organization?.plan, false)`. `featureVisible` returns `true` on the edge, so `isEdge` must be checked separately. `organization` comes from `usePermissions()`, which already returns it on other pages. A new state, `availableToAgent`, starts at `product ? product.available_to_agent !== false : true`. `handleSubmit` adds `available_to_agent` only when `showAgentAvailability` is true. The label is "Disponible para el agente (domicilios y para llevar)", styled like the responsibility checkbox at `ProductForm.tsx:486`. `transformProduct` maps `available_to_agent: product.available_to_agent ?? true`.

## Implementation Map

### §1 Schema, model, aggregate, sync

- **New** `backend/internal/platform/postgres/migrations/cloud/000102_add_product_available_to_agent.up.sql` and `.down.sql` (copy the header style of `cloud/000100_add_marketing_contact_id.up.sql`):
  ```sql
  ALTER TABLE products ADD COLUMN available_to_agent boolean NOT NULL DEFAULT true;
  CREATE INDEX IF NOT EXISTS idx_products_org_live ON products (organization_id) WHERE deleted_at IS NULL;
  ```
  down:
  ```sql
  DROP INDEX IF EXISTS idx_products_org_live;
  ALTER TABLE products DROP COLUMN IF EXISTS available_to_agent;
  ```
- **New** `backend/internal/platform/postgres/migrations/edge/000088_add_product_available_to_agent.up.sql` and `.down.sql`: the same SQL (copy the header of `edge/000087_add_marketing_contact_id.up.sql`), with the comment `-- Kept for schema parity with the cloud: the edge stores the flag and never reads it.`
- `backend/internal/domain/dto/product.go`:
  - `Product` (line 29): add `AvailableToAgent bool `json:"available_to_agent"`` and `HasOptionSlots *bool `json:"has_option_slots,omitempty"``.
  - `CreateProductRequest` (line 51) and `UpdateProductRequest` (line 67): add `AvailableToAgent *bool `json:"available_to_agent"``.
  - `ListProductsRequest` (line 91): add `OnlyAvailableToAgent bool `json:"-"``.
- `backend/internal/domain/aggregate/product/product.go`:
  - Add field `availableToAgent bool` to `Aggregate` (line 13).
  - `NewAggregateFromDTO` (line 101) copies `dto.AvailableToAgent`.
  - `NewAggregateFromCreateProductRequest` (line 168) sets `req.AvailableToAgent == nil || *req.AvailableToAgent`.
  - `ToDTO` (line 254) sets `AvailableToAgent`.
  - `Update` (line 275) sets it only when `req.AvailableToAgent != nil`.
- `backend/internal/platform/postgres/repository/product_repository.go`:
  - `productModel` (line 24): add `AvailableToAgent bool `gorm:"not null;column:available_to_agent"`` (D4).
  - `newProductModel` (around line 145) and `toDTO` (line 240) map it.
  - `Update`'s `updateData` map (line 174) adds `"available_to_agent": productDTO.AvailableToAgent`.
- `backend/internal/domain/dto/sync.go` `ProductSyncPayload` (line 111): add `AvailableToAgent *bool `json:"available_to_agent,omitempty"``.
- `backend/internal/platform/postgres/repository/sync_reference_repository.go`:
  - The cloud read mapping (line 51) sets `AvailableToAgent: &available`, where `available := m.AvailableToAgent` is a per-iteration copy.
  - `UpsertProducts` (line 247) sets `AvailableToAgent: p.AvailableToAgent == nil || *p.AvailableToAgent` and adds `"available_to_agent"` to `AssignmentColumns` (line 280).

### §2 Product reads by role and `has_option_slots`

- `backend/internal/domain/ports/product_repository.go` (line 10): add `FindIDsWithOptionSlots(ctx context.Context, productIDs []string) (map[string]bool, error)`. Then run `make generate-mocks`.
- `backend/internal/platform/postgres/repository/product_repository.go`:
  - `FindAll` (line 212) adds `query = query.Where("available_to_agent = ?", true)` when `filter.OnlyAvailableToAgent` is set.
  - New `FindIDsWithOptionSlots`: returns an empty map for empty input; otherwise runs `postgres.TenantDB(ctx, r.db).Table("plate_option_slots").Distinct("composite_product_id").Where("composite_product_id IN ? AND deleted_at IS NULL", ids).Pluck(...)`.
- `backend/internal/domain/service/product_service.go`:
  - `ListProducts` (line 175) becomes `ListProducts(ctx context.Context, filter dto.ListProductsRequest, user dto.UserDomain)`. It sets `filter.OnlyAvailableToAgent = permissions.IsAgentOnly(user.RoleIDs)`, then calls `FindIDsWithOptionSlots` with the listed ids and sets `HasOptionSlots` on each product (a pointer to a fresh bool).
  - `GetProductByID` (line 189) becomes `GetProductByID(ctx context.Context, id string, user dto.UserDomain)` and returns `fmt.Errorf("%w: hidden from the agent", domainError.ErrProductNotFound)` for an agent-only caller and a hidden product.
- `backend/internal/domain/service/plate_option_slot_service.go` `Get` (line 32) becomes `Get(ctx context.Context, compositeProductID string, user dto.UserDomain)`, with the same check on the product `FindByID` already loads.
- `backend/internal/platform/handler/product_handler.go` `ListProductsHandler` (line 130) and `GetProductByIDHandler` (line 151): call `currentUser(c)` (returning if `!ok`) and pass `user` in.
- `backend/internal/platform/handler/plate_option_slot_handler.go` `GetHandler` (line 23): same.
- Tests: `backend/internal/domain/service/product_service_test.go`, `backend/internal/domain/service/plate_option_slot_service_test.go`, `backend/internal/platform/handler/plate_option_slot_handler_test.go` (update the `Get` call sites for the new signature).

### §3 Order refusal

- `backend/internal/domain/error/order_error.go` (agent block, line 27): add `ErrProductNotAvailableToAgent`.
- `backend/internal/domain/service/order_service.go`: the `CreateOrder` check after line 269 and the `UpdateOrder` check after line 774, both per D8.
- `backend/internal/platform/handler/order_handler.go` `respondAgentScopeError` (line 547): the new case per D8.
- Tests: `backend/internal/domain/service/order_service_agent_test.go` (copy the setup of `TestOrderService_CreateOrder_AgentTakesOnlyTakeawayAndDelivery`, line 23); `backend/internal/platform/handler/order_handler_test.go`.

### §4 MCP customer tools

- `backend/internal/platform/mcpserver/tools_customer.go`:
  - `listMenu` (line 205) drops the composites/errgroup block.
  - `createRefusal` (line 600) gets the code check first.
  - New `refusalCode` and `errProductNotOffered` next to `createRefusal`.
  - `update_my_order` (line 804) checks the 422.
- `backend/internal/platform/mcpserver/tools_customer_test.go`:
  - `TestListMenu_OnlySellableWithOptionsFlag` (line 463) changes. Its fake backend's `GET /api/products` (line 80) returns `HasOptionSlots`, and the last assertion becomes "no option-slot request". The spec asks for this explicitly.
  - Add new tests next to it.

### §5 Frontend

- `frontend/types/product.ts`:
  - `Product` (line 35): `available_to_agent: boolean;` and `has_option_slots?: boolean;`.
  - `CreateProductRequest` (line 60) and `UpdateProductRequest` (line 77): `available_to_agent?: boolean;`.
- `frontend/lib/api/transform.ts` `transformProduct` (line 7): `available_to_agent: product.available_to_agent ?? true`.
- New `frontend/lib/products/agentAvailability.ts` (copy the shape of `frontend/lib/products/sku.ts`), exporting:
  - `showAgentAvailability(isEdge: boolean, plan: string | null | undefined): boolean`
  - `initialAgentAvailability(product?: { available_to_agent?: boolean } | null): boolean`
  - `withAgentAvailability<T extends object>(data: T, show: boolean, value: boolean): T & { available_to_agent?: boolean }`

  Tests go in `frontend/lib/products/agentAvailability.test.ts`.
- `frontend/components/products/ProductForm.tsx`: the prop (line 18 props, line 31 destructure), state next to `hasResponsibility` (line 60), the checkbox after the responsibility block (around line 480), and `handleSubmit` (line 244) wrapping `submitData` with `withAgentAvailability`.
- `frontend/components/products/ProductsPageClient.tsx`: destructure `organization` from `usePermissions()` (line 25) and pass `showAgentAvailability={showAgentAvailability(isEdge, organization?.plan)}` to `<ProductForm>` (line 240).

### §6 Docs

- `backend/docs/api/products.md`:
  - Add `available_to_agent` to the create/update request tables and the response examples, and `has_option_slots` to the list response.
  - Add a section, "The agent role", stating the filtered list and the 404s.
- `backend/docs/api/orders.md`: in the agent-role section, add `422 PRODUCT_NOT_AVAILABLE_TO_AGENT`.
- `backend/docs/mcp-server.md` line 166 (`list_menu` row): "only products available to the agent; one `GET /api/products` call".
- `backend/docs/examples/curl-examples.md`: an update that sets `available_to_agent: false`.

## Security

Trust boundaries this change alters, considered against DATA-ISOLATION-AND-LIFECYCLE.md (missing tenant/owner enforcement, policy/query disagreement, enumeration oracles) and AI-AND-LLM.md (tool and action abuse by a prompt-injected agent).

| Boundary | Lower-trust principal | Input / action it controls | Control and where enforced | Protected resource | If the control fails |
|---|---|---|---|---|---|
| Agent orders a hidden product | The WhatsApp agent (an `lgk_` key's agent user), steerable by customer messages | Product ids in `POST`/`PUT /api/orders` lines | `ErrProductNotAvailableToAgent` in `OrderService.CreateOrder` and `UpdateOrder`, decided by `permissions.IsAgentOnly` on the authenticated roles | The restaurant's choice of what it sells for takeaway/delivery | A customer orders and pays for something the restaurant won't send: a refund and a bad experience, no data exposure |
| Agent reads hidden products | Same | `GET /api/products`, `/:id`, `/:id/option-slots` | `ProductService.ListProducts` and `GetProductByID`, `PlateOptionSlotService.Get` | Menu curation (not confidential) | The agent offers hidden products. The order refusal above still holds. |
| Flag changes | Staff with `ProductsUpdate` | `available_to_agent` on `PUT /api/products/:id` | The existing `RequirePermission(permissions.ProductsUpdate)` on the cloud route (`routes_cloud.go:261`). The agent role lacks it. | The flag itself | The agent could re-enable products for itself |
| Tenant scoping | Any caller | Product ids from another organization | Unchanged: `postgres.TenantDB` on every new query, including `FindIDsWithOptionSlots` | Other organizations' catalogs | Cross-tenant read. The new query must go through `TenantDB`, which the tests in §2 cover. |
| Edge↔cloud sync | A cloud older or newer than the edge | `available_to_agent` in the pull payload | Nil means `true` in `UpsertProducts` | Edge product rows | The edge stores a wrong flag it never reads. No effect. |

Attack classes considered:

- **Policy/query disagreement:** the endpoints left unfiltered (`/categories`, `/:id/ingredients`, `/product-responsibilities/:id`) are a deliberate non-goal. The flag is not a confidentiality control, and the real control is the order refusal.
- **Enumeration oracle:** a hidden product answers exactly like a missing one (`404 Product not found`), so the agent cannot tell hidden from deleted.
- **Role confusion:** a user with the agent role plus any staff role is not agent-only and sees everything, matching existing `IsAgentOnly` semantics.
- **Prompt injection:** a customer telling the agent to "order product X" by id is refused by the backend, whatever the MCP server sends.

Needs validation: none. Every control is in this repository.

## Risks / Trade-offs

- [Staff forget to curate, so the agent's menu stays as long as today] → The default is deliberately `true`. Token savings come only after curation, which is a product decision the user accepted.
- [An order taken before a product was hidden can't be edited to keep that line] → Accepted: the customer re-orders from the current menu. `update_my_order`'s error tells the agent to call `list_menu`.
- [Two in-flight changes take the same migration number] → The design says to take the next free number at implementation time, and golang-migrate refuses duplicate versions at startup, so a clash is loud.
- [`CREATE INDEX` without `CONCURRENTLY` locks `products` writes briefly] → The table is small, so the lock lasts milliseconds.
- [Signature changes on `ListProducts`, `GetProductByID` and `PlateOptionSlotService.Get` ripple to tests] → The only production callers are the three handlers. The Implementation Map lists the test files.

## Migration Plan

1. Deploy the cloud. The column is added with `true` for every row and the index is created. The agent's menu is unchanged until staff switch products off.
2. Edge boxes pick up `edge/000088` with their next appliance release. Until then, the sync payload's extra field is ignored by the older edge's JSON decoding. No `min_cloud` bump is needed, because the edge never reads the flag.
3. Rollback: run the down migrations (drop the index, then the column). The older binary ignores the field.
