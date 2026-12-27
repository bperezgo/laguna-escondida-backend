# Verification: delivery-zone-shared-borders

Commit `6450d2c` · base `origin/main` · 2026-12-22

## Verdict
Ready for human review: the two bugs found at `b176318` and the time-based test found at `84335c7` are fixed, and nothing blocking remains. Scenarios 22 proven, 3 weak, 2 missing.
Tasks 18/18 checked, 0 false claims (4.4 unverified: manual). Checks: all green.

## Read these yourself
1. `backend/internal/domain/aggregate/delivery_zone/overlap_cost_test.go`: `CostGrowsWithSidesNotParts` (49) now checks how allocated bytes grow from 128 to 256 parts, not time. It measured 3.9 times against a limit of 5.5 in three runs with the CI's flags, and 7.8 times (failing) against the old `overlap.go`. `DenseOutlinesAreRefused` takes about 10 s with those flags but has no time limit.
2. `backend/internal/domain/aggregate/delivery_zone/overlap.go`: the rewritten merge (106–230) and the new cap (17, 48). The first-pass triggers went from 3.2–4.4 s to about 0.2 s. The worst shapes I found within the request limits take about 0.8 s per comparison, most others 0.3 s or less.
3. `backend/internal/domain/service/delivery_zone_service.go`: `Update` (59–95). Lock, read, check, write. Comparisons still run inside the lock and transaction, and zones per organization are unlimited (accepted in design.md), so many deliberately dense, disjoint zones still add up, at roughly 0.3 s each.
4. `backend/internal/platform/postgres/repository/delivery_zone_repository.go`: `LockAndListActive` (134) for the tenant scope, and the removed `default:true` tag (32), which fixes inactive new zones being stored active.
5. `frontend/components/delivery-zones/ZoneMap.tsx`: snapping, tracing clicks and the red area have no automated test; the manual check (4.4) is the only evidence.
6. `frontend/components/delivery-zones/DeliveryZonesPageClient.tsx` and `ZoneEditor.tsx`: the wiring of `saveBlocked`, `boundaryChanged` on save (201) and the disabled buttons, also untested.
7. `backend/docs/api/delivery-zones.md`: the API contract; the two new sections match the code.
8. `backend/internal/bootstrap/cloud.go`, `backend/internal/domain/ports/delivery_zone_repository.go`, `backend/test/acceptance/sync/delivery_orders_test.go`: listed by `risk-areas.sh`; one line or one method each, nothing found.

## Scenarios → tests
Unit = `backend/internal/domain/service/delivery_zone_service_overlap_test.go`; acceptance = `backend/test/acceptance/deliveries/zone_overlap_test.go`; frontend = `frontend/lib/deliveryZones/`. "Proven" in the editor rows means the rule function is proven; no test covers its wiring to the screen.

| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| Two zones share one side | proven | acceptance:70 TestCloud_ZoneOverlapIsRefused; unit:138 CreateNextToMarinilla | `require.Equal(http.StatusCreated, status)` in `createZone`, then the zone is listed |
| A new zone overlaps an active one | proven | acceptance:66 TestCloud_ZoneOverlapIsRefused | code `DELIVERY_ZONE_OVERLAP`, contains `"Centro"`, `assert.Len(f.listZones(), 1)` |
| A zone inside another's hole | proven | unit:112 "fills the hole" | `require.NoError` with a required `Create(...).Once()` |
| A rounding sliver | proven | unit:109 "small sliver" | same; the 618 m² sliver is refused |
| Redrawing into a neighbor | proven | acceptance:71 | code, and `assert.JSONEq(esteBoundary, f.zone(este.ID).Boundary)` |
| Activating an overlapping draft | proven | acceptance:76 | 201, then the code, and `assert.False(f.zone(half.ID).Active)` |
| Another organization's zone | proven | acceptance:89 TestCloud_ZoneOverlapIsPerOrganization | 201; `NotContains` of "Centro" and its id; `assert.Equal([]dto.DeliveryZone{before}, f.listZones())` |
| Two overlapping zones created at once | proven | acceptance:104 TestCloud_ZoneOverlapConcurrentCreates | one 201, one 400 with the code, `assert.Len(f.listZones(), 1)` |
| The agent tries to create a zone | proven | acceptance:158 TestCloud_ZoneOverlapAgentIsRefused | 403, `NotContains "Centro"`, `assert.Len(f.listZones(), 1)` |
| Repricing an overlapping zone | proven | unit:174 | the returned fee equals 5000 and `AssertCalled("Update", mock.Anything, updated)` |
| Deactivating an overlapping zone | proven | unit:176 | `Active` equals false and `AssertCalled("Update", mock.Anything, updated)` |
| Too many positions | proven | unit:223 "2001 positions" | code `INVALID_BOUNDARY` and text; the mock fails on any `Create` |
| An oversized body | proven | acceptance:179 TestCloud_ZoneBodyTooLarge | 400, `Invalid request body`, `assert.Empty(f.listZones())`; PUT leaves the zone equal |
| Too many crossings | proven | unit:232 "horizontal comb against vertical" | code `INVALID_BOUNDARY`, "too complex to compare"; the mock fails on any `Create` |
| Pasting an oversized boundary | weak | frontend `geojson.test.ts` "reports a boundary over 2000 positions" | the text and that it still parses; staying on the map and disabled saving are untested |
| Repricing a stored oversized zone | proven | unit:252 | the returned fee equals 5000 and that zone is what `Update` receives; that the editor omits the boundary is untested |
| Reusing one side | proven | frontend `borderTrace.test.ts:122` | `deepEqual(closeTrace(trace), { ok: true, boundary: polygon(neighbor) })` |
| Switching side | proven | `borderTrace.test.ts:105` | 37 pins, same first and last pin |
| The second pin is not on the same border | proven | `borderTrace.test.ts:151` | `equal(pickError(...), OTHER_BORDER)` |
| A pin shared by two zones | proven | `borderTrace.test.ts:138` | `deepEqual(tracePath(trace), [centroRing[0], centroRing[1]])` |
| Closing without corners | proven | `borderTrace.test.ts:157` | `{ ok: false, error: NO_CORNERS }` |
| Pasting while reusing a border | missing | none | code only: `ZoneEditor.tsx:315` `disabled={!textDirty \|\| trace !== null}` |
| A shape that crosses itself | proven | `borderTrace.test.ts:161` | `{ ok: false, error: SELF_CROSSING }` |
| Moving a pin onto a neighbor's pin | missing | none; design.md accepts this and relies on 4.4 | code only: `ZoneMap.tsx:200` `snapIgnore: false`, `:147` `toGeoJSON(false)`; Geoman's source does include such layers |
| Drawing over a neighbor | weak | `overlap.test.ts:140,160` | the overlap, its name and `overlapBlocksSave(...) === true`; painting and the disabled button are untested |
| Correcting the overlap | weak | `overlap.test.ts:157,167` | no overlap gives `[]` and does not block; clearing the map and notice is untested |
| Saving an overlapping draft as inactive | proven | `overlap.test.ts:166` | `overlapBlocksSave(null, half, false, overlaps) === false` |

## Task claims
"Red first" steps (a test failing before its code existed) cannot be replayed: tests and code share commits.

| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | `delivery_zone_service_overlap_test.go` | fails before the code exists | unverified: red first; the tests pass now |
| 1.2 | `ports/delivery_zone_repository.go:19`, `repository/delivery_zone_repository.go:134` | mock has the method; build | ran, passed |
| 1.3 | `delivery_zone.go:227`, `error/error.go:17,35` | build | ran, passed |
| 1.4 | `overlap.go:28,61,77` | vet | ran, passed |
| 1.5 | `delivery_zone_service.go:19,31,59,98`, `cloud.go:417` | build, vet, tests, lint; three test diffs mechanical | ran, passed |
| 2.1 | `zone_overlap_test.go` | only the body test fails first | unverified: red first; all five pass now |
| 2.2 | `delivery_zone_handler.go:37,52` | acceptance deliveries and sync | ran, passed |
| 2.3 | `tools_delivery_zones.go:70,86` | mcpserver tests | ran, passed |
| 2.4 | `docs/api/delivery-zones.md`, `docs/mcp-server.md`, `docs/examples/curl-examples.md` | greps, lint, `make test` | ran, passed |
| 3.1 | three frontend test files | fails before the code exists | unverified: red first; all pass now |
| 3.2 | `geojson.ts:101,110` | `pnpm test` | ran, passed |
| 3.3 | `overlap.ts:163,213,227` | `pnpm test` | ran, passed |
| 3.4 | `borderTrace.ts:46–251` | test, lint, tsc | ran, passed |
| 4.1 | `ZoneMap.tsx:147,200,282` | tsc, lint | ran, passed |
| 4.2 | `ZoneEditor.tsx:337,366`, `DeliveryZonesPageClient.tsx:79,107–119,201` | tsc, lint | ran, passed |
| 4.3 | `ZoneMap.tsx:166,301`, `ZoneEditor.tsx:219–268`, `DeliveryZonesPageClient.tsx:125–152` | tsc, lint, test, build | ran, passed |
| 4.4 | none (manual) | browser check with a screenshot of each point | unverified: manual, and the screenshots are not in the branch |
| 5.1 | `tooltip.ts:10`, `ZoneMap.tsx:208,361`, design.md "Review results" | findings fixed with a test; results recorded | ran, passed; item 2's new record ("under 0.2 s") matches what I measured for its shapes, though denser ones reach about 0.8 s |

## Test integrity
- `backend/internal/domain/service/delivery_zone_service_test.go`, `delivery_zone_service_fee_test.go`: every changed line is `NewDeliveryZoneService(repo)` → `newZoneService(repo)`; no assertion touched. Justified by design §1.
- `backend/internal/domain/service/delivery_zone_service_overlap_test.go:23`: that helper adds an optional `LockAndListActive(mock.Anything)...Maybe()`, so those older tests do not require the lock. Justified by design §1; the overlap tests require it with `Once()`.
- `backend/test/acceptance/sync/delivery_orders_test.go:100`: constructor argument only. Justified by design §1.
- `backend/internal/domain/ports/mocks/mock_DeliveryZoneRepository.go`: regenerated, additions only. Justified by task 1.2.
- `frontend/lib/deliveryZones/geojson.test.ts`: imports and two new tests; existing ones untouched. Justified by task 3.1.
- `backend/internal/domain/service/delivery_zone_service_overlap_test.go`, `backend/test/acceptance/deliveries/zone_overlap_test.go`: since the first pass, assertions were only added. The second organization's zone was renamed "Ajena" so the response can be checked for "Centro". Justified by the spec.
- `backend/internal/domain/aggregate/delivery_zone/overlap_cost_test.go`: at `6450d2c` the time limit became a growth limit, and the circles of `DetailedOutlinesAreCompared` went from 2000 to 1000 positions with the same expected area. Both are tests added by this change; justified, as the new check is stricter against the old code. I compared 2000-position circles myself at `84335c7`.
- No deleted tests, changed expected values, skips or golden files.

## Checks run
`6450d2c` changes only `overlap_cost_test.go` and one sentence of design.md, so results from `84335c7` carry over where marked.
- `make -C backend test` (`-race -coverprofile`, as in CI): passed at `6450d2c`, 4515 tests, 366 skipped (acceptance tests, run separately below)
- `make -C backend lint`: passed at `6450d2c`, 0 issues, tenant scope check passed
- `NEXT_PUBLIC_API_URL=http://localhost:8080/api pnpm -C frontend build`: passed at `6450d2c`

At `84335c7`:
- `go -C backend build ./...` and `go -C backend vet ./...`: passed
- `go -C backend test -race -count=1 ./...`: passed
- `go -C backend test -count=1 -race -coverprofile=<scratch> ./...`: failed on the time-based test, since replaced; see `make test` above
- `DB_HOST= RUN_ACCEPTANCE_TESTS=true go -C backend test -p 2 -v -count=1 ./test/acceptance/...`: passed, all packages
- `pnpm -C frontend lint`: passed, 0 errors, 71 warnings
- `pnpm -C frontend test`: passed, 619 tests
- `pnpm -C frontend exec tsc --noEmit`: passed
- `openspec validate delivery-zone-shared-borders --strict`: valid

Own checks, not committed:
- **Areas:** 200 random pairs with up to 4 parts and overlapping holes give exactly the same area in the old and new Go code, agree with TypeScript to 1e-7 m², and match a grid count using `Contains` to 0.05 km², the grid's resolution.
- **Cost, one comparison, up to 2000 positions per zone:** first-pass triggers 0.18–0.19 s; shuffled parts or holes up to 0.31 s; dense crossing parts 0.78–0.81 s, two of three refused; zigzags up to 0.24 s. The browser took 0.6 s on 500 parts.
- **Realistic shapes, all accepted for comparison:** two zones sharing an irregular 1990-pin border (north–south and east–west, 0 m²), identical and offset 2000-position circles, 400 city blocks with streets, 400 touching blocks side by side (0 m²) and inside a 2000-position zone.
- **Repeated pins:** a border with a repeated pin now closes; self-crossing shapes are still refused by the existing test.

## Flow from the code
```
Editor                    Next proxy        Handler              Service                        Repository / Postgres
  | closeTrace / onBoundaryChange (DeliveryZonesPageClient.tsx:141,492)
  | findOverlaps → overlapBlocksSave (:107,:116) blocks the button
  |-- PUT, boundary only if changed (:199) -->|
  |                          |-- PUT (delivery-zones/[id]/route.ts:16) -->|
  |                          |   cap 512 KiB (delivery_zone_handler.go:52)|
  |                          |                 |-- Update (service.go:59) ->|
  |                          |                 |   uow.Do (:61)             |
  |                          |                 |   LockAndListActive (:62) -|-> advisory lock, active zones (repository.go:134)
  |                          |                 |   FindByID after lock (:67)|-> row (repository.go:102)
  |                          |                 |   zone.Update: 2000 limit (:76 → delivery_zone.go:227)
  |                          |                 |   activated or redrawn? CheckOverlap (:80 → overlap.go:61)
  |                          |                 |     over 100 m²: DELIVERY_ZONE_OVERLAP, rollback
  |                          |                 |   repo.Update (:86) -------|-> row, commit (repository.go:70)
  |<-- 400 {error, code} (route.ts:24): Spanish text (DeliveryZonesPageClient.tsx:79) | or 200: reload
```
Create (`delivery_zone_service.go:31`) is the same, but validates before the transaction and has no `FindByID`.

Differs from design.md:
- No difference found. D1's new work cap and D5's message match the code in both languages.
- The `default:true` tag removal was added during implementation and is recorded in the Implementation Map.

## Out of plan
- Unplanned files: none. `tooltip.ts`, `tooltip.test.ts` and the tooltip edits fix a flaw older than this change, under task 5.1.
- Tasks with no code: 4.4 (manual).
- Open questions: the deployed load balancer's body limit was not inspected, as design.md says. Zones per organization are unlimited, which design.md accepts; each comparison is now bounded, at about 0.8 s in the worst case I found.
- Minor: the "too complex" refusal has no Spanish text, so the editor shows the API's English message; a pasted boundary well over the limit is still compared in the browser before being refused (at `b176318`, 0.7 s at 5000 positions and 1.7 s at 9000, against one zone of the same size). When the picked pin is itself repeated in the neighbor's ring, "Cambiar de lado" offers each way around twice, looking identical.
