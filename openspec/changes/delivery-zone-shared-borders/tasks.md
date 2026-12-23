# Tasks

Backend commands run from `backend/`, frontend commands from `frontend/`. Limits, messages, signatures and file lists are in design.md. Acceptance tests need Docker running.

## Reference data

Shapes used by the tests of §1, §2 and §3. A box is `lng min..max, lat min..max`, as a closed five-position ring.

- **Centro:** box -74.10..-74.06, 4.58..4.62. `centroPolygon` in `delivery_zone_service_test.go` is Centro **with a hole**, box -74.085..-74.075, 4.595..4.605.
- **Half:** box -74.08..-74.04, 4.58..4.62 (`overlapPolygon` in the same file). It shares 9881781 m² with Centro without the hole.
- **Este:** box -74.06..-74.02, 4.58..4.62. It touches Centro along lng -74.06 and shares 0 m².
- **Inside:** box -74.09..-74.08, 4.59..4.60, fully inside Centro.
- **Two parts:** a MultiPolygon of box -74.30..-74.28, 4.58..4.60 and Half.
- **Small sliver:** box -74.0600005..-74.02, 4.58..4.59, about 62 m² with Centro. **Large sliver:** box -74.060005..-74.02, 4.58..4.59, about 618 m².
- **Combs:** each is one ring of 150 teeth, 0.0001 wide, every 0.0002.
  - Vertical: start at `[-74.10,4.57]`; for i = 0..149 with x = -74.10 + 0.0002·i, add `[x,4.58]`, `[x,4.62]`, `[x+0.0001,4.62]`, `[x+0.0001,4.58]`; add `[-74.0701,4.57]` and close.
  - Horizontal: start at `[-74.11,4.585]`; for i = 0..149 with y = 4.585 + 0.0002·i, add `[-74.105,y]`, `[-74.06,y]`, `[-74.06,y+0.0001]`, `[-74.105,y+0.0001]`; add `[-74.11,4.6149]` and close.
- **Circle of N positions:** `[-74.30 + 0.01·cos(a), 4.60 + 0.01·sin(a)]` with a = 2πk/(N-1) for k = 0..N-2, then the first position again.
- **Marinilla**, the production zone (43 distinct pins and the closing one):

  ```json
  [[-75.351595,6.171173],[-75.351595,6.175903],[-75.350217,6.176417],[-75.349797,6.177228],[-75.349787,6.185093],[-75.346819,6.185093],[-75.346394,6.183827],[-75.34499,6.183122],[-75.344312,6.181741],[-75.341415,6.181497],[-75.340892,6.180114],[-75.340209,6.179722],[-75.337272,6.179467],[-75.332476,6.17982],[-75.331787,6.180576],[-75.331694,6.183297],[-75.328772,6.183297],[-75.328234,6.181921],[-75.32675,6.181263],[-75.32675,6.178413],[-75.329782,6.178168],[-75.330354,6.177188],[-75.330096,6.174825],[-75.329375,6.174346],[-75.32675,6.174303],[-75.32675,6.171386],[-75.328135,6.170852],[-75.328777,6.169421],[-75.331594,6.16913],[-75.332447,6.167584],[-75.33662,6.167547],[-75.337278,6.16717],[-75.337802,6.165783],[-75.342559,6.165783],[-75.342559,6.170483],[-75.341103,6.171129],[-75.34082,6.172056],[-75.342415,6.173143],[-75.342875,6.174356],[-75.343534,6.174734],[-75.346178,6.174494],[-75.346596,6.1738],[-75.346641,6.171173],[-75.351595,6.171173]]
  ```

- **Marinilla's neighbor:** Marinilla's positions 18 to 25 (zero-based, `[-75.32675,6.181263]` to `[-75.32675,6.171386]`), then `[-75.318,6.171]`, `[-75.318,6.1815]`, closed. It shares 0 m² with Marinilla.

## 1. Overlap rule and persistence (backend)

The backend does not compile between 1.1 and 1.5. Do the whole section in one session: the Stop hook runs `go build ./...` and the tests.

- [x] 1.1 Create `backend/internal/domain/service/delivery_zone_service_overlap_test.go` with the helper `newZoneService` (design §1) and the tests below, written against the new constructor and `LockAndListActive`. Verify: `go test ./internal/domain/service -run TestDeliveryZoneService_Overlap` fails because `LockAndListActive` and the two-argument constructor do not exist.
  - `TestDeliveryZoneService_Overlap_Create`, table with Centro without the hole active: Este is allowed; Half is refused with `DELIVERY_ZONE_OVERLAP`, the message containing `"Centro"` and `9881781 m²`; Inside is refused; Two parts is refused; the small sliver is allowed; the large sliver is refused; Half created inactive is allowed. With `centroPolygon` active: a box exactly filling its hole is allowed. With a stored neighbor whose boundary is `{"type":"Point","coordinates":[0,0]}`: Half is allowed.
  - `TestDeliveryZoneService_Overlap_CreateNextToMarinilla`: Marinilla's neighbor is allowed while Marinilla is active.
  - `TestDeliveryZoneService_Overlap_Update`, table: redrawing Este as Half next to an active Centro is refused and the repository's `Update` is not called; activating an inactive Half is refused; an active Half already overlapping Centro accepts a new fee sent with its unchanged boundary; the same zone accepts being deactivated; a zone is never compared with itself.
  - `TestDeliveryZoneService_Overlap_Limits`: a circle of 2000 positions is accepted; one of 2001 is refused with `DELIVERY_ZONE_INVALID_BOUNDARY`; the horizontal comb is refused with `DELIVERY_ZONE_INVALID_BOUNDARY` while the vertical one is active; a stored circle of 2001 positions still answers `Check` at lat 4.60, lng -74.30 as deliverable, and accepts an update of only its fee.
- [x] 1.2 Add `LockAndListActive` to `backend/internal/domain/ports/delivery_zone_repository.go`, run `make generate-mocks`, and implement it in `backend/internal/platform/postgres/repository/delivery_zone_repository.go`. Verify: `backend/internal/domain/ports/mocks/mock_DeliveryZoneRepository.go` contains `LockAndListActive`, and `go build ./internal/platform/postgres/...` succeeds.
- [x] 1.3 Add `CodeOverlap` and `NewOverlapError` in `backend/internal/domain/aggregate/delivery_zone/error/error.go`, and `maxBoundaryPositions` with `parseNewBoundary` in `backend/internal/domain/aggregate/delivery_zone/delivery_zone.go`. Verify: `go build ./internal/domain/aggregate/...` succeeds.
- [x] 1.4 Create `backend/internal/domain/aggregate/delivery_zone/overlap.go` with `OverlapArea`, `CheckOverlap` and `SameBoundary` as in design D1 and D2. Verify: `go vet ./internal/domain/aggregate/...` succeeds.
- [x] 1.5 Change `backend/internal/domain/service/delivery_zone_service.go` to the two-argument constructor and the checks of design D3 and D4. Pass the unit of work at `backend/internal/bootstrap/cloud.go:417` and `backend/test/acceptance/sync/delivery_orders_test.go:100`. Replace `NewDeliveryZoneService(repo)` by `newZoneService(repo)` in `backend/internal/domain/service/delivery_zone_service_test.go` and `backend/internal/domain/service/delivery_zone_service_fee_test.go`. The user authorized these edits to the three existing test files; change nothing else in them. Verify: `go build ./... && go vet ./...` succeeds, `go test ./internal/domain/service -run TestDeliveryZoneService` passes, `git diff` of the three test files shows only those replacements, and `make lint` and `make test` pass.

## 2. HTTP, MCP and docs

- [x] 2.1 Create `backend/test/acceptance/deliveries/zone_overlap_test.go` with the tests below. Verify: `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test -v -count=1 ./test/acceptance/deliveries/... -run TestCloud_Zone` fails only in `TestCloud_ZoneBodyTooLarge`, whose error is the name one instead of `Invalid request body`; the other four pass, since §1 built what they check.
  - `TestCloud_ZoneOverlapIsRefused`, with Centro active: creating Half returns 400 `DELIVERY_ZONE_OVERLAP` naming "Centro", and the list still has one zone; creating Este returns 201, and redrawing it as Half returns the same code and leaves its previous boundary; creating Half inactive returns 201, activating it returns 400 with the same code, and it stays inactive.
  - `TestCloud_ZoneOverlapIsPerOrganization`: a second `seedRestaurant` creates Centro's boundary with 201.
  - `TestCloud_ZoneOverlapConcurrentCreates`: simultaneous creates of Centro and Half give one 201 and one 400 `DELIVERY_ZONE_OVERLAP`, and the list has one zone.
  - `TestCloud_ZoneOverlapAgentIsRefused`: with Centro active, an `agent` token gets 403 creating Half and the body does not contain "Centro".
  - `TestCloud_ZoneBodyTooLarge`: a create whose name is 600 KiB long returns 400 with the error `Invalid request body`, and the list is empty.
- [x] 2.2 Cap the body in `CreateHandler` and `UpdateHandler` of `backend/internal/platform/handler/delivery_zone_handler.go`. Verify: the command of 2.1 shows its five tests passing, and `DB_HOST= RUN_ACCEPTANCE_TESTS=true go test -count=1 ./test/acceptance/sync/... ./test/acceptance/deliveries/...` passes.
- [x] 2.3 Extend the two tool descriptions in `backend/internal/platform/mcpserver/tools_delivery_zones.go`. Verify: `go test ./internal/platform/mcpserver/...` passes.
- [x] 2.4 Update `backend/docs/api/delivery-zones.md`, `backend/docs/mcp-server.md` and `backend/docs/examples/curl-examples.md` as listed in design §2. Verify: `grep -n "DELIVERY_ZONE_OVERLAP" docs/api/delivery-zones.md docs/examples/curl-examples.md` finds both files, `grep -n "2000\|512" docs/api/delivery-zones.md` shows both limits, and `make lint` and `make test` pass.

## 3. Frontend geometry (parallel-safe with §1 and §2, in its own worktree)

In a shared checkout, §1's unfinished Go code would trip the Stop hook of this section's session.

- [x] 3.1 Create `frontend/lib/deliveryZones/overlap.test.ts` and `frontend/lib/deliveryZones/borderTrace.test.ts`, and add two tests to `frontend/lib/deliveryZones/geojson.test.ts`. Verify: `pnpm test` fails because `overlap.ts`, `borderTrace.ts` and the new `geojson.ts` functions do not exist.
  - `overlap.test.ts`, against Centro without the hole, areas within 1 m²: Half 9881781, Este 0, slivers about 62 and 618; a box filling the hole of Centro with the hole is 0; Marinilla and its neighbor are 0; the trapezoids of Half cover lng -74.08..-74.06 and lat 4.58..4.62; the two combs return `null`; `findOverlaps` ignores inactive zones and the edited zone; `overlapBlocksSave` is true for a new, a redrawn and an activated overlapping zone, and false for an unchanged active zone, an inactive draft and no overlaps.
  - `borderTrace.test.ts`, on Marinilla: pins 18 and 25 give the 8 pins between them with identical coordinates; picking them in reverse gives the same pins reversed; `switchSide` gives the 37 pins of the other way, a second `switchSide` returns to the 8, and it does nothing once a corner exists; pins 41 and 1 give a path through the ring's first position; closing 18 to 25 with corners `[-75.318,6.171]` and `[-75.318,6.1815]` gives Marinilla's neighbor.
  - `borderTrace.test.ts`, shared pins, with Centro and Este: `borderPins` gives 6 pins, the two on lng -74.06 with two rings each; from `[-74.10,4.58]` (Centro only) to the shared `[-74.06,4.58]` is accepted; between the two shared pins there are three sides, the direct one first, then Centro's, then Este's.
  - `borderTrace.test.ts`, errors: a pin of another zone, and one of Centro's hole after one of its outer ring, give the "otro borde" text; the same pin twice gives its text; closing without corners, and with the first pin as the only corner, give `Agrega al menos una esquina.`; a self-crossing shape gives its text; a corner equal to the previous position is ignored; `undoCorner` removes the last corner; during `corners`, `pickPin` adds the pin's exact position as a corner.
  - `geojson.test.ts`: "reports a boundary over 2000 positions" (the 2000 circle gives `null`, the 2001 one gives the D8 text, and `parseBoundary` still accepts it); "tells whether a boundary changed" (no original, same boundary, moved pin).
- [x] 3.2 Add `MAX_BOUNDARY_POSITIONS`, `boundarySizeError` and `boundaryChanged` to `frontend/lib/deliveryZones/geojson.ts`. Verify: the `geojson.test.ts` cases pass in `pnpm test`.
- [x] 3.3 Create `frontend/lib/deliveryZones/overlap.ts`. Verify: the `overlap.test.ts` cases pass in `pnpm test`.
- [x] 3.4 Create `frontend/lib/deliveryZones/borderTrace.ts`. Verify: `pnpm test`, `pnpm lint` and `pnpm exec tsc --noEmit` pass.

## 4. Map editor

The rules behind the screen are tested in §3. This section wires them, so its tasks check types and lint, and 4.4 checks the behavior.

- [x] 4.1 In `frontend/components/delivery-zones/ZoneMap.tsx`, set `snapIgnore: false` on the read-only zones, emit with `toGeoJSON(false)`, and add the `overlaps` layer group. Pass `overlaps` from `frontend/components/delivery-zones/DeliveryZonesPageClient.tsx`. Verify: `pnpm exec tsc --noEmit` and `pnpm lint` pass.
- [x] 4.2 Add the overlap notice, `sizeError` and `saveBlocked` to `frontend/components/delivery-zones/ZoneEditor.tsx` and `frontend/components/delivery-zones/DeliveryZonesPageClient.tsx`, send the boundary on update only when it changed, and show the Spanish text for `DELIVERY_ZONE_OVERLAP` on save and on toggle. Verify: `pnpm exec tsc --noEmit` and `pnpm lint` pass.
- [x] 4.3 Add the border trace to `ZoneMap.tsx`, `ZoneEditor.tsx` and `DeliveryZonesPageClient.tsx` (same folder) as in design D6 and §4. Verify: `pnpm exec tsc --noEmit`, `pnpm lint`, `pnpm test` and `pnpm build` pass.
- [ ] 4.4 Check the editor by hand in a browser.
  - Backend: `ADMIN_API_KEY=test-admin-key make sync-up` from `backend/` (cloud on `http://localhost:8080`). The migrations create the organization `laguna-escondida`, on the `full` plan.
  - Admin user: `POST http://localhost:8080/api/users` with header `X-API-Key: test-admin-key` and body `{"organization":"laguna-escondida","username":"zonas","name":"Zonas","email":"zonas@example.com","password":"securepassword123","role_ids":[2]}`.
  - Frontend: `NEXT_PUBLIC_API_URL=http://localhost:8080/api pnpm dev` from `frontend/`. Sign in and open `/deliveries?tab=zonas`. Create "Marinilla" by pasting its ring as a Polygon.
  - Verify, with a screenshot of each: reusing the east side with two corners creates a zone whose shared coordinates equal Marinilla's in `GET /api/delivery-zones`; "Cambiar de lado" shows the other way around; with both zones saved, a third zone can start from a pin they share; "Aplicar al mapa" is disabled while tracing; a pin dragged near a Marinilla pin and dropped lands on the same coordinates; a pin dragged into Marinilla paints red, names it and disables saving; dragging it out clears all three; marking the zone inactive enables saving; activating it from its card shows the Spanish error; pasting a circle of 2001 positions keeps it on the map, shows the size error and disables saving.

## 5. Security review

- [ ] 5.1 Run the security-audit skill in guidance mode over this change's diff against design.md's Security section, including the existing HTML tooltip of item 4. Verify: confirmed findings are fixed with a test, and design.md records the result of each item and of the "needs validation" note.

## Workflow follow-up

- Before implementing, run the spec-readiness skill on this change and fix every blocking question.
