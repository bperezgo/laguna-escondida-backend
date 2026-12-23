# Design

## Context

See proposal.md for the motivation. What shapes the approach:

- `frontend/components/delivery-zones/ZoneMap.tsx` already draws and edits polygons with Leaflet 1.9.4 and `@geoman-io/leaflet-geoman-free` 2.20.0. Other zones are drawn with `pmIgnore: true`, and Geoman's `_createSnapList` skips those layers unless `snapIgnore === false`, so nothing snaps to them today.
- Following a border between two points (`autoTrace`) and moving shared pins together (`pinning`) are Geoman Pro features.
- `layer.toGeoJSON()` rounds to 6 decimals (about 11 cm) by default.
- `findContainingZone` picks the oldest active zone on overlap. That stays, for zones that already overlap.
- Zones exist only in the cloud. There is no PostGIS and no geometry library in either app.
- Geometry checks were tried on the production "Marinilla" zone (44 positions, 3.4 km²): a neighbor reusing 8 of its pins measures 0 m² of overlap; the same neighbor with every shared pin moved by 5e-7 degrees measured up to 81 m² along 1.76 km of border.

## Goals / Non-Goals

**Goals:**
- The same overlap answer in the browser and the API, from the same algorithm.
- No new dependency in either app.
- Border tracing as pure functions, testable without a map.

**Non-Goals:**
- A general geometry library (union, difference, buffering).
- Rejecting self-crossing boundaries in the API. The editor refuses them; the API keeps today's rules.

## Decisions

### D1 — Overlap area by vertical slabs

Cut the shared bounding box into vertical slabs at every pin and every crossing of two sides. Inside a slab no sides cross, so the shared height is linear in x and `width × shared height at the slab's middle` is exact.

Steps, for zones A and B:

1. Bounding box of each zone from its outer rings. `x0,x1,y0,y1` = their intersection. If `x0 >= x1` or `y0 >= y1`, the area is 0.
2. Sides = every consecutive pair of positions of every ring of A and B.
3. Breakpoints = `x0`, `x1`, every position's x strictly between them, and the x of every crossing between any two sides (A–A and B–B pairs included), strictly between them. Crossing: `d = (q-p)×(s-r)`; skip when `d == 0`; accept when both parameters are in `[0,1]`.
4. If the breakpoints collected exceed **20 000** (counted before removing duplicates), stop with the "too complex" error.
5. Sort the breakpoints and drop exact duplicates. For each consecutive pair `l < r`, with `m = (l+r)/2`:
   - ring intervals: the y at `m` of every side with one end `> m` and the other not, sorted and paired;
   - polygon = outer ring's intervals minus each hole's; zone = union of its polygons' intervals. This matches `Aggregate.Contains`;
   - shared = intersection of A's and B's intervals; add `(r-l) × total length`.
   - each step sorts or walks its list once per slab, so a zone of many parts or holes costs no more than one ring with as many sides;
   - add the sides the line at `m` meets, of both zones, to a running total. Over **10 000 000**, stop with the same "too complex" error. A real zone meets a few sides per slab.
6. Square meters = area in square degrees × `111320² × cos(radians((y0+y1)/2))`.

Coordinates are used as given (`x` = longitude, `y` = latitude). Zones crossing the 180° meridian are not supported, as today.

*Alternatives:* `polyclip-ts` in the browser plus a Go geometry library would be two implementations that can disagree near a shared border, plus two dependencies. PostGIS would need an extension in every environment and test container. A pin-in-polygon test misses zones that cross without containing each other's pins.

### D2 — Tolerance of 100 m²

Overlap counts only when the area is **greater than 100 m²**. Borders built in the editor share exact coordinates and measure 0, so the tolerance is for coordinates rounded elsewhere. 100 m² covers that for borders up to about 1.8 km. A longer border rounded by hand can be refused; the message states the area, and reusing the neighbor's exact pins solves it. Within the tolerance the oldest zone still wins, so the check and the order agree.

### D3 — When the API checks

- Create: when the new zone is active.
- Update: when the resulting zone is active **and** it was inactive or its parsed polygons differ (`reflect.DeepEqual`) from the stored ones. A caller may send an unchanged boundary, so presence of the field is not a signal. The editor sends the boundary only when it changed, so a stored zone over the size limit can still be renamed or repriced.
- Never on delete, deactivation, or a name, fee or rate change.

The zone is compared with every other active zone, oldest first; the first one over the tolerance is reported. A stored neighbor that no longer validates is skipped, as `findContainingZone` does.

### D4 — One writer per organization

`Create` and `Update` run inside `ports.UnitOfWork` and start with a new repository method that takes `pg_advisory_xact_lock(hashtext("delivery_zones:" + orgID))` and returns the active zones, like `ReservationRepository.LockDayAndCountGuests`. `Update` reads the zone **after** the lock, because it writes the whole row and a stale read could restore an old boundary. Validation in `Create` runs before the transaction. A database exclusion constraint is not possible without PostGIS.

### D5 — Errors

All are `400` through the existing `RespondError`.

| Case | Code | Message |
|---|---|---|
| Overlap | `DELIVERY_ZONE_OVERLAP` | `the zone overlaps the active zone "<name>" by <n> m²; active zones cannot overlap` (`<n>` rounded to an integer) |
| Over 2000 positions | `DELIVERY_ZONE_INVALID_BOUNDARY` | existing prefix + `at most 2000 positions are allowed` |
| Over 20 000 breakpoints, or 10 000 000 sides met | `DELIVERY_ZONE_INVALID_BOUNDARY` | existing prefix + `the outline is too complex to compare with the other zones` |
| Body over 512 KiB | none | `Invalid request body` (existing) |

The 2000 limit applies only to a boundary arriving in a request. Stored zones are read without it, so an existing larger zone keeps delivering.

### D6 — Border tracing is our own step, before Geoman

Seeding a Geoman drawing with existing points needs its private `_createVertex`, `_layer` and `_otherSnapLayers`, which an update can break. Instead, tracing is a small state machine in `frontend/lib/deliveryZones/borderTrace.ts`, and the map only renders it and forwards clicks. On close, the boundary enters the editor through the existing `onBoundaryImport` path (`revision + 1`) and Geoman edits it as usual.

```
 start --pin--> end --pin (same ring)--> corners --close--> normal editing
                                          |  ^
                                          +--+ corner / undo / switch side
```

- Pins of every other zone are offered, active or not, including holes' pins.
- Zones that share a border have pins at identical coordinates. The map shows **one pin per position**, which carries every ring it belongs to.
- The second pin must share at least one ring with the first and be at a different position.
- The candidate sides are both ways around every ring the two pins share, without repeating identical paths, sorted by length (longitude scaled by `cos(latitude of the first pin)`). On a tie, the older zone goes first, then the ring's own direction. The first candidate is proposed and "Cambiar de lado" moves to the next one, returning to the first after the last. With one unshared ring that is exactly two sides.
- Switching side is available only with zero corners.
- A corner equal to the last position of the path is ignored, so a double click adds one corner.
- A click on any zone's pin during `corners` adds a corner with that pin's exact coordinates; a click elsewhere adds the clicked point.
- Closing first drops trailing corners equal to the first position of the border. If no corner remains, or the ring has fewer than three distinct positions, it is refused with `Agrega al menos una esquina.` It is refused as self-crossing when two non-adjacent sides touch or cross, or when its area is 0.
- While tracing, "Aplicar al mapa" is disabled, so a pasted GeoJSON cannot replace the shape halfway.
- The trace error clears on the next accepted pin, corner, undo or side switch, and on closing or cancelling.

| Step | Buttons shown |
|---|---|
| `start`, `end` | `Cancelar borde` |
| `corners` | `Cambiar de lado` (disabled with a corner or a single side), `Deshacer esquina` (disabled without corners), `Cerrar zona`, `Cancelar borde` |
- Tracing is offered only for a new zone with no boundary drawn yet. Cancelling the trace returns to the empty new zone.

### D7 — Snapping and exact coordinates

Other zones' layers keep `pmIgnore: true` and gain `snapIgnore: false`. `emitBoundary` calls `layer.toGeoJSON(false)`, so nothing is rounded. Geoman's default snap distance (20 px) and its ALT key to disable snapping are kept.

### D8 — Overlap in the editor

`DeliveryZonesPageClient` computes the overlaps with `useMemo` when the draft's boundary or active flag, or the zones, change. Geoman emits a boundary at the end of a drag, so it does not run on every mouse move. The slabs also give the shared region as trapezoids, which the map paints without outline.

Saving is blocked only when D3 would refuse it: the draft is active, there is an overlap, and the zone is new, was inactive, or its boundary changed. Otherwise the red area and notice are shown and saving stays enabled. If the breakpoint limit is hit in the browser, no overlap is shown and the API decides.

A boundary over 2000 positions, whether drawn, traced or pasted, stays on the map: the editor shows its error and disables saving. `parseBoundary` and `validateBoundary` do not apply the limit, because `emitBoundary` turns a parse failure into an empty boundary and the drawing would vanish. A stored zone over the limit whose boundary is unchanged can be saved.

UI texts:

| Where | Text |
|---|---|
| Start button | `Usar borde de otra zona` |
| Step `start` | `Haz clic en el pin donde empieza el lado compartido.` |
| Step `end` | `Ahora haz clic en el pin donde termina, en el mismo borde.` |
| Step `corners` | `Haz clic en el mapa para agregar las demás esquinas y cierra la zona.` |
| Buttons | `Cambiar de lado` · `Deshacer esquina` · `Cerrar zona` · `Cancelar borde` |
| Pin of another ring | `Ese pin es de otro borde. Elige uno del mismo borde.` |
| Same pin twice | `Elige un pin distinto al primero.` |
| Close without corners | `Agrega al menos una esquina.` |
| Self-crossing | `El contorno se cruza a sí mismo. Deshaz la última esquina o cambia de lado.` |
| Overlap notice | `Se cruza con: <names joined by ", ">. Las zonas activas no pueden cruzarse.` |
| API overlap error | `La zona se cruza con otra zona activa. Corrige el área antes de activarla.` |
| Over 2000 positions | `La zona tiene demasiados puntos (máximo 2000)` |

## Implementation Map

### §1 Overlap rule and persistence (backend)

- **Create** `backend/internal/domain/aggregate/delivery_zone/overlap.go` (package and types from `delivery_zone.go`):
  - `const maxOverlapArea = 100.0`, `const maxOverlapBreakpoints = 20000`, `const metersPerDegree = 111320.0`
  - `func (a *Aggregate) OverlapArea(other *Aggregate) (float64, error)` — D1, in m²; ignores the active flags
  - `func (a *Aggregate) CheckOverlap(others []*Aggregate) error` — skips `other.id == a.id`; first area `> maxOverlapArea` returns `NewOverlapError(other.name, area)`
  - `func (a *Aggregate) SameBoundary(other *Aggregate) bool` — `reflect.DeepEqual(a.polygons, other.polygons)`
- **Edit** `backend/internal/domain/aggregate/delivery_zone/delivery_zone.go`: `const maxBoundaryPositions = 2000`; add `func parseNewBoundary(raw json.RawMessage) ([]polygon, error)` (calls `parseBoundary`, then counts positions of all rings) and use it in `NewAggregateFromCreateRequest` and `Update`; `NewAggregateFromDTO` keeps `parseBoundary`.
- **Edit** `backend/internal/domain/aggregate/delivery_zone/error/error.go`: `CodeOverlap DeliveryZoneErrorCode = "DELIVERY_ZONE_OVERLAP"`; `func NewOverlapError(zoneName string, area float64) *baseError.BaseError`.
- **Edit** `backend/internal/domain/ports/delivery_zone_repository.go`: add to `DeliveryZoneRepository`
  `LockAndListActive(ctx context.Context) ([]*dto.DeliveryZone, error)` — "serializes zone writes of the organization until the transaction ends; call inside a UnitOfWork". `DeliveryZoneFinder` is unchanged. Run `make generate-mocks` from `backend/`.
- **Edit** `backend/internal/domain/service/delivery_zone_service.go`: `func NewDeliveryZoneService(repo ports.DeliveryZoneRepository, uow ports.UnitOfWork) *DeliveryZoneService`; `Create` and `Update` per D3 and D4. Domain errors and `ErrDeliveryZoneNotFound` are returned as they are; repository errors keep the `ErrDeliveryZoneOperation` wrap.
- **Edit, mechanical, authorized by the user** — replace `NewDeliveryZoneService(repo)` by `newZoneService(repo)` with no assertion touched: `backend/internal/domain/service/delivery_zone_service_test.go`, `backend/internal/domain/service/delivery_zone_service_fee_test.go`.
- **Create** `backend/internal/domain/service/delivery_zone_service_overlap_test.go` (copy the style of `delivery_zone_service_test.go`; reuse its `zoneDTO`, `requireBaseErrorCode`, `centroPolygon`, `overlapPolygon`). It holds the helper:
  `func newZoneService(repo *mocks.MockDeliveryZoneRepository) *DeliveryZoneService` — registers `repo.EXPECT().LockAndListActive(mock.Anything).Return(nil, nil).Maybe()` and passes `passthroughUnitOfWork{}` (defined in `backend/internal/domain/service/user_service_test.go:25`). Overlap tests call `NewDeliveryZoneService(repo, passthroughUnitOfWork{})` directly and set their own expectation.
- **Edit** `backend/internal/platform/postgres/repository/delivery_zone_repository.go`: `LockAndListActive`; copy the lock from `reservation_repository.go` (`LockDayAndCountGuests`), key `"delivery_zones:" + orgID`, then return `r.ListActive(ctx)`.
  - Found while implementing 2.1: `deliveryZoneModel.Active` drops its `default:true` GORM tag. With it, GORM left `false` out of the insert and the column default stored an inactive new zone as active, skipping the overlap check. The database default is unchanged.
- **Edit** `backend/internal/bootstrap/cloud.go:417`: `service.NewDeliveryZoneService(c.deliveryZoneRepo, c.unitOfWork)`.
- **Edit, mechanical, authorized by the user** — `backend/test/acceptance/sync/delivery_orders_test.go:100`, that line only: `service.NewDeliveryZoneService(zoneRepo, postgres.NewUnitOfWork(db))`.

### §2 HTTP, MCP and docs

- **Edit** `backend/internal/platform/handler/delivery_zone_handler.go`: `const maxDeliveryZoneBodyBytes = 512 * 1024`; in `CreateHandler` and `UpdateHandler`, before `ShouldBindJSON`, `c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDeliveryZoneBodyBytes)` (as in `invoice_note_handler.go:75`).
- **Edit** `backend/internal/platform/mcpserver/tools_delivery_zones.go`: append to the descriptions of `create_delivery_zone` and `update_delivery_zone`: ` Active zones cannot overlap: to put a zone next to another, copy the neighbor's exact positions from list_delivery_zones along the shared side.`
- **Create** `backend/test/acceptance/deliveries/zone_overlap_test.go` (copy `delivery_fee_test.go`; use `newFeeFixture`, `centroBoundary`, `f.c.post`, `f.c.do`, `seedRestaurant`).
- **Edit** `backend/docs/api/delivery-zones.md`: a "Zones do not overlap" section, the limits, the error row and an example for Create and Update, and the "Check a Point" sentence about several zones. **Edit** `backend/docs/mcp-server.md:154`: the same rule in one sentence. **Edit** `backend/docs/examples/curl-examples.md`, "Delivery Zones (cloud only)" (line 1050): a create that overlaps and its `400` response.

### §3 Frontend geometry

`Position`, `ZoneBoundary` and `DeliveryZone` come from `frontend/types/deliveryZone.ts`: `import type { … } from "@/types/deliveryZone"`, as `geojson.ts` does.

- **Create** `frontend/lib/deliveryZones/overlap.ts` (style of `geojson.ts`; import `./geojson.ts` with its extension, as the node test runner needs):
  - `export const MAX_OVERLAP_AREA_M2 = 100`
  - `export interface ZoneOverlap { zoneId: string; zoneName: string; areaM2: number; shape: Position[][] }` — `shape` is a list of closed trapezoid rings
  - `export function overlapOf(a: ZoneBoundary, b: ZoneBoundary): { areaM2: number; shape: Position[][] } | null` — `null` over the breakpoint limit. Each interval bound keeps the side it came from, so a trapezoid's corners are those sides evaluated at `l` and `r`
  - `export function findOverlaps(zones: DeliveryZone[], zoneId: string | null, boundary: ZoneBoundary): ZoneOverlap[]` — active zones only, excluding `zoneId`, over the tolerance
  - `export function overlapBlocksSave(original: DeliveryZone | null, boundary: ZoneBoundary, active: boolean, overlaps: ZoneOverlap[]): boolean` — D8; uses `boundaryChanged`
- **Create** `frontend/lib/deliveryZones/borderTrace.ts`:
  - `export interface RingRef { zoneId: string; polygon: number; ring: number; index: number }`
  - `export interface BorderPin { position: Position; refs: RingRef[] }` — one per distinct position
  - `export type BorderTrace = { step: "start" } | { step: "end"; start: BorderPin } | { step: "corners"; start: BorderPin; end: BorderPin; sides: Position[][]; side: number; corners: Position[] }`
  - `export type TraceResult = { ok: true; trace: BorderTrace } | { ok: false; error: string }`
  - `export function borderPins(zones: DeliveryZone[]): BorderPin[]` — grouped by exact coordinates, in zone order, without each ring's repeated closing position
  - `export function pickPin(trace: BorderTrace, pin: BorderPin, zones: DeliveryZone[]): TraceResult` — moves `start` to `end` and `end` to `corners`; in `corners` it adds `pin.position` as a corner
  - `export function switchSide(trace: BorderTrace): BorderTrace` — `side = (side + 1) % sides.length`; unchanged unless `corners` is empty
  - `export function addCorner(trace: BorderTrace, position: Position): BorderTrace` and `export function undoCorner(trace: BorderTrace): BorderTrace` — unchanged outside `corners`
  - `export function tracePath(trace: BorderTrace): Position[]` — what the map draws: empty at `start`, the start pin at `end`, the side plus the corners at `corners`
  - `export function closeTrace(trace: BorderTrace): { ok: true; boundary: ZoneBoundary } | { ok: false; error: string }` — ring = side, corners, first position of the side
  - every side runs from the start pin to the end pin, both included
- **Edit** `frontend/lib/deliveryZones/geojson.ts`: `export const MAX_BOUNDARY_POSITIONS = 2000`; `export function boundarySizeError(boundary: ZoneBoundary): string | null` (positions of all rings, closing ones included; D8 text); `export function boundaryChanged(original: DeliveryZone | null, boundary: ZoneBoundary): boolean` (true without an original; otherwise compares `JSON.stringify`). `parseBoundary` and `validateBoundary` are unchanged.
- **Create** `frontend/lib/deliveryZones/overlap.test.ts` and `frontend/lib/deliveryZones/borderTrace.test.ts` (copy `geojson.test.ts`). **Edit** `frontend/lib/deliveryZones/geojson.test.ts`: add two tests, without touching the existing ones.

### §4 Map editor

- **Edit** `frontend/components/delivery-zones/ZoneMap.tsx`:
  - new props `trace: BorderTrace | null`, `onTracePin: (pin: BorderPin) => void`, `onTracePoint: (position: Position) => void`, `overlaps: ZoneOverlap[]`; handlers go through `callbacksRef`
  - read-only zones: `snapIgnore: false`; `emitBoundary`: `layer.toGeoJSON(false)`
  - `editKey` is `null` while `trace` is set, so Geoman's toolbar is hidden
  - the map's click handler gets a first branch: while tracing, call `onTracePoint([lng, lat])` and return. The handler is bound once, so tracing reaches it through a new `isTracingRef`, updated next to `isEditingRef`
  - a trace layer group: pins from `borderPins(zones)` as `L.circleMarker` (radius 5, `pmIgnore: true`, `bubblingMouseEvents: false`), the chosen start and end pins with radius 8, and the path so far as an `L.polyline` (`tracePath`) in `editingStyle()` colors, `interactive: false`, `pmIgnore: true`, so Geoman neither counts it as a drawn layer nor snaps to it
  - an overlap layer group: one `L.polygon` per trapezoid, `stroke: false`, `fillColor: "#dc2626"`, `fillOpacity: 0.5`, `interactive: false`, `pmIgnore: true`
- **Edit** `frontend/components/delivery-zones/ZoneEditor.tsx`: new props `trace`, `traceError: string`, `onTraceStart`, `onTraceSwitchSide`, `onTraceUndo`, `onTraceClose`, `onTraceCancel`, `canTrace: boolean`, `overlaps`, `sizeError: string`, `saveBlocked: boolean`; texts from D8, buttons per step from D6. The start button shows when `canTrace && isNew && !boundary && !trace`. "Crear zona"/"Guardar" is also disabled while tracing or when `saveBlocked`. "Aplicar al mapa" is also disabled while tracing.
- **Edit** `frontend/components/delivery-zones/DeliveryZonesPageClient.tsx`: holds `trace` and `traceError`; clears both on `startCreate`, `startEdit`, cancel and save; on close, sets the boundary with `revision + 1`; computes `overlaps`, `sizeError` (`boundarySizeError`, only when `boundaryChanged`) and `saveBlocked` (`overlapBlocksSave` or a size error); passes `canTrace = zones.length > 0`; on update, sends `boundary` only when `boundaryChanged`; shows the D8 text when an `ApiError` (`frontend/lib/api/config.ts`) has `body.code === "DELIVERY_ZONE_OVERLAP"`, on save and on toggle. The two proxy routes already forward `code`.

## Security

Read against DATA-ISOLATION-AND-LIFECYCLE.md, RESOURCE-EXHAUSTION-AND-AVAILABILITY.md, CLIENT-SIDE.md and AI-AND-LLM.md.

1. **Zone writes now read and name other zones** (tenant scoping).
   - *Lower-trust principal:* an admin or manager of another organization. *Input:* the boundary.
   - *Control:* `LockAndListActive` reads through `postgres.TenantDB`, which filters by the organization in the authenticated context and fails without one. The lock key includes the organization id.
   - *Protected resource:* other organizations' zone names and areas. *If it fails:* probing boundaries would reveal another restaurant's delivery areas, and one restaurant could block another's zones.
   - *Attack classes:* missing tenant enforcement, cross-tenant oracle through error messages.
2. **Work proportional to the boundary's size** (availability).
   - *Lower-trust principal:* an authenticated admin or manager, or an MCP client with such an account. *Input:* a large or zigzagging boundary.
   - *Control:* body cap in `DeliveryZoneHandler`, 2000 positions in `parseNewBoundary`, 20 000 breakpoints and 10 000 000 sides met in `OverlapArea`. Permissions are checked before the body is read, by the existing route middleware.
   - *Protected resource:* the shared API process and database connections. *If it fails:* one account could hold a CPU core and a connection, slowing every organization.
   - *Residual:* the number of zones per organization is not limited, so total work grows with it. Accepted: it needs an authorized account, and each comparison is bounded.
   - *Attack classes:* algorithmic amplification, unbounded accumulation while holding a lock.
3. **Two concurrent writes** (business invariant). *Control:* the advisory lock of D4. *If it fails:* two overlapping active zones, and an address charged the older zone's fee.
4. **Zone names shown on the map and in the notice** (client side). The notice renders names as React text. The existing Leaflet tooltip passes `zone.name` as a string, which Leaflet inserts as HTML; the names come from the same organization's admins and managers. This change adds no new tooltip with a name. The security review confirms whether the existing one needs a fix.
5. **MCP tools** gain only description text. The rule is enforced by the API, not by the description, so a model that ignores it is refused.

**Needs validation (outside the repo):** whether the load balancer or proxy already caps request bodies. Check the ALB and Caddy configuration in the separate `aws-infra` repository (a sibling folder of this one); the application cap holds either way.

### Review results (2026-12-22)

1. **Holds.** The lock key and `ListActive` both take the organization from the authenticated context and fail without one. `TestCloud_ZoneOverlapIsPerOrganization` covers it.
2. **Holds, after a fix found by the PR verification.** `RequirePermission` runs before the handlers read the body, and both handlers cap it. Zones of about 500 thin parts passed every limit and took 1 to 4 s per comparison, because intervals were merged again for every part. They are now merged once per slab, and D1's cap on sides met refuses outlines that stay dense: 800 parts per zone went from 4 to 6 s to under 0.2 s, and `overlap_cost_test.go` checks how the cost grows. The residual on the number of zones stands.
3. **Holds, after a fix.** The lock serializes writes (`TestCloud_ZoneOverlapConcurrentCreates`; without the lock it failed 18 of 20 runs). A new zone sent as inactive was stored as active and skipped the check; fixed in `deliveryZoneModel` (Implementation Map §1) and covered by `TestCloud_ZoneOverlapIsRefused`.
4. **Confirmed and fixed (medium, existed before this change).** A zone name with HTML ran script in the browser of anyone in the organization who opened the map, so a manager could act as an admin. Two places in `ZoneMap.tsx`: the zone tooltip and the "Verificar un punto" label. Both now go through `tooltipText` (`frontend/lib/deliveryZones/tooltip.ts`, tested in `tooltip.test.ts`); reproduced before and checked after in a browser.
5. **Holds.** Only description text changed; the API enforces the rule.
- **Needs validation, answered from source:** the CDK code in `aws-infra` configures no request body limit and no WAF, so the application cap is the only one there. The deployed configuration was not inspected.

## Risks / Trade-offs

- **Skipping pins leaves a gap, not an error** → border reuse includes every pin; reporting gaps is out of scope.
- **Changing a shared border later takes two edits, shrinking one zone first** → the addresses in between are not deliverable until the second save. Documented in the API doc; a joint edit can be a later change.
- **Go and TypeScript copies of the algorithm can drift** → both test files use the same cases and expected areas (tasks 1.1 and 3.1). The API is the authority.
- **Snapping was confirmed in Geoman's source, not in a browser** → task 4.4 checks it by hand. No automated test: it depends on a real drag in a browser, which the repo has no harness for.
- **Pins almost, but not exactly, at the same place stay separate** (a neighbor imported with other rounding) → the user zooms in to pick the right one.
- **Clicking pins on a phone is fiddly** → pins of radius 5 can be zoomed into; the editor is mainly used on a computer.

## Migration Plan

No migration. Before deploying, list the active zones of each organization that has more than one: those already overlapping keep working but cannot be redrawn until the overlap is removed. Rollback is the previous image; no stored data changes shape.
