# Proposal

## Why

Customers on WhatsApp ask what a dish looks like, and the agent can only describe it in words. Waiters on the desktop order screen pick products from text-only cards. Products have no photo anywhere: no field, no storage, no way to upload one.

## What Changes

- A product can have **one photo**. Staff upload it from the product form in the cloud, or through a new admin MCP tool, `upload_product_photo`, which reads a file on the MCP host. Staff can also remove it.
- The backend accepts only JPEG or PNG up to 5 MB, checked by the file's real bytes. It stores the original as uploaded plus two resized JPEG copies in the existing S3 bucket, `display` (for WhatsApp) and `thumb` (for screens), under a key named by the photo's content hash, `photo_key`. The original stays in the cloud and is never served. It is kept so new sizes can be made later without asking staff to upload again.
- `GET /api/products/:id/photo` redirects to a short-lived signed URL of the thumbnail on the cloud. On the edge box it serves the thumbnail from the box's disk.
- The customer MCP tool `list_menu` gains `has_photo`. A new customer tool, `get_product_photos`, returns a short-lived signed https URL of the `display` copy for one product. The WhatsApp agent sends it to the customer. The model never looks at the image.
- Edge boxes receive `photo_key` with the product sync pull. A separate loop on the box downloads each missing thumbnail from the cloud with the box's node key, keeps it on disk, and deletes thumbnails no live product uses. Photos show without internet once downloaded.
- The waiter's desktop order screen (the left menu panel of the create and edit order forms) shows the photo on each product card. Phones stay text-only.

Out of scope:
- More than one photo per product.
- AI-generated photos, and importing from the marketing video library.
- Printing photos.
- Serving or syncing the original, and making extra sizes from it.
- The `whatsapp-agent` change in the marketing-app repo that sends the URL with WhatsApp `SendImage`. It is a separate PR there. Until it ships, the new tool is simply unused.

## Capabilities

### New Capabilities
- `product-photos`: a product's single photo. Covers upload and its limits, the stored copies, removal, how the cloud and the edge box serve it, how it reaches edge boxes, and where the order screen shows it.

### Modified Capabilities
- `customer-agent-access`: `list_menu` reports `has_photo`; the customer toolset gains `get_product_photos`, which returns a signed URL of the photo of a product the agent may sell.

## Impact

- **API:**
  - New `POST /api/products/:id/photo` (multipart) and `DELETE /api/products/:id/photo`, cloud only.
  - New `GET /api/products/:id/photo` on cloud and edge, and `GET /api/products/:id/photo-url`, cloud only.
  - New `GET /api/sync/product-photos/:photo_key` for edge boxes.
  - `GET /api/products` and `GET /api/products/:id` gain `photo_key` (null when there is no photo).
  - Non-breaking.
- **Sync:** `ProductSyncPayload` gains an optional `photo_key`. Older boxes ignore it. Needs an `edge/v*` release, not a `min_cloud` bump.
- **Other repo:** `whatsapp-agent` in marketing-app, which sends the URL, ships as a separate PR.
- **Trust boundary:** yes. It touches:
  - file uploads (image decoding of untrusted bytes);
  - a new edge↔cloud sync endpoint authenticated by node key;
  - tenant scoping of photo reads;
  - signed URLs handed to an external fetcher (Meta);
  - two MCP tools, one customer-facing.
- **Touches:**
  - Migrations: `backend/internal/platform/postgres/migrations/cloud/` and `backend/internal/platform/postgres/migrations/edge/`.
  - DTOs: `backend/internal/domain/dto/product.go`, `backend/internal/domain/dto/sync.go`.
  - Product aggregate, service and repository: `backend/internal/domain/aggregate/product/product.go`, `backend/internal/domain/service/product_service.go`, `backend/internal/platform/postgres/repository/product_repository.go`, `backend/internal/platform/postgres/repository/sync_reference_repository.go`.
  - New photo code:
    - service: `backend/internal/domain/service/product_photo_service.go`
    - image package: `backend/internal/platform/productphoto/`
    - handler: `backend/internal/platform/handler/product_photo_handler.go`
    - edge loop: `backend/internal/platform/cron/edge_photo_scheduler.go`
  - Wiring: `backend/internal/bootstrap/` (routes and dependency injection), `backend/internal/platform/config/edge.go`.
  - MCP server: `backend/internal/platform/mcpserver/tools_customer.go`, `backend/internal/platform/mcpserver/tools_products.go`, `backend/internal/platform/mcpserver/server.go`.
  - Backend docs: `backend/docs/api/products.md`, `backend/docs/api/sync.md`, `backend/docs/mcp-server.md`.
  - Frontend: `frontend/types/product.ts`, `frontend/lib/api/transform.ts`, `frontend/components/products/ProductForm.tsx`, `frontend/components/orders/orderTakingParts.tsx`, `frontend/components/orders/CreateOrderForm.tsx`, `frontend/components/orders/EditOrderForm.tsx`, and new Next route handlers under `frontend/app/api/products/`.
  - Edge: `edge/` env defaults for the photo directory.
- **Depends on:** `agent-menu-visibility` and `encargado-follow-ups` must be archived first. Both are merged but not archived. This change's `customer-agent-access` delta modifies two requirements they also modify: "The agent can list what is for sale" (from the first) and "The MCP server can run a customer-only toolset" (from the second). The delta is written against their versions. Migration numbers are taken at implementation time.
