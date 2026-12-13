# Design

## Context

See proposal.md for the motivation. The current state that shapes the approach:

- **Storage.** The cloud has `ports.StorageClient` (`backend/internal/domain/ports/storage_client.go:8`), backed by S3 or MinIO. It is built only in `CloudBoot` (`backend/internal/bootstrap/boot.go:27-31`), so `infra.Storage` is nil on the edge.
  - Document uploads use keys like `{orgID}/expenses/...` (`expense_service.go:264`) and are read through `GetPublicURL` (a CloudFront-signed URL with a one-week TTL, or an unsigned URL).
- **Products.**
  - `ProductService` and `ProductHandler` are built in `backend/internal/bootstrap/core.go:160,228` and shared by both binaries. Reads are shared routes (`routes_shared.go:52-57`); writes are cloud-only (`routes_cloud.go:259-262`).
  - `ProductService.GetProductByID(ctx, id, user)` (`product_service.go:197`) already hides products from an agent-only caller (`hiddenFromCaller`, :213).
  - `UpdateProduct` (:77) returns `newProduct.ToDTO()` from the aggregate, so any field the aggregate drops is missing from the PUT response.
- **Sync.**
  - The edge pulls products through `ProductSyncPayload` (`dto/sync.go:111`), read by `FindChangedProducts` (`sync_reference_repository.go:57`, cursor `updated_at`) and written by `UpsertProducts` (:268).
  - A box whose trim was blocked lacks newer product columns. `UpsertProducts` guards those with a `schemaProbe` (:450).
  - Cloud sync routes use `nodeAuth, edgeVersion` (`routes_cloud.go:109-118`). `NodeAuthMiddleware` puts the node's organization in the context (`middleware.go:125`), so `postgres.TenantDB` scopes queries to it.
- **Edge box.**
  - The box has no data-directory setting. Its only appliance folder is `<root>\state`, found from the executable (`edgeupdate/state_dir.go:7`).
  - Edge loops are jobs of one gocron `EdgeSyncScheduler` (`cron/edge_sync_scheduler.go:117-141`), run as the box's organization through `asBox` and `whenNotPaused`.
- **Frontend.**
  - The browser never calls the backend directly. Each `/api/...` path is a hand-written Next route handler that turns the `access_token` cookie into a Bearer token.
  - `serverApiRequest` (`frontend/lib/api/server.ts:11`) handles JSON only. `frontend/app/api/edge/installer/route.ts` already relays a backend redirect.
  - On the box, Caddy sends everything, `/api/*` included, to Next (`edge/Caddyfile:34-40`), and Next calls edge-node at `127.0.0.1:8080`.
- **Go dependencies.** `go.mod` has no image library. `internal/platform/qrimage` uses only the standard library.
- **MCP uploads.** `Client.UploadFile` (`mcpserver/client.go:96`) always sends `POST`.

## Goals / Non-Goals

**Goals:**
- One photo per product, stored once in the cloud and served through short-lived signed URLs.
- Untrusted image bytes never reach a full decode without their size and dimensions checked first.
- The box shows photos with no internet once they are downloaded. Photo download never blocks product sync.
- The frontend uses the same image URL on cloud and edge.

**Non-Goals:**
- Deleting S3 objects when a photo is replaced or removed (see Risks).
- Photos of ingredients in screens other than the order screen, or photos anywhere but the left panel of the desktop order forms.
- Serving the `display` copy to staff screens.
- Serving the original anywhere, or making sizes from it beyond `display` and `thumb`.
- Changes to the marketing-app repo.

## Decisions

### D1. `photo_key` column, twin migrations

`ALTER TABLE products ADD COLUMN photo_key varchar(64) NULL;` goes in the next free `cloud/` and `edge/` migration numbers. When this was last checked those were `cloud/000105` and `edge/000090`; take whatever is free at implementation time. There is no index: the only lookups by key are the sync endpoint (D9) and the box's key list (D10). Both read tens of rows per organization through the existing `organization_id` index.

*Alternative:* a `product_photos` table. Rejected: there is one photo per product, and `photo_key` already says whether a photo exists.

### D2. `photo_key` is the hex SHA-256 of the uploaded bytes

The key is the lowercase hex SHA-256 of the bytes as uploaded, 64 characters long, and must match `^[0-9a-f]{64}$`. Every place that takes a key from outside (HTTP path, sync payload, disk file names) checks this pattern before using it, so a key can never be a path.

The same file gives the same key, so re-uploading is idempotent and the box's cache never goes stale. A new photo always means a new key, so a URL ending in `?v={photo_key}` can be cached forever.

### D3. Object keys

- `{orgID}/products/{photo_key}/original.jpg` or `original.png`
- `{orgID}/products/{photo_key}/display.jpg`
- `{orgID}/products/{photo_key}/thumb.jpg`

This follows the `{orgID}/expenses/...` style. The original is the uploaded bytes unchanged. Its extension and content type follow `OriginalType` (D4): `.jpg` with `image/jpeg`, or `.png` with `image/png`. Both resized copies are uploaded with content type `image/jpeg`. The original is cloud only: the sync endpoint (D8) and every URL method (D5) name only `display` or `thumb`. All three objects are uploaded every time, even when the key is unchanged, because S3 overwrites are idempotent.

### D4. Image processing: `github.com/disintegration/imaging v1.6.2`

The domain declares the port, and a platform package implements it, because domain code never imports platform:

```go
// backend/internal/domain/ports/product_photo.go
type PhotoProcessor interface {
    Process(data []byte) (dto.ProductPhotoCopies, error)
}
// backend/internal/domain/dto/product.go
type ProductPhotoCopies struct {
    Display, Thumb []byte
    OriginalType   string // "image/jpeg" or "image/png", from step 2
}
// backend/internal/platform/productphoto/process.go
const MaxUploadBytes = 5_242_880
type Processor struct{}
func NewProcessor() ports.PhotoProcessor
func (Processor) Process(data []byte) (dto.ProductPhotoCopies, error)
```

It runs these steps in order:

1. `len(data) > MaxUploadBytes` (5,242,880) returns `ErrPhotoTooLarge`.
2. `http.DetectContentType(data)` must be `image/jpeg` or `image/png`. Otherwise it returns `ErrPhotoUnsupportedType`.
3. `image.DecodeConfig` reads only the header, with `image/jpeg` and `image/png` registered by blank import. An error returns `ErrPhotoUnreadable`. If `Width > 8000 || Height > 8000 || Width*Height > 40_000_000`, it returns `ErrPhotoDimensionsTooLarge`. This all happens before any full decode.
4. `imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))` applies the EXIF orientation. An error returns `ErrPhotoUnreadable`.
5. `imaging.Fit(img, 1080, 1080, imaging.Lanczos)` makes the display copy, and `imaging.Fit(img, 480, 480, imaging.Lanczos)` the thumb. `Fit` keeps the aspect ratio and never enlarges.
6. Flatten each resized copy onto white: `imaging.Overlay(imaging.New(w, h, color.White), copy, image.Pt(0, 0), 1.0)`. JPEG has no alpha, and without this a PNG's transparent areas would turn black. Resizing comes first because flattening the full-size image allocated about 495 MB for a 166 KB, 40 MP PNG (security review, below); in this order it is about 196 MB, almost all of it the decode.
7. Encode each copy with `imaging.Encode(&buf, copy, imaging.JPEG, imaging.JPEGQuality(q))`, with q = 82 for display and 75 for thumb. Re-encoding writes no EXIF, so GPS data is gone.

The four errors are declared in `backend/internal/domain/error/product_photo_error.go`, so the service and handler can match them.

*Alternatives:*
- `golang.org/x/image/draw` alone. Rejected: it has no EXIF orientation, and phone photos would come out sideways.
- Accepting HEIC. Rejected: it needs cgo or an external tool, which we don't want in a Windows-built binary. Staff get a clear 415 instead.

### D5. Cloud `ProductPhotoService`

New file `backend/internal/domain/service/product_photo_service.go`:

```go
type productReader interface {
    GetProductByID(ctx context.Context, id string, user dto.UserDomain) (*dto.Product, error)
}
type ProductPhotoService struct {
    products productReader               // the existing *ProductService
    repo     ports.ProductRepository
    storage  ports.StorageClient
    process  ports.PhotoProcessor
    now      func() time.Time
}
func NewProductPhotoService(products productReader, repo ports.ProductRepository, storage ports.StorageClient, process ports.PhotoProcessor) *ProductPhotoService
func (s *ProductPhotoService) Upload(ctx context.Context, productID string, data []byte, user dto.UserDomain) (*dto.Product, error)
func (s *ProductPhotoService) Remove(ctx context.Context, productID string, user dto.UserDomain) error
func (s *ProductPhotoService) ThumbURL(ctx context.Context, productID string, user dto.UserDomain) (string, error)
func (s *ProductPhotoService) DisplayURL(ctx context.Context, productID string, user dto.UserDomain) (dto.ProductPhotoURL, error)
func (s *ProductPhotoService) ThumbForNode(ctx context.Context, photoKey string) ([]byte, error)
```

- **`Upload`**:
  1. Calls `products.GetProductByID` (404 for a missing, deleted or other-organization product).
  2. Calls `process.Process(data)`.
  3. Computes the key with `product.PhotoKeyFromBytes(data)` (D2).
  4. Uploads `original` (the input bytes unchanged), then `display`, then `thumb` (D3).
  5. Calls `repo.SetPhotoKey(ctx, id, &key, s.now().UTC())`.
  6. Returns the product re-read with `GetProductByID`.

  If any upload fails, `SetPhotoKey` is not called, so the product never points at missing objects. The organization comes from `tenant.RequireOrg(ctx)`.
- **`Remove`**: `GetProductByID`, then `repo.SetPhotoKey(ctx, id, nil, now)`. It is a no-op success when the key is already nil, and still bumps `updated_at`.
- **`ThumbURL` and `DisplayURL`**: `GetProductByID` (which hides agent-hidden products), then `domainError.ErrProductHasNoPhoto` when `PhotoKey == nil`, else `storage.GetPresignedURL(ctx, key, PhotoURLTTL)`. `PhotoURLTTL = 15 * time.Minute`. `DisplayURL` also returns `ExpiresAt = now + PhotoURLTTL`, truncated to seconds.

  *Why `GetPresignedURL` and not `GetPublicURL`:* it does not depend on CloudFront being set up, its TTL is ours, and it is always https on AWS.
- **`ThumbForNode`**: rejects a key that fails `product.ValidPhotoKey` with `ErrProductHasNoPhoto`. Otherwise it calls `repo.HasLivePhotoKey(ctx, key)`, where the context carries the node's organization. If false, it returns `ErrProductHasNoPhoto`. Then it calls `storage.Download(ctx, "{orgID}/products/{key}/thumb.jpg")`.

`dto.ProductPhotoURL` is `{ URL string `json:"url"`; ExpiresAt time.Time `json:"expires_at"` }` in `backend/internal/domain/dto/product.go`.

### D6. Repository methods

Add to `ports.ProductRepository`:

```go
SetPhotoKey(ctx context.Context, id string, photoKey *string, updatedAt time.Time) error
HasLivePhotoKey(ctx context.Context, photoKey string) (bool, error)
```

- **`SetPhotoKey`**: `UPDATE products SET photo_key = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, through `postgres.TenantDB`. Zero rows affected returns `domainError.ErrProductNotFound`. Bumping `updated_at` is what makes the change reach boxes through the existing pull cursor.
- **`HasLivePhotoKey`**: `SELECT EXISTS(... WHERE photo_key = ? AND deleted_at IS NULL)`, through `TenantDB`.
- **`Update`** (`product_repository.go:180-196`): its map does **not** include `photo_key`, so a product edit never clears the photo.
- **`productModel`**: gains `PhotoKey *string `gorm:"type:varchar(64);column:photo_key"``, mapped in `toDTO` and in the create mapping (always nil there).

### D7. `dto.Product.PhotoKey *string `json:"photo_key"`` and aggregate pass-through

The field has no `omitempty`, so a product with no photo shows `null`. The aggregate gains `photoKey *string`. `NewAggregateFromDTO` copies it and `ToDTO` writes it back. `NewAggregateFromCreateProductRequest` leaves it nil, and `Update` never changes it. Because of this, `PUT /api/products/:id` returns the stored key.

### D8. HTTP endpoints (cloud)

All new routes use the `JWTAuthMiddleware` + `RequirePermission` pattern in `registerCloudBackOfficeRoutes`. Handlers go in `backend/internal/platform/handler/product_photo_handler.go` and use `currentUser(c)`.

| Route | Permission | Success | Errors |
|---|---|---|---|
| `POST /api/products/:id/photo` (multipart field `photo`) | `ProductsUpdate` | 200 product JSON | 400 `{"error":"photo is required"}`; 404 `Product not found`; 413/415/422 below; 500 `{"error":"Failed to save the photo"}` |
| `DELETE /api/products/:id/photo` | `ProductsUpdate` | 204 | 404 `Product not found` |
| `GET /api/products/:id/photo` | `ProductsRead` | 302 `Location: <presigned thumb>`, `Cache-Control: private, max-age=600` | 404 `{"error":"Product has no photo","code":"PRODUCT_HAS_NO_PHOTO"}` or `Product not found` |
| `GET /api/products/:id/photo-url` | `ProductsRead` | 200 `{"url": "...", "expires_at": "RFC3339"}` | 404 as above |
| `GET /api/sync/product-photos/:photo_key` | `nodeAuth, edgeVersion` | 200 `image/jpeg` bytes, `Cache-Control: no-store` | 404 `{"error":"photo not found"}` |

Refusal bodies:
- 413 `{"error":"The photo is larger than 5 MB","code":"PHOTO_TOO_LARGE"}`
- 415 `{"error":"The photo must be a JPEG or PNG image","code":"PHOTO_UNSUPPORTED_TYPE"}`
- 422 `{"error":"The photo could not be read","code":"PHOTO_UNREADABLE"}`
- 422 `{"error":"The photo is larger than 8000 pixels on a side or 40 megapixels","code":"PHOTO_DIMENSIONS_TOO_LARGE"}`

The upload handler wraps the body as `c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, productphoto.MaxUploadBytes+64*1024)` before `c.Request.FormFile("photo")`. When `errors.As(err, new(*http.MaxBytesError))` matches the error from `FormFile` (multipart parsing may wrap it), the handler answers 413 with the `PHOTO_TOO_LARGE` body. A missing field answers 400. The file is then read with `io.ReadAll(io.LimitReader(f, productphoto.MaxUploadBytes+1))`, and the length check in `Process` turns anything longer into 413.

The 302 is cached for 600 seconds, five minutes less than the URL lives, so the browser never follows an expired link. The sync route answers every refusal with the same 404 body and never says whether a key exists in another organization.

### D9. The sync payload carries `photo_key`

`ProductSyncPayload.PhotoKey *string `json:"photo_key,omitempty"``.

- **Cloud side:** `FindChangedProducts` copies `m.PhotoKey`.
- **Edge side:** `UpsertProducts` writes it after checking D2's pattern (an invalid value is stored as nil) and adds `"photo_key"` to the conflict-update columns, but only when a new `schemaProbe` field, `photoKey`, finds the column. When the column is absent it omits `photo_key` from the insert, the same way as `available_to_agent`.

An older box decodes the payload with its own struct and ignores the field.

### D10. Edge: disk store, cloud fetcher, pull service, scheduler job

**New package `backend/internal/platform/productphoto/disk.go`:**

```go
type DiskStore struct{ dir string }
func NewDiskStore(dir string) (*DiskStore, error)        // os.MkdirAll(dir, 0o750)
func (d *DiskStore) Path(key string) (string, bool)       // false unless key matches D2
func (d *DiskStore) Has(key string) bool
func (d *DiskStore) Write(key string, data []byte) error  // temp file + os.Rename
func (d *DiskStore) Keys() ([]string, error)              // "<64 hex>.jpg" names only
func (d *DiskStore) Remove(key string) error
func (d *DiskStore) RemoveTemps() error                   // deletes "*.tmp" left by a crash
```

- Files are named `{key}.jpg`.
- `Write` creates the temp file with `os.CreateTemp(dir, key+"-*.tmp")`. The rename means a reader never sees a half-written file.

**New `backend/internal/platform/httpclient/sync_product_photo_client.go`** (copy `sync_stock_pull_client.go`):

- `NewSyncProductPhotoClient(client *Client, baseURL, nodeKey, nodeID string) ports.SyncProductPhotoClient`
- `Fetch(ctx, key string) ([]byte, error)`:
  - Sends `GET {baseURL}/api/sync/product-photos/{key}` with `X-Node-Key`, `X-Node-ID` and `X-Edge-Version`.
  - On 404 it returns `domainError.ErrProductHasNoPhoto`. Any other non-200 status goes to `syncStatusError("product photo", resp, body)`.
  - It reads at most `1<<20 + 1` bytes. A longer body returns `ErrPhotoTooLarge`.
  - The body must start with `FF D8 FF`, or it returns `ErrPhotoUnreadable`.

**New `backend/internal/domain/service/product_photo_pull_service.go`:**

```go
type ProductPhotoPullService struct {
    keys   ports.ProductPhotoKeyLister // ListLivePhotoKeys(ctx) ([]string, error)
    client ports.SyncProductPhotoClient
    store  ports.ProductPhotoStore     // Has, Write, Keys, Remove, RemoveTemps
    logger *slog.Logger
}
func (s *ProductPhotoPullService) Pull(ctx context.Context) (dto.ProductPhotoPullResult, error)
```

`dto.ProductPhotoPullResult{Downloaded, Failed, Removed int}` goes in `backend/internal/domain/dto/sync.go`.

`Pull` runs these steps:
1. `RemoveTemps`.
2. `wanted := ListLivePhotoKeys`.
3. `missing` = the keys in `wanted` that are not on disk, sorted ascending, capped at `MaxPhotoDownloadsPerRun = 50`.
4. Fetch and write each missing key. An error is logged with the key, counted in `Failed`, and the loop moves on.
5. Remove every on-disk key not in `wanted`.

`Pull` returns an error only when listing the keys or the disk listing fails.

`ListLivePhotoKeys` goes on `SyncReferenceRepository`: `SELECT DISTINCT photo_key FROM products WHERE photo_key IS NOT NULL AND deleted_at IS NULL`, through `TenantDB`. When the `photoKey` probe finds no column, it returns an empty list.

**Scheduler:**

- A new option, `cron.WithProductPhotoPull(puller productPhotoPuller, cronExpr string) EdgeSyncOption`, where `productPhotoPuller` is `interface{ Pull(ctx context.Context) (dto.ProductPhotoPullResult, error) }`.
- When it is set, `registerJobs` adds a fourth job, using `s.spread(minuteLoopSpread, s.photoPullJob)` and singleton reschedule mode.
- `photoPullJob` runs `s.whenNotPaused(func() { s.asBox(s.photoPull) })`.
- `photoPull` logs the error at warn level and returns. It never calls `recordRefusal`: photos say nothing about whether the box may sync.

**Config (`backend/internal/platform/config/edge.go`):**

- `ProductPhotoPullCron string` reads `envOr("PRODUCT_PHOTO_PULL_CRON", "*/5 * * * *")` and is checked with `validateCronExpression`.
- `ProductPhotosDir string` reads `os.Getenv("PRODUCT_PHOTOS_DIR")`. When it is empty, `bootstrap/edge.go` uses `productphoto.DirFor(executable)`, which is `filepath.Join(filepath.Dir(executable), "..", "..", "product-photos")`, the same way `StateDirFor` finds `<root>\state`.

**Edge read route.** A new `EdgeProductPhotoService` in the same service file:

```go
type EdgeProductPhotoService struct {
    products productReader            // the existing *ProductService
    store    ports.ProductPhotoStore
}
func NewEdgeProductPhotoService(products productReader, store ports.ProductPhotoStore) *EdgeProductPhotoService
func (s *EdgeProductPhotoService) Thumb(ctx context.Context, productID string, user dto.UserDomain) (string, error)
```

- `Thumb` calls `GetProductByID`.
- A nil key, or `!store.Has(key)`, returns `ErrProductHasNoPhoto`.
- The handler `ServeEdgeThumbHandler` answers with `c.Header("Cache-Control", "private, max-age=31536000, immutable")`, then `c.File(path)` with `Content-Type: image/jpeg`.

It is registered in a new function, `registerEdgeProductPhotoRoutes(router, jwtService, h *handler.ProductPhotoHandler)`, in `routes_edge.go`. `bootstrap/edge.go` calls it unconditionally, outside the printer branch.

### D11. MCP tools

**Customer tool `get_product_photos`**, in `tools_customer.go` after `get_side_dish_options`:
- Input: `menuProductInput` (`product_id`).
- Calls `GET /api/products/{id}/photo-url`.
  - 200 returns `{"photos":[{"url","expires_at"}]}`.
  - An `*APIError` with status 404 and code `PRODUCT_HAS_NO_PHOTO` (read with the existing `refusalCode`) returns `{"photos":[]}`.
  - Any other 404 returns `toolError(errors.New("product not found; call list_menu for the products on sale"))`.
  - Every other error returns `backendFailure("the photo could not be loaded", err)`.
- Description: "Get the photo of one product to send to the customer. Call it only when the customer asks to see a product; list_menu's has_photo says which have one. The channel sends the image to the customer by itself: never write the URL in your reply. An empty photos list means the product has no photo."

**`list_menu`:** `menuItem` gains `HasPhoto bool `json:"has_photo"`` = `p.PhotoKey != nil`.

**Admin tool `upload_product_photo`**, in `tools_products.go`:
- Input: `{product_id, file_path}`.
- Calls `c.UploadFile(ctx, "/api/products/"+id+"/photo", nil, "photo", in.FilePath)`.
- Description: "Upload a JPEG or PNG (max 5 MB) on the MCP server host as the product's photo, replacing any existing one."

It is registered only in the full toolset, through `registerProductTools`.

### D12. Frontend

**Types and transform:**
- `Product` gets `photo_key: string | null`.
- `transformProduct` maps `photo_key: product.photo_key ?? null`.

**New `frontend/lib/products/photo.ts`** (pure functions, tested with `node:test`):
- `PHOTO_MAX_BYTES = 5_242_880`
- `photoSrc(product: { id: string; photo_key?: string | null }): string | null` returns `/api/products/${id}/photo?v=${photo_key}`, or null when there is no key.
- `validatePhotoFile(file: { size: number; type: string }): string | null` returns `"La foto supera 5 MB"` when the size is over the limit, `"La foto debe ser JPG o PNG"` when the type is not `image/jpeg` or `image/png`, and null otherwise.
- `photoErrorMessage(code: string | undefined): string` maps:
  - `PHOTO_TOO_LARGE` → "La foto supera 5 MB"
  - `PHOTO_UNSUPPORTED_TYPE` → "La foto debe ser JPG o PNG"
  - `PHOTO_UNREADABLE` → "No se pudo leer la foto"
  - `PHOTO_DIMENSIONS_TOO_LARGE` → "La foto es demasiado grande (máx. 8000 px por lado)"
  - anything else → "No se pudo guardar la foto"
- `type PhotoChange = { kind: "keep" } | { kind: "replace"; file: File } | { kind: "remove" }`
- `applyPhotoChange(saved: Product, change: PhotoChange, api: { uploadPhoto(id: string, file: File): Promise<Product>; removePhoto(id: string): Promise<void> }): Promise<PhotoChangeResult>`, where `PhotoChangeResult = { ok: true; product?: Product } | { ok: false; product: Product; error: string }`. `keep` does nothing. `replace` uploads, `remove` removes. A thrown error becomes `ok: false` with `product: saved` and the error's message. It is pure apart from the injected `api`, so `node:test` covers the save-then-photo branching without rendering React.

**New Next route `frontend/app/api/products/[id]/photo/route.ts`:**
- `GET` fetches `${config.apiUrl}/products/${id}/photo` with the Bearer token, `redirect: "manual"` and `cache: "no-store"`.
  - A 3xx with `location` returns `NextResponse.redirect(location, { status: 302, headers: { "Cache-Control": "private, max-age=600" } })`.
  - A 200 returns `new NextResponse(response.body, { status: 200, headers: { "Content-Type": "image/jpeg", "Cache-Control": response.headers.get("cache-control") ?? "private, max-age=600" } })`. This is the box's case.
  - Anything else returns `new NextResponse(null, { status: response.status })`.
- `POST` copies `frontend/app/api/expenses/[id]/documents/route.ts`. It reads `formData().get("photo")` and forwards it as `photo`, then passes on the backend's status and `{error, code}`.
- `DELETE` forwards to the backend and returns its status. It uses `fetch`, not `serverApiRequest`, because a 204 has no JSON.

**New Next route `frontend/app/api/products/[id]/photo-url`:** not needed. Only the MCP server uses that endpoint.

**`productsApi`** (`frontend/lib/api/products.ts`):
- `uploadPhoto(id, file): Promise<Product>` uses a raw `fetch` POST with `FormData`, like `frontend/lib/api/expenses.ts:108-139`. On a non-OK response it throws `new Error(photoErrorMessage(body.code))`.
- `removePhoto(id): Promise<void>`.

**`ProductForm`:**
- New prop `showPhoto: boolean`. `ProductsPageClient` passes `!isEdge`.
- `onSubmit` becomes `(data, photo: PhotoChange) => Promise<void>`.
- A "Foto" section after the agent checkbox block (`ProductForm.tsx:596-620`):
  - the current thumbnail as an `<img src={photoSrc(product)}>`, 160 px wide;
  - an `<input type="file" accept="image/jpeg,image/png">` that runs `validatePhotoFile` and shows its message under the input;
  - a "Quitar foto" button, shown when there is a current or chosen photo.

**`ProductsPageClient.handleSubmit`:**
1. Saves the product as today, keeping the returned `Product`.
2. Calls `applyPhotoChange(saved, photo, productsApi)`.
3. On `ok: false` it sets `editingProduct` to `result.product` (the saved product), keeps the form open, shows `result.error`, and returns. A retry is then an update, never a second create.

**`ProductCard`** (`orderTakingParts.tsx:65`):
- New prop `showPhoto?: boolean` (default `false`).
- When `showPhoto && photoSrc(product)`, it renders `<img src=... alt="" loading="lazy" onError={() => setFailed(true)}>` as the first child, with these styles: `width: "100%"`, `height: "96px"`, `objectFit: "cover"`, `borderRadius: "var(--radius-sm)"`, `marginBottom: "0.5rem"`, `display: failed ? "none" : "block"`.
- `failed` is local state, reset when `product.photo_key` changes.
- The "+" badge keeps its `position: absolute` and `zIndex: 1`, so it stays on top of the image.

The desktop `<ProductCard>` calls get `showPhoto`: `CreateOrderForm.tsx:1026` and `EditOrderForm.tsx:1464`. The mobile calls (`:735` and `:1018`) do not.

### D13. Edge appliance files

- `edge/env/edge-node.env.example` gets commented-out `PRODUCT_PHOTOS_DIR=` and `PRODUCT_PHOTO_PULL_CRON=*/5 * * * *` lines, with a note that the default folder is `<root>\product-photos`.
- edge-node creates the folder at boot (`NewDiskStore`). It inherits the ACL of `C:\kuentapos`, the same as `state`. `install.ps1` is not changed.

## Implementation Map

### §1 Schema, DTO, aggregate, repository, sync payload

- **New** `backend/internal/platform/postgres/migrations/cloud/000105_add_product_photo_key.up.sql` / `.down.sql`, copying the header of `cloud/000102_add_product_available_to_agent.up.sql`:
  - up: `ALTER TABLE products ADD COLUMN IF NOT EXISTS photo_key varchar(64);`
  - down: `ALTER TABLE products DROP COLUMN IF EXISTS photo_key;`
- **New** `backend/internal/platform/postgres/migrations/edge/000090_add_product_photo_key.up.sql` / `.down.sql`, with the same SQL, copying the header of `edge/000088_add_product_available_to_agent.up.sql`.
- `backend/internal/domain/dto/product.go`:
  - `Product` (:29): `PhotoKey *string `json:"photo_key"``.
  - New `ProductPhotoURL` (D5).
- `backend/internal/domain/aggregate/product/product.go`:
  - field `photoKey *string` on `Aggregate` (:13);
  - copied in `NewAggregateFromDTO` (:102);
  - written in `ToDTO` (:259).
- `backend/internal/domain/ports/product_repository.go` (:10): `SetPhotoKey` and `HasLivePhotoKey` (D6), then `make generate-mocks`.
- `backend/internal/platform/postgres/repository/product_repository.go`:
  - model field after :47;
  - `toDTO` (:279);
  - the two new methods;
  - `Update`'s map (:180-196) stays without `photo_key`.
- `backend/internal/domain/dto/sync.go`:
  - `ProductSyncPayload` (:111): `PhotoKey *string `json:"photo_key,omitempty"``;
  - new `ProductPhotoPullResult`.
- `backend/internal/platform/postgres/repository/sync_reference_repository.go`:
  - `photoKey schemaProbe` field (:24);
  - `FindChangedProducts` mapping (:70-89);
  - `UpsertProducts` (:268-315), per D9;
  - new `photoKeyColumnPresent` next to `availableToAgentColumnPresent` (:450);
  - new `ListLivePhotoKeys`.
- **New** `backend/internal/domain/aggregate/product/photo_key.go`: the value-object helpers `func ValidPhotoKey(key string) bool` (`^[0-9a-f]{64}$`) and `func PhotoKeyFromBytes(data []byte) string` (lowercase hex SHA-256). The repository, the services and the disk store all use them. Their tests go through the service tests (§3), never against the aggregate package directly.
- Tests (acceptance, real Postgres):
  - `backend/test/acceptance/sync/pull_test.go`: a new `TestSync_Pull_ReplicatesPhotoKey`, copying `TestSync_Pull_ReplicatesNewProduct` (:19). The cloud product's `photo_key` is set by SQL, and after the pull the edge row has the same key. It also checks that an invalid key in the payload is stored as NULL.
  - `backend/test/acceptance/migration/edge_pull_test.go`: in `TestEdgePull_AppliesOnTrimmedAndUntrimmedBoxes` (:54), the pulled product carries `photo_key`, and the pull succeeds on both the trimmed and the untrimmed box.
  - `backend/test/acceptance/ordering/product_photos_test.go`: `TestProductPhotos_UpdateKeepsPhotoKey` sets `photo_key` by SQL, sends `PUT /api/products/:id` with a new price, and asserts the response and a following `GET` both carry the key.

### §2 Image processing

- **New** `backend/internal/platform/productphoto/process.go`: `MaxUploadBytes`, `Processor`, `NewProcessor`, `Process` (D4).
- `backend/internal/domain/dto/product.go`: `ProductPhotoCopies`.
- **New** `backend/internal/domain/ports/product_photo.go`: `PhotoProcessor` (the other photo ports in §3 and §4 go in the same file). Then `make generate-mocks`.
- **New** `backend/internal/domain/error/product_photo_error.go` (copy the shape of `product_error.go`):
  - `ErrPhotoTooLarge`, `ErrPhotoUnsupportedType`, `ErrPhotoUnreadable`, `ErrPhotoDimensionsTooLarge`, `ErrProductHasNoPhoto`.
- `backend/go.mod`: `go get github.com/disintegration/imaging@v1.6.2`, run from `backend/`.
- **New** `backend/internal/platform/productphoto/process_test.go`. Fixtures are generated in the test with `image.NewRGBA` + `jpeg.Encode`/`png.Encode`; no binary files are committed. The EXIF case builds a JPEG with an APP1 orientation-6 segment by hand: `FF D8`, then `FF E1` + length + `"Exif\0\0"` + a little-endian TIFF header with one IFD entry, tag `0x0112` value 6, then the rest of a `jpeg.Encode` output after its own `FF D8`.

### §3 Cloud service, handler, routes

- **New** `backend/internal/domain/service/product_photo_service.go`: `ProductPhotoService` (D5) and `EdgeProductPhotoService` (D10).
- The edge ports (`ProductPhotoStore` with `Has`, `Path`, `Write`, `Keys`, `Remove`, `RemoveTemps`; `SyncProductPhotoClient` with `Fetch`; `ProductPhotoKeyLister` with `ListLivePhotoKeys`) are added to `backend/internal/domain/ports/product_photo.go` in §4 (task 4.2), not here.
- **New** `backend/internal/platform/handler/product_photo_handler.go`:
  - `ProductPhotoHandler{cloud *service.ProductPhotoService; edge *service.EdgeProductPhotoService}`, with constructors `NewCloudProductPhotoHandler(svc)` and `NewEdgeProductPhotoHandler(svc)`;
  - methods `UploadHandler`, `RemoveHandler`, `RedirectThumbHandler`, `PhotoURLHandler`, `NodeThumbHandler`, `ServeEdgeThumbHandler`;
  - one helper, `respondPhotoError(c, err)`, mapping the errors to D8's bodies.
- `backend/internal/bootstrap/routes_cloud.go`:
  - field `productPhoto *handler.ProductPhotoHandler` in `backOfficeHandlers` (:235);
  - four product routes after :262;
  - `router.GET("/api/sync/product-photos/:photo_key", nodeAuth, edgeVersion, h.productPhoto.NodeThumbHandler)` after the sync routes (:118). That route lives in `registerCloudRoutes`, so `cloudHandlers` (:23) gets the same field.
- `backend/internal/bootstrap/core.go`: the `core` struct (:54) has no product service. Add the field `productService *service.ProductService` and set `productService: productService` in the struct literal next to `productRepo: productRepo` (:248).
- `backend/internal/bootstrap/cloud.go`: build `photoSvc := service.NewProductPhotoService(c.productService, c.productRepo, infra.Storage, productphoto.NewProcessor())` before :287, then pass `productPhoto: handler.NewCloudProductPhotoHandler(photoSvc)` in `backOfficeHandlers{}` (:287) and `cloudHandlers{}` (:390).
- The struct literals in `backend/internal/bootstrap/agent_routes_test.go:93,100`, `installer_download_routes_test.go:30` and `node_refusal_routes_test.go:47` set `productPhoto: handler.NewCloudProductPhotoHandler(nil)`. A nil service is never called, because those tests don't hit photo routes, and registering a route on a nil handler pointer would panic at method-value time.
- Tests:
  - `backend/internal/domain/service/product_photo_service_test.go` (mocks for the repository and storage; `process` stubbed);
  - `backend/internal/platform/handler/product_photo_handler_test.go`;
  - acceptance tests in `backend/test/acceptance/ordering/product_photos_test.go`, using the ordering harness (`c.newRestaurant()`, `seedProduct`, `r.agentKey`, `r.managerKey`, as in `agent_menu_test.go:36-95`).
    - The harness builds the cloud with a strict `mocks.NewMockStorageClient(t)` (`harness_test.go:151`). Split `newCloud` into `newCloudWithStorage(t *testing.T, storage ports.StorageClient) *cloud` plus `newCloud(t)`, which calls it with `mocks.NewMockStorageClient(t)`. The photo tests pass a mock with `.EXPECT()` set for `Upload`, `GetPresignedURL` and `Download`.
    - JPEG fixtures are built in the test with `image.NewRGBA` + `jpeg.Encode`.

### §4 Edge disk store, fetcher, pull job, edge route

- **New** `backend/internal/platform/productphoto/disk.go` and `disk_test.go` (D10), using `t.TempDir()`. Also `DirFor(executable string) string`.
- **New** `backend/internal/platform/httpclient/sync_product_photo_client.go` and `_test.go` (copy `sync_stock_pull_client.go` and its test).
- **New** `backend/internal/domain/service/product_photo_pull_service.go` and `_test.go`.
- `backend/internal/platform/cron/edge_sync_scheduler.go`:
  - the option next to `WithNodeID` (:53);
  - fields in the struct (:23-32);
  - the job in `registerJobs` (:117-141);
  - `photoPullJob` and `photoPull` next to `stockPullJob` (:152).
- `backend/internal/platform/config/edge.go`: fields after `StockPullCron` (:32), loading at :103-107, and cron validation next to :88-89.
- `backend/internal/bootstrap/edge.go`:
  - after `stockPullService` (:95), build `photoStore`, `photoClient := httpclient.NewSyncProductPhotoClient(infra.HTTPClient, cfg.CloudSyncURL, cfg.NodeSyncKey, cfg.NodeID)`, and `photoPull := service.NewProductPhotoPullService(c.syncReferenceRepo, photoClient, photoStore, logger)`;
  - add `cron.WithProductPhotoPull(photoPull, cfg.ProductPhotoPullCron)` to the `NewEdgeSyncScheduler` call (:105);
  - call `registerEdgeProductPhotoRoutes(c.router, c.jwtService, handler.NewEdgeProductPhotoHandler(service.NewEdgeProductPhotoService(c.productService, photoStore)))` before the printer block (:60).
- `backend/internal/bootstrap/routes_edge.go`: the new function, with `router.GET("/api/products/:id/photo", handler.JWTAuthMiddleware(jwtService), handler.RequirePermission(permissions.ProductsRead), h.ServeEdgeThumbHandler)`.
- `edge/env/edge-node.env.example`: D13.

### §5 MCP tools

- `backend/internal/platform/mcpserver/tools_customer.go`:
  - `menuItem` (:188-195) gains `HasPhoto`, set in `listMenu` (:256-262);
  - `get_product_photos` registered after `get_side_dish_options` (:697-708);
  - types `productPhotosOutput{Photos []productPhotoView `json:"photos"`}` and `productPhotoView{URL string `json:"url"`; ExpiresAt time.Time `json:"expires_at"`}`.
- `backend/internal/platform/mcpserver/tools_products.go`: `upload_product_photo` after `update_product` (:117-126). Copy the shape of `upload_expense_document` (`tools_expenses.go:153-156`).
- `backend/internal/platform/mcpserver/tools_customer_test.go`:
  - `customerToolNames` (:312) adds `"get_product_photos"`, keeping alphabetical order;
  - rename `TestNewMCPServer_CustomerToolsetIsExactlyTheElevenTools` (about :328) to `..._ExactlyTheTwelveTools`;
  - the fake backend (`newFakeBackend`, :74; handler :125) answers `GET /api/products/{id}/photo-url`;
  - its product list returns `photo_key` for one product.

### §6 Frontend

- `frontend/types/product.ts` (`Product` :35-61): `photo_key: string | null;`.
- `frontend/lib/api/transform.ts` (:7-26): `photo_key: product.photo_key ?? null`.
- **New** `frontend/lib/products/photo.ts` and `photo.test.ts` (copy the shape of `frontend/lib/products/agentAvailability.ts` and its test).
- **New** `frontend/app/api/products/[id]/photo/route.ts` (D12). Copy `frontend/app/api/edge/installer/route.ts` for the redirect and `frontend/app/api/expenses/[id]/documents/route.ts` for the upload.
- `frontend/lib/api/products.ts`: `uploadPhoto`, `removePhoto`.
- `frontend/components/products/ProductForm.tsx`:
  - props (:20-29);
  - state next to `availableToAgent` (:72);
  - the Foto section after :620;
  - submit (:286) passes the `PhotoChange`.
- `frontend/components/products/ProductsPageClient.tsx`:
  - `handleSubmit` (:70-100);
  - the `<ProductForm>` props (:241-247).
- `frontend/components/orders/orderTakingParts.tsx`: `ProductCard` (:65-171).
- `frontend/components/orders/CreateOrderForm.tsx:1026` and `frontend/components/orders/EditOrderForm.tsx:1464`: `showPhoto`.

### §7 Docs

- `backend/docs/api/products.md`:
  - add `photo_key` to the product response examples (List :254, Get :352);
  - add the four photo routes to the Endpoints table (:32-49);
  - add a "Photo" section before Delete (:431) with D8's table and error bodies.
- `backend/docs/api/sync.md`: `photo_key` in the products payload, and the `GET /api/sync/product-photos/:photo_key` route.
- `backend/docs/mcp-server.md`:
  - the `list_menu` row (:166) mentions `has_photo`;
  - a new `get_product_photos` row in the customer toolset (:160), and "twelve customer tools";
  - `upload_product_photo` in the Products line (:140), now 8 tools, with the total count (:138) up by one.

## Security

Trust boundaries considered against WEB-PROTOCOL-AND-AUTH.md (authz on new routes), DATA-ISOLATION-AND-LIFECYCLE.md (tenant scoping, enumeration), RESOURCE-EXHAUSTION-AND-AVAILABILITY.md (decompression bombs, upload size, unbounded download loops), PROTOCOLS-RPC-AND-MESSAGING.md (edge↔cloud sync) and AI-AND-LLM.md (tool abuse by a prompt-injected agent).

| Boundary | Lower-trust principal | Input / action it controls | Control and where enforced | Protected resource | If the control fails |
|---|---|---|---|---|---|
| Photo upload | Staff with `ProductsUpdate`, or anyone holding their session | Arbitrary bytes in `photo` | `MaxBytesReader` and the 413 in `ProductPhotoHandler.UploadHandler`; type sniffing, `DecodeConfig` dimension caps before decode, and re-encoding in `productphoto.Processor.Process` | Cloud memory and CPU; the bucket | A crafted PNG (20000×20000 in a few KB) decoded in full would allocate about 1.6 GB and could kill the cloud task |
| Upload and removal authz | The agent role (`lgk_` key), or a viewer role | `POST`/`DELETE /api/products/:id/photo` | `RequirePermission(permissions.ProductsUpdate)` in `routes_cloud.go`. The agent role has only `ProductsRead` (`role_permissions.go:128`) | Product catalog integrity | A prompt-injected agent could replace a dish photo with arbitrary content sent to customers |
| Tenant scoping of reads and writes | Any authenticated user | Product ids of another organization | `ProductService.GetProductByID` and `ProductRepository.SetPhotoKey` through `postgres.TenantDB`; the object key prefix comes from `tenant.RequireOrg(ctx)`, never from input | Other organizations' photos | Cross-tenant photo read or overwrite |
| Sync thumbnail endpoint | An edge box (node key), or a stolen node key | `photo_key` path segment | `NodeAuthMiddleware`; `product.ValidPhotoKey`; `HasLivePhotoKey` through `TenantDB` with the node's organization in `ProductPhotoService.ThumbForNode` | Other organizations' photos; bucket paths | Path traversal (`../`) or a cross-tenant fetch. A uniform 404 prevents a key-existence oracle |
| Edge disk writes | The cloud (trusted), or a man in the middle on the box's link (TLS assumed) | File names and bytes written under `product-photos` | `product.ValidPhotoKey` before any path join in `DiskStore`; 1 MiB cap and JPEG magic check in `SyncProductPhotoClient.Fetch`; atomic rename | The box's filesystem | Arbitrary file write on the box |
| Edge download loop | The cloud's catalog size | How many downloads one run makes | `MaxPhotoDownloadsPerRun = 50` in `ProductPhotoPullService.Pull`; singleton job | Box bandwidth and CPU during service | A 1,000-product catalog would saturate the shop's uplink in one run |
| Signed URLs to Meta | The WhatsApp agent and Meta's fetcher | A URL that grants read on one object | 15-minute presign in `ProductPhotoService.DisplayURL`; tenant check before signing; the agent's code keeps the URL out of the model (marketing-app) | That photo only (not confidential) | A leaked URL exposes one product photo for at most 15 minutes |
| `get_product_photos` | A customer steering the agent through chat | `product_id` | The backend's `GetProductByID` hides agent-hidden products; the tool returns only URLs, no bytes | Menu curation | The agent sends a photo of a product staff hid. No data exposure |
| Metadata leakage | Staff phones | EXIF GPS in uploaded photos | Re-encoding in `productphoto.Processor.Process` | The location of the staff member's home or the kitchen | Location data published to customers |

Attack classes considered: decompression bomb, polyglot and MIME confusion, path traversal, IDOR across tenants, key-existence oracle, unbounded resource use on the edge, prompt-injected tool misuse, and metadata leakage.

Needs validation:
- **The bucket is private and has no public-read policy on the `{org}/products/` prefix.** Check: `aws s3api get-bucket-policy --bucket $STORAGE_BUCKET` and `aws s3api get-public-access-block --bucket $STORAGE_BUCKET`. Expect "block all public access" to be on.
- **The cloud task role can presign GET on the bucket.** It already presigns for documents through `GetPresignedURL`'s caller. Check: call `GET /api/products/:id/photo-url` on staging and `curl -I` the URL (expect `200 image/jpeg`).
- **Meta accepts S3 presigned URLs, which are long and carry query strings.** Check: the marketing-app contract test sends one to a WhatsApp test number. QR URLs are short and have no query string, so this has not been proven yet.
- **`imaging v1.6.2` and its `golang.org/x/image` dependency are clear in govulncheck.** Check: `make vuln` (or `govulncheck ./...`) from `backend/` after `go get`.

## Open questions

Outcomes of the security review (task 8.1), against the Security section above:

- **Confirmed and fixed: memory amplification in `Process`.** A 166 KB transparent PNG declaring 8000 × 5000 made `Process` allocate about 495 MB, because it flattened onto a full-size white canvas before resizing. A few such uploads at once could exhaust the cloud task. D4 now resizes first; `TestProcessor_Process_MaxSizePNGAllocatesLittleBeyondDecode` holds it under 300 MB (it measured 196 MB, of which 160 MB is the decode the 40 MP cap already bounds).
- **Checked, no finding:**
  - the dimension check runs before any full decode, and the type sniff refuses TIFF and BMP before `image.DecodeConfig`, which `imaging` registers them with;
  - every `DiskStore` path join comes after `product.ValidPhotoKey`; `RemoveTemps` joins only names it read from the folder;
  - `SetPhotoKey`, `HasLivePhotoKey` and `ListLivePhotoKeys` go through `postgres.TenantDB`, and `TestTenantScopeCheck_*` passes;
  - the sync route answers one 404 body for a malformed key, another organization's key and a key no live product uses. A storage failure on a key of the node's own organization answers 500, which says nothing about other organizations;
  - the agent role is refused on upload and removal (`TestAgentRole_ReachesOnlyItsRoutes`, `TestProductPhotos_AgentCannotUpload`, `TestProductPhotos_AgentCannotRemove`). It reaches `GET /photo` and `GET /photo-url`, which `get_product_photos` needs.
- **Accepted:** `upload_product_photo` on the full toolset reads any file on the MCP host, over HTTP too, like `upload_expense_document`. The backend refuses anything that is not a JPEG or PNG, and the tool answers only with the backend's error, never the file. Catalog import refuses `file_path` over HTTP; doing the same here would need a `WithLocalFiles` check.
- **Needs validation (not checkable from the repo):**
  - *The bucket is private.* Not checked: needs AWS credentials (`aws s3api get-public-access-block --bucket $STORAGE_BUCKET`). Check before the cloud release.
  - *The cloud task role can presign GET.* Not checked: needs staging. Call `GET /api/products/:id/photo-url` there and `curl -I` the URL.
  - *Meta accepts S3 presigned URLs.* Open until the marketing-app contract test sends one to a WhatsApp test number.
  - *`imaging` and `golang.org/x/image` are clear in govulncheck.* Done. `imaging v1.6.2` pulled `x/image` from 2019, with TIFF and BMP vulnerabilities reachable through `imaging.Decode`; it is pinned to `v0.44.0`, the newest that keeps `go 1.25.0`, and govulncheck reports nothing for either module.

## Risks / Trade-offs

- [Replaced or removed photos leave S3 objects behind] → Accepted. At up to about 5 MB per photo (almost all of it the original) and one photo per product, the cost is negligible, and leaving them avoids deleting a key another product still uses. A later cleanup job could sweep keys no product references.
- [The original keeps its EXIF data, GPS included] → No code path serves it: no endpoint, MCP tool or sync names the `original` object. Its only future reader is a job that makes new sizes, which re-encodes and so drops the metadata.
- [HEIC photos from iPhones are refused] → The 415 message tells staff to send JPG or PNG. iPhones export JPEG when sharing, and most WhatsApp-forwarded photos are already JPEG.
- [`imaging` is unmaintained since 2020] → The used surface (decode, orientation, Fit, encode) is small and stable. If govulncheck flags it, replace it with `golang.org/x/image/draw` plus a small EXIF orientation reader.
- [The box shows no photo until the next photo run, up to 5 minutes after the product sync] → The card falls back to text, which is acceptable for a new photo.
- [Two in-flight changes take the same migration number] → Take the next free number at implementation time. golang-migrate refuses duplicates at startup.
- [The marketing-app side ships later] → The tool is unused until then. `list_menu`'s new `has_photo` field is ignored by an agent that does not know it.

## Migration Plan

1. Deploy the cloud. The column is added, and every product has `photo_key = null`. Nothing changes visibly.
2. Staff upload photos. Cloud order screens show them at once.
3. Release `edge/v*`. Boxes run `edge/000090`, start pulling `photo_key`, and download thumbnails. Older boxes ignore the field. No `min_cloud` bump is needed.
4. Ship the marketing-app change so the WhatsApp agent calls `get_product_photos` and sends the image.
5. Rollback: run the down migrations. The older binaries ignore the field. The S3 objects can stay.
