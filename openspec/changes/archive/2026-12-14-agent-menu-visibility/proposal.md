# Proposal

## Why

The WhatsApp agent's `list_menu` returns every sellable product, including dishes the restaurant does not sell for takeaway or delivery. That wastes LLM tokens, and the agent may offer a product the restaurant won't send. Building the menu also costs 1 + N backend calls, one per composite, just to learn which plates have option slots.

## What Changes

- Products get an `available_to_agent` flag, `true` by default, so nothing changes on deploy. Staff switch it off for products the agent must not sell.
- The cloud product form shows a checkbox for the flag. It is hidden on the edge box and when the organization's plan has no agents.
- A caller acting only as the agent (an `lgk_` key's agent user) sees just the products available to it: on the product list, on single-product reads and on option slots. A hidden product reads as not found.
- The backend refuses an agent order (create or update) that has a hidden product, with `422 PRODUCT_NOT_AVAILABLE_TO_AGENT`. The MCP tools pass that refusal on to the agent in plain words instead of the current fallback ("outside delivery zone").
- The product list response says whether each product has option slots (`has_option_slots`). `list_menu` uses it, so building the menu is a single backend call.
- Staff, the POS and admin screens keep seeing every product, unchanged.
- The flag travels to edge boxes with the products sync pull. Edge boxes store it and never use it.
- A new index on `products (organization_id) WHERE deleted_at IS NULL`.

Out of scope: an in-memory menu cache in the MCP server; hiding products from the POS; a toggle in the product list.

## Capabilities

### New Capabilities
- `product-agent-availability`: the per-product flag that decides whether the customer-facing agent may sell a product. Covers its default, how staff change it, where it shows in the UI, and how it travels to edge boxes.

### Modified Capabilities
- `customer-agent-access`: `list_menu` returns only products available to the agent and needs no per-product option lookups; the agent role's product reads are filtered; agent orders with a hidden product are refused and the refusal reaches the agent.

## Impact

- **API:** `GET /api/products` and `GET /api/products/:id` gain `available_to_agent` and `has_option_slots` (the second only on the list). `POST`/`PUT /api/products` accept an optional `available_to_agent` (bulk create and the catalog import always create products available). When the caller is agent-only, `GET /api/products`, `GET /api/products/:id` and `GET /api/products/:id/option-slots` hide unavailable products. `POST`/`PUT /api/orders` can answer `422 PRODUCT_NOT_AVAILABLE_TO_AGENT`. Non-breaking for staff callers: omitting the field on update leaves it unchanged.
- **Sync:** `ProductSyncPayload` gains an optional `available_to_agent`; a missing value means `true`.
- **Trust boundary:** yes. This adds role-based filtering for the agent role (a tenant's `lgk_` API key), changes the order-creation checks for that role and the MCP customer tools, and touches edge↔cloud sync.
- **Touches:** `backend/internal/platform/postgres/migrations/cloud/`, `backend/internal/platform/postgres/migrations/edge/`, `backend/internal/domain/dto/product.go`, `backend/internal/domain/dto/sync.go`, `backend/internal/domain/aggregate/product/product.go`, `backend/internal/domain/ports/product_repository.go`, `backend/internal/domain/service/product_service.go`, `backend/internal/domain/service/plate_option_slot_service.go`, `backend/internal/domain/service/order_service.go`, `backend/internal/domain/error/order_error.go`, `backend/internal/platform/postgres/repository/product_repository.go`, `backend/internal/platform/postgres/repository/sync_reference_repository.go`, `backend/internal/platform/handler/product_handler.go`, `backend/internal/platform/handler/plate_option_slot_handler.go`, `backend/internal/platform/handler/order_handler.go`, `backend/internal/platform/mcpserver/tools_customer.go`, `backend/docs/api/products.md`, `backend/docs/api/orders.md`, `backend/docs/mcp-server.md`, `frontend/types/product.ts`, `frontend/lib/api/transform.ts`, `frontend/components/products/ProductForm.tsx`, `frontend/components/products/ProductsPageClient.tsx`
- **Depends on:** none. Migration numbers are taken at implementation time, because other changes in flight (`tips`, `dian-direct-einvoice`) may also add cloud migrations.
