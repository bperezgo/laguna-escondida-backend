# Tasks

Backend commands run from `backend/`, frontend commands from `frontend/`. Acceptance tests need `RUN_ACCEPTANCE_TESTS=true` and an empty `DB_HOST` (`DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/...`), so testcontainers starts the databases. Every value (limits, sizes, codes, messages, TTLs) is in design.md. Read the decision a task names before writing code.

## 1. Schema, photo key, product read path and sync payload (core)

- [x] 1.1 Write the failing tests first.
  - In `backend/test/acceptance/sync/pull_test.go`, add:
    - `TestSync_Pull_ReplicatesPhotoKey`, copying `TestSync_Pull_ReplicatesNewProduct` (:19). After `r.seedCloudProducts(p)`, run `cloudDB.Exec("UPDATE products SET photo_key = ?, updated_at = now() WHERE id = ?", key, p.ID)`, where `key` is 64 `a` characters. Then `r.pull()` and assert that `edgeDB.Raw("SELECT photo_key FROM products WHERE id = ?", p.ID)` returns `key`.
    - `TestSync_Pull_OlderBoxDecodesPayloadWithPhotoKey`: after `r.seedCloudProducts(p)` and the SQL `photo_key` update above, read the cloud's pull response with `repository.NewSyncReferenceRepository(cloudDB).FindChangedProducts`, `json.Marshal` it, and decode it with plain `json.Unmarshal` into a slice of a struct declared in the test, `oldProductPayload`. That struct has `ID`, `Name` and `UpdatedAt` with the same JSON tags as `dto.ProductSyncPayload` and no `photo_key`. Decoding succeeds and the id matches. Also run `grep -rn DisallowUnknownFields backend/internal/platform/httpclient` as part of the task's verify and expect no output, so the box's pull decoder ignores unknown fields.
    - `TestSync_Pull_InvalidPhotoKeyStoredAsNull`: call `repository.NewSyncReferenceRepository(edgeDB).UpsertProducts` directly with a `dto.ProductSyncPayload` whose `PhotoKey` is `"../x"`, and assert the stored `photo_key` is NULL.
  - In `backend/test/acceptance/migration/edge_pull_test.go` `TestEdgePull_AppliesOnTrimmedAndUntrimmedBoxes` (:54), give the pulled product `PhotoKey` (64 `b` characters) and assert the pull succeeds in both cases. On the untrimmed box the key is stored.
  - New `backend/test/acceptance/ordering/product_photos_test.go`:
    - `TestProductPhotos_ListReportsNullPhotoKey`: a seeded product with no photo is listed with `photo_key: null`. Decode it into `map[string]json.RawMessage` and assert the raw value is `null`.
    - `TestProductPhotos_UpdateKeepsPhotoKey`: set `photo_key` by SQL, `PUT /api/products/:id` with a new price as the manager, then assert the PUT response and a following `GET /api/products/:id` both carry the key.

  Verify: `go vet ./test/acceptance/...` fails on the missing `PhotoKey` field.
- [x] 1.2 Add the twin migrations (D1) exactly as in design.md §1:
  - `backend/internal/platform/postgres/migrations/cloud/000105_add_product_photo_key.up.sql` and `.down.sql`
  - `backend/internal/platform/postgres/migrations/edge/000090_add_product_photo_key.up.sql` and `.down.sql`

  First run `ls backend/internal/platform/postgres/migrations/cloud backend/internal/platform/postgres/migrations/edge`. If 000105 or 000090 is taken, use the next free number in that folder. The cloud and edge numbers need not match.

  Verify: `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/migration -run 'TestEdgeCloudSharedSchemaParity|TestEdgeTrim_DownRestoresTheSharedSchema'` passes.
- [x] 1.3 Add the domain pieces.
  - New `backend/internal/domain/aggregate/product/photo_key.go` with `ValidPhotoKey` and `PhotoKeyFromBytes`.
  - `dto.Product.PhotoKey` (D7) and `dto.ProductPhotoURL` in `backend/internal/domain/dto/product.go`.
  - `ProductSyncPayload.PhotoKey` and `ProductPhotoPullResult` in `backend/internal/domain/dto/sync.go`.
  - The aggregate's `photoKey` pass-through in `backend/internal/domain/aggregate/product/product.go`, in `NewAggregateFromDTO` (:102) and `ToDTO` (:259).
  - `SetPhotoKey` and `HasLivePhotoKey` on `backend/internal/domain/ports/product_repository.go`, then `make generate-mocks`.

  Verify: `go build ./...` passes.
- [x] 1.4 Implement the repository side.
  - In `backend/internal/platform/postgres/repository/product_repository.go`:
    - add the `productModel.PhotoKey` field and map it in `toDTO` (:279);
    - add `SetPhotoKey` and `HasLivePhotoKey` per D6;
    - leave `Update`'s map (:180-196) without `photo_key`.
  - In `backend/internal/platform/postgres/repository/sync_reference_repository.go`:
    - add the `photoKey schemaProbe` field (:24) and `photoKeyColumnPresent`, copying `availableToAgentColumnPresent` (:450);
    - set `PhotoKey` in `FindChangedProducts` (:70-89);
    - in `UpsertProducts` (:268-315), store `p.PhotoKey` only when `product.ValidPhotoKey(*p.PhotoKey)`, else nil, and add the column conditionally per D9;
    - add `ListLivePhotoKeys(ctx context.Context) ([]string, error)` per D10.

  Verify: `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/sync -run 'TestSync_Pull_ReplicatesPhotoKey|TestSync_Pull_OlderBoxDecodesPayloadWithPhotoKey|TestSync_Pull_InvalidPhotoKeyStoredAsNull|TestSync_Pull_ReplicatesNewProduct'` passes; `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/migration -run TestEdgePull_AppliesOnTrimmedAndUntrimmedBoxes` passes; `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/ordering -run 'TestProductPhotos_ListReportsNullPhotoKey|TestProductPhotos_UpdateKeepsPhotoKey'` passes.
- [x] 1.5 Run the section checks.

  Verify: `go build ./... && make lint && go test ./... 2>&1 | tail -40` shows no failures. Lint exit 2 means findings; fix them.

## 2. Image processing

- [x] 2.1 Write the failing tests first in new `backend/internal/platform/productphoto/process_test.go`. Build fixtures in the test with `image.NewRGBA`, `jpeg.Encode` and `png.Encode`.
  - `TestProcessor_Process_FitsWithinLimits`: a 4032x3024 JPEG gives a 1080x810 display and a 480x360 thumb, both decoding as JPEG, and `OriginalType == "image/jpeg"`.
  - `TestProcessor_Process_SmallPhotoNotEnlarged`: a 400x300 PNG gives two 400x300 JPEGs, and `OriginalType == "image/png"`.
  - `TestProcessor_Process_AppliesEXIFOrientation`: a 4032x3024 JPEG with an orientation-6 APP1 segment, built as described in design.md §2, gives an 810x1080 display.
  - `TestProcessor_Process_StripsEXIF`: the same EXIF JPEG gives copies that contain no `"Exif\x00\x00"` bytes (`bytes.Contains`).
  - `TestProcessor_Process_TransparentPNGOnWhite`: a fully transparent 10x10 PNG gives a display whose pixel (5,5) has R, G and B each ≥ 250.
  - `TestProcessor_Process_PDFIsUnsupported`: `[]byte("%PDF-1.7\n...")` returns `domainError.ErrPhotoUnsupportedType`.
  - `TestProcessor_Process_HEICIsUnsupported`: `[]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic")` returns `ErrPhotoUnsupportedType`.
  - `TestProcessor_Process_TruncatedJPEGUnreadable`: the first 200 bytes of a valid JPEG return `ErrPhotoUnreadable`.
  - `TestProcessor_Process_HugeDimensionsRefusedBeforeDecode`: a PNG built by hand returns `ErrPhotoDimensionsTooLarge`. Its bytes are the PNG signature, then an `IHDR` chunk declaring 20000x20000, bit depth 8, color type 6, with a correct `hash/crc32` CRC, then an empty `IEND` chunk.
  - `TestProcessor_Process_TooLarge`: `MaxUploadBytes+1` bytes return `ErrPhotoTooLarge`.

  Verify: `go test ./internal/platform/productphoto/...` fails to compile on the missing `productphoto.NewProcessor`.
- [x] 2.2 Add the support pieces.
  - New `backend/internal/domain/error/product_photo_error.go` with the five errors (D4, D5).
  - `dto.ProductPhotoCopies` in `backend/internal/domain/dto/product.go`.
  - New `backend/internal/domain/ports/product_photo.go` with `PhotoProcessor`, then `make generate-mocks`.
  - Run `go get github.com/disintegration/imaging@v1.6.2` from `backend/`.

  Verify: `go build ./...` passes, and `go.mod` lists `github.com/disintegration/imaging v1.6.2`.
- [x] 2.3 Implement `backend/internal/platform/productphoto/process.go` exactly as D4, steps 1 to 7, in that order.

  Verify: `go test ./internal/platform/productphoto/... -run TestProcessor_Process` passes, all ten cases.
- [x] 2.4 Run the section checks.

  Verify: `go build ./... && make lint && go test ./... 2>&1 | tail -40` shows no failures. `govulncheck ./...` reports nothing new for `github.com/disintegration/imaging` or `golang.org/x/image`.

## 3. Cloud photo service, handler and routes

- [x] 3.1 Write the failing service tests in new `backend/internal/domain/service/product_photo_service_test.go`. Mock `productReader` with a small test fake, and use `mocks.MockProductRepository`, `mocks.MockStorageClient` and `mocks.MockPhotoProcessor`. The context carries an organization via `tenant.WithOrg`.
  - `TestProductPhotoService_Upload_StoresOriginalAndCopiesAndSetsKey`: with the processor returning `OriginalType: "image/jpeg"`, uploads in order `{org}/products/{key}/original.jpg` (the exact input bytes, `image/jpeg`), `.../display.jpg` and `.../thumb.jpg` (`image/jpeg`), then `SetPhotoKey(ctx, id, &key, now)`, where `key == hex(sha256(data))`.
  - `TestProductPhotoService_Upload_PNGOriginal`: with `OriginalType: "image/png"`, the original goes to `.../original.png` with `image/png`.
  - `TestProductPhotoService_Upload_KeyIsSHA256OfBytes`: the same bytes for two product ids give the same key, and different bytes give a different key.
  - `TestProductPhotoService_Upload_ProcessErrorStoresNothing`: for each of the four processing errors, the same error comes back, and `Upload` and `SetPhotoKey` are never called.
  - `TestProductPhotoService_Upload_StorageErrorDoesNotSetKey`: a table where the first, second and third `Upload` fail in turn. The error comes back, and `SetPhotoKey` is never called.
  - `TestProductPhotoService_Upload_ProductNotFound`: `GetProductByID` returns `ErrProductNotFound`, which comes back, and nothing else is called.
  - `TestProductPhotoService_Remove_ClearsKey` and `TestProductPhotoService_Remove_NoPhotoSucceeds`.
  - `TestProductPhotoService_DisplayURL_PresignsDisplayFor15Minutes`: `GetPresignedURL(ctx, "{org}/products/{key}/display.jpg", 15*time.Minute)`, with `ExpiresAt == now+15m`.
  - `TestProductPhotoService_ThumbURL_PresignsThumb`.
  - `TestProductPhotoService_DisplayURL_NoPhoto`: `ErrProductHasNoPhoto`.
  - `TestProductPhotoService_DisplayURL_HiddenFromAgentIsNotFound`: the reader returns `ErrProductNotFound`, which comes back, and storage is never called.
  - `TestProductPhotoService_ThumbForNode_DownloadsOwnOrganization`: `HasLivePhotoKey` true, then `Download("{org}/products/{key}/thumb.jpg")`.
  - `TestProductPhotoService_ThumbForNode_OtherOrganizationIsNoPhoto`: `HasLivePhotoKey` false gives `ErrProductHasNoPhoto`, and `Download` is never called.
  - `TestProductPhotoService_ThumbForNode_MalformedKeyIsNoPhoto`: `"../../x"` gives `ErrProductHasNoPhoto`, and the repository is never called.

  Verify: `go test ./internal/domain/service -run TestProductPhotoService` fails to compile on the missing `NewProductPhotoService`.
- [x] 3.2 Implement `ProductPhotoService` (D5) in new `backend/internal/domain/service/product_photo_service.go`.

  Verify: `go test ./internal/domain/service -run TestProductPhotoService` passes.
- [x] 3.3 Write the failing handler and acceptance tests.
  - New `backend/internal/platform/handler/product_photo_handler_test.go`. It builds the handler around a real `ProductPhotoService` with mocked ports and sets the user in the gin context, the way `currentUser` reads it (see `order_handler_test.go`).
    - `TestProductPhotoHandler_Upload_TooLargeIs413`: a 6 MB multipart body gives 413 with the `PHOTO_TOO_LARGE` body from D8, and the processor is never called.
    - `TestProductPhotoHandler_Upload_MissingFieldIs400`.
    - `TestProductPhotoHandler_Upload_MapsErrors`: a table where each processor error gives D8's status, code and message.
    - `TestProductPhotoHandler_RedirectThumb_302WithCache`: `Location` is the presigned URL, and `Cache-Control` is `private, max-age=600`.
    - `TestProductPhotoHandler_RedirectThumb_NoPhotoIs404`: the `PRODUCT_HAS_NO_PHOTO` body.
    - `TestProductPhotoHandler_PhotoURL_ReturnsURLAndExpiry`.
    - `TestProductPhotoHandler_NodeThumb_UniformNotFound`: a no-photo error and a malformed key both give 404 `{"error":"photo not found"}`.
  - In `backend/test/acceptance/ordering/harness_test.go`, first:
    - split `newCloud` (:134) into `newCloudWithStorage` + `newCloud` (design.md §3);
    - add `func (c *cloud) upload(key, productID string, file []byte) response`, next to `call` (:171). `call` always JSON-encodes the body, so `upload` builds a `multipart.Writer` body with one file part named `photo` (file name `photo.jpg`), sets its `FormDataContentType()`, sends `POST /api/products/{productID}/photo` with `Authorization: Bearer {key}`, and returns the same `response` type. An empty `key` sends no `Authorization` header.

    Seed rows with `seedProduct(t, orgID, name)` (:234). Set columns the API can't, like `photo_key` and `available_to_agent`, through the package-level `cloudDB` (:53), as `channel_identity_test.go` does. For example: `cloudDB.Exec("UPDATE products SET available_to_agent = false, photo_key = ? WHERE id = ?", key, id)`.

    Then add these tests in new `backend/test/acceptance/ordering/product_photos_test.go`, each with a storage mock whose `.EXPECT()` matches the test:
    - `TestProductPhotos_UploadSetsPhotoKey`
    - `TestProductPhotos_NewUploadReplacesKey`
    - `TestProductPhotos_AgentCannotUpload`: 403, key unchanged.
    - `TestProductPhotos_OtherOrganizationIs404`: uses a second `c.newRestaurant()`.
    - `TestProductPhotos_DeletedProductIs404`
    - `TestProductPhotos_UnauthenticatedIs401`
    - `TestProductPhotos_RemoveClearsKey`: 204, then `photo_key` is null.
    - `TestProductPhotos_AgentCannotRemove`: 403.
    - `TestProductPhotos_ThumbRedirectsToPresignedURL`: 302 to the mock's `https://` URL.
    - `TestProductPhotos_ThumbWithoutSessionIs401`
    - `TestProductPhotos_ThumbOtherOrganizationIs404`
    - `TestProductPhotos_PhotoURLHiddenFromAgentIs404`: set `available_to_agent = false` and a `photo_key` by SQL, as above. The agent key gets 404, and `GetPresignedURL` is never called.
    - `TestProductPhotos_PhotoURLOtherOrganizationIs404`: organization A's agent key asks for `/photo-url` of organization B's product that has a photo. The result is 404, and `GetPresignedURL` is never called (no `.EXPECT()` for it).
  - In `backend/internal/bootstrap/node_refusal_routes_test.go`, add `TestCloudRoutes_ProductPhotoSyncRequiresNodeKey`, copying `TestCloudRoutes_SuspendedNodeRefusals` (:44). `GET /api/sync/product-photos/` followed by 64 `a` characters, with a wrong `X-Node-Key`, gives 401.

  Verify: `go vet ./internal/platform/handler/... ./test/acceptance/... ./internal/bootstrap/...` fails on the missing `NewCloudProductPhotoHandler`.
- [x] 3.4 Implement the handler and wiring.
  - New `backend/internal/platform/handler/product_photo_handler.go` (D8).
  - The routes and handler fields in `backend/internal/bootstrap/routes_cloud.go`.
  - The `productService` field on `core` in `backend/internal/bootstrap/core.go`.
  - The service construction in `backend/internal/bootstrap/cloud.go`.
  - The struct literals in the three bootstrap tests (design.md §3).

  Verify: `go test ./internal/platform/handler -run TestProductPhotoHandler` passes; `go test ./internal/bootstrap/...` passes; `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/ordering -run TestProductPhotos` passes.
- [x] 3.5 Run the section checks.

  Verify: `go build ./... && make lint && go test ./... 2>&1 | tail -40` shows no failures.

## 4. Edge: disk store, cloud fetcher, photo pull job, edge route (after §3; parallel-safe with §5 and §6)

- [x] 4.1 Write the failing tests first.
  - New `backend/internal/platform/productphoto/disk_test.go`, using `t.TempDir()`:
    - `TestDiskStore_WriteThenHasAndPath`
    - `TestDiskStore_RejectsInvalidKeys`: `Path("../x")` returns false, and `Write("../x", ...)` errors with no file created outside the folder.
    - `TestDiskStore_KeysListsOnlyPhotoFiles`: ignores `x.tmp` and `notes.txt`.
    - `TestDiskStore_RemoveTemps`
    - `TestDirFor_IsRootProductPhotos`: `DirFor("C:/kuentapos/artifacts/edge-node/edge-node.exe")` gives `C:/kuentapos/product-photos` after `filepath.Clean`.
  - New `backend/internal/platform/httpclient/sync_product_photo_client_test.go`, copying the structure of `backend/internal/platform/httpclient/sync_pull_client_test.go` (`httptest.NewServer`, asserting `X-Node-Key` and `X-Node-ID`):
    - `TestSyncProductPhotoClient_Fetch_SendsNodeHeaders`
    - `TestSyncProductPhotoClient_Fetch_404IsNoPhoto`
    - `TestSyncProductPhotoClient_Fetch_RejectsOversizedBody` (a 1 MiB + 1 byte body)
    - `TestSyncProductPhotoClient_Fetch_RejectsNonJPEG`
  - New `backend/internal/domain/service/product_photo_pull_service_test.go`, with mocked ports:
    - `TestProductPhotoPullService_Pull_DownloadsMissing`
    - `TestProductPhotoPullService_Pull_FetchErrorContinues`: the first key fails, the second is written, and the result is `Failed:1 Downloaded:1`.
    - `TestProductPhotoPullService_Pull_RemovesUnusedFiles`
    - `TestProductPhotoPullService_Pull_CapsDownloadsAt50`: 60 missing keys give exactly 50 fetches, the lowest 50 in sorted order.
    - `TestProductPhotoPullService_Pull_ListErrorReturnsError`
  - In `backend/internal/platform/cron/edge_sync_scheduler_test.go`, add:
    - `TestEdgeSyncScheduler_RegistersPhotoPullJob`, copying `TestEdgeSyncScheduler_RegistersStockRefreshJob` (:63);
    - `TestEdgeSyncScheduler_PhotoPullErrorDoesNotRecordRefusal`, copying `TestEdgeSyncScheduler_StockPullJob_ContainsFailure` (:79). It asserts the tracker records no refusal.
  - New `backend/internal/platform/handler/product_photo_handler_edge_test.go`:
    - `TestProductPhotoHandler_ServeEdgeThumb_ServesFile`: 200, `image/jpeg`, the file's bytes, and `Cache-Control: private, max-age=31536000, immutable`.
    - `TestProductPhotoHandler_ServeEdgeThumb_NotDownloadedIs404`
    - `TestProductPhotoHandler_ServeEdgeThumb_NoPhotoIs404`
  - New `backend/internal/bootstrap/edge_photo_routes_test.go`: `TestEdgeRoutes_ProductPhotoRequiresSession`. It calls `registerEdgeProductPhotoRoutes(router, service.NewJWTService("test-secret", tenant.AnyOrganization()), handler.NewEdgeProductPhotoHandler(nil))`, and `GET /api/products/p1/photo` with no `Authorization` header gives 401.

  Verify: `go vet ./internal/...` fails on the missing `productphoto.NewDiskStore`.
- [x] 4.2 Implement `backend/internal/platform/productphoto/disk.go` (`DiskStore`, `DirFor`).
  - Add the `ProductPhotoStore`, `SyncProductPhotoClient` and `ProductPhotoKeyLister` ports to `backend/internal/domain/ports/product_photo.go`, then `make generate-mocks`.
  - New `backend/internal/platform/httpclient/sync_product_photo_client.go`, per D10.

  Verify: `go test ./internal/platform/productphoto/... ./internal/platform/httpclient/... -run 'TestDiskStore|TestDirFor|TestSyncProductPhotoClient'` passes.
- [x] 4.3 Implement `ProductPhotoPullService` in new `backend/internal/domain/service/product_photo_pull_service.go`.
  - Implement `EdgeProductPhotoService` in `backend/internal/domain/service/product_photo_service.go`.
  - Add the scheduler option and job in `backend/internal/platform/cron/edge_sync_scheduler.go`, per D10.

  Verify: `go test ./internal/domain/service -run TestProductPhotoPullService` passes; `go test ./internal/platform/cron -run 'TestEdgeSyncScheduler_RegistersPhotoPullJob|TestEdgeSyncScheduler_PhotoPullErrorDoesNotRecordRefusal'` passes.
- [x] 4.4 Wire the edge.
  - `backend/internal/platform/config/edge.go`: `ProductPhotoPullCron` and `ProductPhotosDir`, loaded and validated per D10.
  - `backend/internal/bootstrap/edge.go`: the store, client, pull service and scheduler option, and the route registration before the printer block.
  - `registerEdgeProductPhotoRoutes` in `backend/internal/bootstrap/routes_edge.go`.
  - `ServeEdgeThumbHandler` and `NewEdgeProductPhotoHandler` in `backend/internal/platform/handler/product_photo_handler.go`.
  - The two commented lines in `edge/env/edge-node.env.example` (D13).
  - Add `TestLoadEdge_ProductPhotoDefaults` to `backend/internal/platform/config/edge_test.go`: with no env set, the cron is `*/5 * * * *` and the folder is empty; an invalid `PRODUCT_PHOTO_PULL_CRON` fails loading.

  Verify: `go test ./internal/platform/handler -run TestProductPhotoHandler_ServeEdgeThumb` passes; `go test ./internal/bootstrap -run TestEdgeRoutes_ProductPhotoRequiresSession` passes; `go test ./internal/platform/config -run TestLoadEdge_ProductPhotoDefaults` passes; `make build-edge` succeeds; `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test ./test/acceptance/edgeboot/...` passes.
- [x] 4.5 Run the section checks.

  Verify: `go build ./... && make lint && go test ./... 2>&1 | tail -40` shows no failures.

## 5. MCP tools (parallel-safe with §4 and §6)

- [x] 5.1 Write the failing tests first in `backend/internal/platform/mcpserver/tools_customer_test.go`.
  - Add `"get_product_photos"` to `customerToolNames` (about :322; find it with grep), in alphabetical order, and rename `TestNewMCPServer_CustomerToolsetIsExactlyTheElevenTools` (about :328) to `TestNewMCPServer_CustomerToolsetIsExactlyTheTwelveTools`.
  - Extend `newFakeBackend` (:74, :125):
    - its product list gives one product `photo_key` = 64 `c` characters;
    - `GET /api/products/{id}/photo-url` answers 200 `{"url":"https://bucket.s3.amazonaws.com/x?X-Amz-Signature=y","expires_at":"2026-12-11T15:15:00Z"}` for that product;
    - it answers 404 `{"error":"Product has no photo","code":"PRODUCT_HAS_NO_PHOTO"}` for a product without a photo, and 404 `{"error":"Product not found"}` for an unknown id.
  - Add:
    - `TestListMenu_ReportsHasPhoto`: one product has `has_photo: true`, another `false`, and the JSON has no `url` key anywhere.
    - `TestGetProductPhotos_ReturnsSignedURL`
    - `TestGetProductPhotos_NoPhotoIsEmptyList`: `{"photos":[]}`.
    - `TestGetProductPhotos_UnknownProductIsNotFound`: the tool result is an error containing "product not found".
    - `TestGetProductPhotos_DescriptionSaysChannelSendsImage`: the description contains "only when the customer asks to see a product", "sends the image" and "never write the URL".
    - `TestCustomerToolset_UploadProductPhotoIsUnknown`: copy the staff-tool-unknown test.
  - In `backend/internal/platform/mcpserver/tools_customer_test.go` or the product tools test file, add `TestUploadProductPhoto_PostsMultipartPhoto`. A fake backend asserts `POST /api/products/p1/photo` with a multipart field `photo` holding the file's bytes, from a file written to `t.TempDir()`.

  Verify: `go test ./internal/platform/mcpserver/...` fails on the missing tool and the `HasPhoto` field.
- [x] 5.2 Implement D11.
  - `menuItem.HasPhoto` and `get_product_photos` in `backend/internal/platform/mcpserver/tools_customer.go`.
  - `upload_product_photo` in `backend/internal/platform/mcpserver/tools_products.go`.

  Verify: `go test ./internal/platform/mcpserver/...` passes, including `TestNewMCPServer_CustomerToolsetIsExactlyTheTwelveTools`, `TestListMenu_OnlySellableWithOptionsFlag` and the new tests.
- [x] 5.3 Run the section checks.

  Verify: `go build ./... && make lint && go test ./... 2>&1 | tail -40` shows no failures.

## 6. Frontend (parallel-safe with §4 and §5)

- [x] 6.1 Write the failing tests first in new `frontend/lib/products/photo.test.ts` (`node:test`, `node:assert/strict`, copying `frontend/lib/products/agentAvailability.test.ts`):
  - `photoSrc` returns `/api/products/p1/photo?v=<key>` for a product with a key, and null without one.
  - `validatePhotoFile`: a 7 MB JPEG gives "La foto supera 5 MB"; `image/heic` gives "La foto debe ser JPG o PNG"; a 1 MB PNG gives null.
  - `photoErrorMessage`: each of the four codes and an unknown code map as in D12.
  - `applyPhotoChange`, with a fake `api` object that records its calls:
    - `keep` calls nothing and returns `{ ok: true }`;
    - `replace` calls `uploadPhoto(saved.id, file)` and returns `{ ok: true, product }` with the product it returned;
    - `remove` calls `removePhoto(saved.id)` and returns `{ ok: true }`;
    - an `uploadPhoto` that throws `new Error("La foto debe ser JPG o PNG")` gives `{ ok: false, product: saved, error: "La foto debe ser JPG o PNG" }`, where `product` is the saved product, so the form goes on editing it;
    - a `removePhoto` that throws gives `{ ok: false, product: saved, error }` the same way.

  Verify: `pnpm test` fails on the missing `./photo.ts` module.
- [x] 6.2 Implement the frontend's data layer.
  - New `frontend/lib/products/photo.ts`.
  - `photo_key` in `frontend/types/product.ts` and `frontend/lib/api/transform.ts`.
  - `uploadPhoto` and `removePhoto` in `frontend/lib/api/products.ts`.
  - New `frontend/app/api/products/[id]/photo/route.ts` with `GET`, `POST` and `DELETE` per D12.

  Verify: `pnpm test` passes; `pnpm lint` and `pnpm exec tsc --noEmit` pass.
- [ ] 6.3 Build the product form's photo controls.
  - `frontend/components/products/ProductForm.tsx`: the `showPhoto` prop, the Foto section, and the `PhotoChange` passed to `onSubmit`, per D12.
  - `frontend/components/products/ProductsPageClient.tsx`: `handleSubmit` calls `applyPhotoChange` after the save. On `ok: false` it sets `editingProduct` to the returned product, keeps the form open and shows the error. It passes `showPhoto={!isEdge}`. Keep this branching in `applyPhotoChange`; `handleSubmit` only acts on the result.

  Verify: `pnpm lint` and `pnpm exec tsc --noEmit` pass. Then, manually, with `make run` in `backend/` (local MinIO) and `pnpm dev`:
  - creating a product with a JPEG shows its `photo_key` in the list;
  - choosing a 7 MB file shows "La foto supera 5 MB" and sends no request (DevTools Network);
  - uploading a PDF renamed `.jpg` shows "La foto debe ser JPG o PNG", with the form still open on the saved product.
- [x] 6.4 Show the photo on the order cards.
  - `ProductCard` in `frontend/components/orders/orderTakingParts.tsx`: the `showPhoto` prop and the image per D12.
  - `showPhoto` on the desktop calls `frontend/components/orders/CreateOrderForm.tsx:1026` and `frontend/components/orders/EditOrderForm.tsx:1464` only.

  Verify: `pnpm lint` and `pnpm exec tsc --noEmit` pass. Then, manually:
  - at 1280 px width the create-order and edit-order left panels show the photo above the name;
  - at 390 px width (DevTools device mode) no card shows a photo;
  - changing a product's `photo_key` to 64 `d` characters by SQL makes its card show category, name and price with no broken-image icon.
- [x] 6.5 Run the section checks.

  Verify: `pnpm lint && pnpm test && pnpm build` succeed.

## 7. Docs

- [x] 7.1 Update `backend/docs/api/products.md`, `backend/docs/api/sync.md` and `backend/docs/mcp-server.md` as listed in design.md §7. Add a working upload example to `backend/docs/examples/curl-examples.md`:

  ```
  curl -X POST -H "Authorization: Bearer $TOKEN" -F photo=@plato.jpg $API/api/products/$ID/photo
  ```

  Verify: `grep -n "photo_key\|/photo-url\|PHOTO_TOO_LARGE" backend/docs/api/products.md` prints the new sections; `grep -n "get_product_photos\|upload_product_photo\|has_photo" backend/docs/mcp-server.md` prints three or more lines; `grep -n "product-photos" backend/docs/api/sync.md` prints the route.

## 8. Security review

- [x] 8.1 Run the security-audit skill in guidance mode (a focused review, not the full audit) over `git diff origin/main...HEAD`, against design.md's Security section. It must check:
  - the dimension check comes before any full decode;
  - every path join in `DiskStore` comes after `product.ValidPhotoKey`;
  - every new query goes through `postgres.TenantDB`;
  - the sync route's 404 is uniform;
  - the agent role cannot reach the upload or remove routes.

  Fix confirmed findings with a test each. Record the four "Needs validation" items' outcomes in design.md under "Open questions".

  Verify: every finding is fixed or recorded; `go test ./... && make lint` pass from `backend/`.

## Workflow follow-up

- Archive `agent-menu-visibility` and `encargado-follow-ups` before archiving this change, so the `customer-agent-access` deltas apply in order. Then run `openspec validate product-photos --strict`. The only expected finding is the length warning on "The agent can list what is for sale". That requirement's text comes from `agent-menu-visibility`, and a MODIFIED block can't split it, because it must keep the main spec's scenarios.
- Open the marketing-app PR: `whatsapp-agent` extracts `get_product_photos` URLs and sends them with `SendImage`, once per conversation window, keeping them out of logs. Add a contract-test entry.
- Release `cloud/v*`, then `edge/v*`.
