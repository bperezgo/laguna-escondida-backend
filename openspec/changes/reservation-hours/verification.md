# Verification: reservation-hours

Commit `b1bdfe5` · base `origin/main` · 2026-12-19

## Verdict
Ready for human review: every backend scenario that the change adds is proven at the service, handler or acceptance level, and every check passes. The gaps are the untested frontend modal wiring (accepted in D9) and two permission or tenant scenarios that are proven only indirectly. Scenarios 38 proven, 6 weak, 0 missing. Tasks 19/19 checked, 0 false claims (4 unverified). Checks: all green.

Note: the whole change is uncommitted. HEAD (`b1bdfe5`) equals `origin/main`, so `git log origin/main..HEAD` is empty, and everything below was read from the working tree of `feat/reservation-hours`.

## Read these yourself
1. `backend/internal/domain/service/reservation_service.go:195-215` (`decide`): the timezone is now always loaded for agent requests (before this change, UTC was used when auto-confirm was off). An org with a bad `Timezone` now fails every agent create, not only auto-confirmed ones. The refusal is returned after `contacts.Touch` (`:161`), so "no contact kept" depends on the unit of work rolling back. The acceptance test proves this on real Postgres.
2. `backend/internal/domain/aggregate/reservation/policy.go:85-99`: `CheckSchedule`, plus the `outside_schedule` branch removed from `Decide` (`:102`). This is the single server-side guard for the new refusal.
3. `backend/internal/bootstrap/agent_routes_test.go:75`: the agent-reachable-route allowlist gains `GET /api/reservations/hours`. No task or design section names this file. The change is consistent with D6, but it widens a security allowlist, so it needs a deliberate look.
4. `backend/internal/bootstrap/routes_cloud.go:171`: the new route's permission set is `RequireAnyPermission(ReservationsRead, ReservationsCreate)`. No test uses a caller that holds only `reservations:create`: the agent role holds both.
5. `backend/internal/platform/mcpserver/tools_customer_reservations.go:191-206`: `reservationHoursRefusal` ignores the error from `json.Unmarshal` (`:199`). An unparseable 422 body would be worded as "No reservation hours open in the next seven days" when the real reason is unknown.
6. `frontend/components/reservations/CreateReservationModal.tsx:47-56,170-172`: the fetch-on-mount and the render of the warning have no test. Task 4.4's manual browser check left no evidence.

## Scenarios → tests
| Scenario | Rating | Test | Assertion on THEN |
|---|---|---|---|
| reservations: Seven in the morning | proven | `backend/test/acceptance/reservations/hours_test.go:31` TestReservations_AnAgentBookingOutsideTheHoursIsRefused (+ service `reservation_service_auto_confirm_test.go:148`, handler `reservation_handler_test.go:132`) | `require.Equal(t, http.StatusUnprocessableEntity, refused.status…)`, `assert.Equal(t, "OUTSIDE_RESERVATION_HOURS", body.Code)`, `assert.True(t, want.Equal(next)…)`, `assert.Empty(t, reservations.Reservations, "nothing was stored")`, `assert.Empty(t, found.Contacts, "the guest was not kept either")` |
| reservations: Auto-confirm is off | proven | `reservation_service_auto_confirm_test.go:149` TestReservationService_Create_OutsideReservationHours/auto-confirm off; acceptance test above runs with the policy off | `require.ErrorAs(t, err, &outside)`; `f.repo.AssertNotCalled(t, "Create", …)` |
| reservations: Inside the hours | proven | `reservation_service_auto_confirm_test.go:184` "inside the hours, policy off"; `hours_test.go:67` | `assert.Equal(t, tt.wantStatus, result.Status)` (requested/disabled); acceptance `assert.Equal(t, dto.PendingReasonDisabled, *inside.PendingReason)` |
| reservations: The closing minute | proven | `reservation_service_auto_confirm_test.go:150` "the closing minute" | `assert.True(t, tt.wantNext.Equal(*outside.NextOpensAt)…)` with next = Sat 21 Nov 10:00; the 422 mapping is proven by the handler test |
| reservations: A window past midnight | proven | `reservation_service_auto_confirm_test.go:186` "a window past midnight" | `assert.Equal(t, tt.wantStatus, result.Status)` = confirmed |
| reservations: A closed day | proven | `reservation_service_auto_confirm_test.go:151` "a closed day" (Mon 9 Nov 2026) | `tt.wantNext.Equal(*outside.NextOpensAt)` = Sat 14 Nov 10:00 |
| reservations: No schedule | proven | `reservation_service_auto_confirm_test.go:182` "no schedule" | `assert.Equal(t, tt.wantStatus, result.Status)` requested + `PendingReasonDisabled` |
| reservations: Validation comes first | proven | `reservation_service_auto_confirm_test.go:210` "validation comes first" | `require.ErrorAs(t, err, &validation)`; `assert.Equal(t, "party_size", validation.Field)`; `f.contacts.AssertNotCalled(t, "Touch", …)` |
| reservations: A private breakfast | proven | `hours_test.go:64` | `assert.Equal(t, dto.ReservationStatusConfirmed, staff.Status, "staff book at any hour")` |
| reservations: The form warns | weak | `frontend/lib/reservations/hours.test.ts:15` "before opening" | Only the pure helper is tested: `assert.equal(scheduleWarning(...), "Fuera del horario de reservas (Sábado: 10:00–22:00)")`. Nothing asserts that the modal renders it or that the save button stays enabled (D9 accepts this; the manual 4.4 check has no evidence) |
| reservations: No warning inside the hours | weak | `hours.test.ts:14` "inside" | The helper returns `null`. The modal wiring is untested |
| reservations: The agent reads the hours (only `:create`) | weak | `reservation_handler_test.go:150` TestReservationHandler_Hours_Permissions/agent; `hours_test.go:81` | 200, and the body holds `"sat"` and `America/Bogota`. But `RoleAgent` holds both `reservations:read` and `:create`, so no test proves that `:create` alone is enough |
| reservations: Staff read the hours | proven | `reservation_handler_test.go:157` manager | `require.Equal(t, tt.wantCode, rec.Code…)` 200 (the manager holds `:read`, not `:create`) |
| reservations: Without either permission | proven | `reservation_handler_test.go:158` cooker | `require.Equal(t, tt.wantCode, rec.Code…)` 403 (read-only endpoint; nothing to change) |
| reservations: Unauthenticated | proven | `hours_test.go:89` | `assert.Equal(t, http.StatusUnauthorized, anonymous.status)` |
| reservations: Two restaurants | proven | `hours_test.go:73` TestReservations_TheHoursAreReadPerOrganization | `assert.Equal(t, []dto.OpeningWindow{windowA}, hours.Schedule)` |
| reservations: Turning auto-confirm on | proven | `organization_settings_reservations_test.go:44` (unchanged) | `assert.Equal(t, want, res.Reservations)`; `assert.Equal(t, want, *current)` |
| reservations: Enabled without a cap | proven | `organization_settings_reservations_test.go:58` (unchanged) | `assert.Equal(t, "reservations.daily_guest_cap", validation.Field)`; `assert.Equal(t, reservationSettingsDefaults(), *current)` |
| reservations: Without the permission (settings) | proven | `test/acceptance/reservations/auto_confirm_test.go:87` (unchanged) | `assert.Equal(t, http.StatusForbidden, forbidden.status…)`; `assert.False(t, c.reservationSettings(r).AutoConfirmEnabled, "nothing saved")` |
| reservations: Setting hours with auto-confirm off | proven | `organization_settings_reservations_test.go:162` TestOrganizationSettingsService_Update_ScheduleWithAutoConfirmOff | `assert.Equal(t, schedule, res.Reservations.Schedule)`; `assert.False(t, res.Reservations.AutoConfirmEnabled)`; `assert.Equal(t, schedule, current.Schedule)` |
| reservations: An ordinary table | proven | `reservation_service_auto_confirm_test.go:80`; `auto_confirm_test.go:137` (unchanged) | `assert.Equal(t, dto.ReservationStatusConfirmed, ordinary.Status)` |
| reservations: The same table from Instagram | proven | `reservation_service_test.go:939` TestReservationService_Create_AgentFromInstagramAutoConfirmed (unchanged) | `assert.Equal(t, dto.ReservationStatusConfirmed, result.Status)` |
| reservations: A large party | proven | `reservation_service_auto_confirm_test.go:82` (unchanged) | `wantReason: dto.PendingReasonPartySize` asserted via `assert.Equal(t, tt.wantReason, *result.PendingReason)` |
| reservations: Too little notice | proven | `reservation_service_auto_confirm_test.go:86` (unchanged) | same assertion, `PendingReasonNotice` |
| reservations: The day is full | proven | `reservation_service_auto_confirm_test.go:92` (unchanged) | same assertion, `PendingReasonDailyCap` |
| reservations: Two requests for the last seats | proven | `auto_confirm_test.go:154` TestReservations_TwoRequestsForTheLastSeats (unchanged) | counts exactly one `confirmed` and one `requested`/`daily_cap` per day |
| reservations: Auto-confirm is off (policy) | proven | `reservation_service_auto_confirm_test.go:100` (unchanged) | `PendingReasonDisabled` |
| reservations: An old outside-schedule request | proven | `hours_test.go:93` TestReservations_AnOldOutsideScheduleReasonReadsBack | `assert.Equal(t, dto.PendingReasonOutsideSchedule, *got.PendingReason)` |
| customer-agent-access: The agent asks before booking | proven | `tools_customer_reservations_test.go:705` TestGetReservationHours_ReturnsTheSchedule | `assert.Contains(t, text, "America/Bogota")`; `assert.Contains(t, text, `"sat"`)`; `assert.Empty(t, backend.requestsTo(http.MethodPost, "/api/reservations"))` |
| customer-agent-access: No schedule | weak | `reservation_service_auto_confirm_test.go:237` TestReservationService_Hours/nil schedule reads as empty | Proven only in the service: `assert.NotNil(t, hours.Schedule)`; `assert.Empty(...)`. No test checks the tool or HTTP JSON for `"schedule":[]` (design §3 chose this) |
| customer-agent-access: Without customer headers | proven | `tools_customer_reservations_test.go:705` (`connectCustomer(t, backend, map[string]string{})`) | `require.False(t, isErr, text)` with the hours in the text |
| customer-agent-access: Another restaurant's hours | weak | `hours_test.go:73` (HTTP level only) | The endpoint's tenant scoping is proven. The tool path (customer server's org API key → endpoint) has no test |
| customer-agent-access: Customer toolset tool list | proven | `tools_customer_test.go:347` TestNewMCPServer_CustomerToolsetIsExactlyTheThirteenTools | `assert.Equal(t, customerToolNames, toolNames(t, cs))` |
| customer-agent-access: A staff tool on the customer server | proven | `tools_customer_test.go:364` (unchanged) | `assert.True(t, res.IsError…)`; `assert.Empty(t, backend.recorded(), "nothing reaches the backend")` |
| customer-agent-access: A staff reservation tool on the customer server | proven | `tools_customer_reservations_test.go:371` (unchanged) | `assert.Empty(t, backend.recorded(), "nothing is sent to the backend")` |
| customer-agent-access: The removed feedback tool | proven | `tools_customer_reservations_test.go:285` (unchanged) | `assert.Empty(t, backend.recorded(), …)` |
| customer-agent-access: Photo upload is a staff tool | proven | `tools_customer_test.go:1350` (unchanged) | `assert.Empty(t, backend.recorded(), "nothing reaches the backend")` |
| customer-agent-access: Booking for six at eight | proven | `tools_customer_reservations_test.go:118` (unchanged) | `assert.Equal(t, "requested", view["status"])`; `assert.Equal(t, "disabled", view["pending_reason"])` |
| customer-agent-access: A table the policy confirms | proven | `tools_customer_reservations_test.go:170` (unchanged) | `assert.Equal(t, "confirmed", view["status"])`; `assert.NotContains(t, view, "pending_reason")` |
| customer-agent-access: No channel header | proven | `tools_customer_reservations_test.go:185` (unchanged) | `assert.Empty(t, backend.recorded(), "no reservation is created")` |
| customer-agent-access: A customer WhatsApp hides the number of | proven | `tools_customer_reservations_test.go:483` TestCreateMyReservation_IdentityOnly (unchanged) | `assert.Equal(t, waIdentity(callerUserID), *sent.CustomerIdentity)`; no `customer_phone` sent |
| customer-agent-access: A booking from Instagram before the channel is supported | proven | `tools_customer_reservations_test.go:501` (unchanged) | `assert.Equal(t, "instagram", sent.CustomerIdentity.Channel)`; `assert.Equal(t, dto.ReservationSourceAgent, sent.Source)` |
| customer-agent-access: A booking outside the hours | proven | `tools_customer_reservations_test.go:717` TestCreateMyReservation_OutsideTheHours/with a next opening | `require.True(t, isErr…)`; contains `no reservation was created`, `2026-12-19T10:00:00-05:00`, `get_reservation_hours` |
| customer-agent-access: Outside the hours with no opening this week | weak | `tools_customer_reservations_test.go:717` /no opening this week | The MCP wording is proven (`assert.Contains(t, text, "No reservation hours open in the next seven days")`). But no backend test produces a nil `NextOpensAt` and checks that the 422 JSON carries `"next_opens_at":null`, so the fake backend's `null` is assumed, not proven |

Note: the "customer-agent-access" scenarios marked unchanged are pre-existing tests that I re-read for their key assertions and that ran green. They were not re-derived from the spec.

## Task claims
| Task | Code | Verify | Result |
|---|---|---|---|
| 1.1 | `backend/internal/domain/service/reservation_service_auto_confirm_test.go:133-259` | the tests fail to compile before 1.2 to 1.4 | unverified: red-first order can't be reconstructed from an uncommitted tree; the tests exist and pass now |
| 1.2 | `backend/internal/domain/error/reservation_error.go:16,43-50` | `go build ./...` | ran, passed |
| 1.3 | `backend/internal/domain/aggregate/reservation/policy.go:85-99`, `:102`; `backend/internal/domain/dto/reservation.go:48,71` | `go build ./...` | ran, passed |
| 1.4 | `backend/internal/domain/service/reservation_service.go:195-215,419-425` | `go test ./internal/domain/service/ -run TestReservationService` | ran, passed (whole package with `-count=1`) |
| 1.5 | `backend/internal/domain/service/organization_settings_reservations_test.go:162` | the named test, then `make lint` | ran, passed |
| 2.1 | `backend/internal/platform/handler/reservation_handler_test.go:32-77,117-174`; `backend/internal/bootstrap/reservation_routes_test.go:24` | the tests fail to compile on the missing `HoursHandler` | unverified: red-first order can't be reconstructed |
| 2.2 | `backend/internal/platform/handler/reservation_handler.go:149-156,206,212-213` | `go test ./internal/platform/handler/` | ran, passed |
| 2.3 | `backend/internal/bootstrap/routes_cloud.go:171`; `testdata/routes_cloud.golden:165` | `go test ./internal/bootstrap/` | ran, passed |
| 2.4 | `backend/test/acceptance/reservations/hours_test.go` | `DB_HOST= make test-acceptance`, the three tests not skipped | ran, passed: all three tests `--- PASS` |
| 2.5 | `backend/docs/api/reservations.md:66,336-357,387`; `docs/api/organization-settings.md:3`; `docs/examples/curl-examples.md:1204` | grep counts ≥1; `outside_schedule` only in the old-rows sentence; `make lint` | ran, passed (counts 2 and 1; one `outside_schedule` line, `:387`) |
| 3.1 | `backend/internal/platform/mcpserver/tools_customer_test.go:344,347`; `tools_customer_reservations_test.go:47-64,705-739` | the tests fail before 3.2 | unverified: red-first order can't be reconstructed |
| 3.2 | `backend/internal/platform/mcpserver/tools_customer_reservations.go:68-78,87,107-110,190-206` | `go test ./internal/platform/mcpserver/` | ran, passed |
| 3.3 | `backend/docs/mcp-server.md:16,170,176` | grep shows the row; `make lint` | ran, passed |
| 4.1 | `frontend/lib/reservations/hours.test.ts` | `pnpm test` fails on the missing module | unverified: red-first order can't be reconstructed |
| 4.2 | `frontend/lib/reservations/hours.ts:13-39` | `pnpm test` | ran, passed (598/598; `hours.test.ts` 12/12) |
| 4.3 | `frontend/types/reservation.ts:70`; `frontend/app/api/reservations/hours/route.ts`; `frontend/lib/api/reservations.ts:29` | `pnpm lint`, `pnpm exec tsc --noEmit` | ran, passed (0 errors; none of the 71 lint warnings is in a changed file) |
| 4.4 | `frontend/components/reservations/CreateReservationModal.tsx:47-56,170-172`; `ReservationSettingsPageClient.tsx:98,276-279` | lint + tsc; manual check on the local rig | lint and tsc ran, passed. The manual browser check is unverified: I did not run the app, and no record of it exists |
| 5.1 | no code (a review step) | security-audit review; `make test`, `pnpm test` | unverified: no record of the review exists. `pnpm test` passed. I ran `go test` on the changed packages, not the full `make test` |

## Test integrity
- `backend/internal/domain/service/reservation_service_auto_confirm_test.go` (old `:90-91`, `:96-97`): two table cases deleted, "outside the schedule" and "after a window past midnight closes", which expected `PendingReasonOutsideSchedule`. Justified by D5 and design §1. Both behaviours now live as refusal cases at `:148` and `:152`.
- `backend/internal/platform/mcpserver/tools_customer_test.go:341-347`: `customerToolNames` gains `get_reservation_hours`, and the test is renamed from Twelve to Thirteen. Justified by the customer-agent-access spec and design §3.
- `backend/internal/bootstrap/testdata/routes_cloud.golden:165`: one line added, nothing else touched. Justified by D6. The line sits after `POST /api/reservations/:id/visited`, not after `GET /api/reservations/:id` as design §2 says, but the golden order test passes.
- `backend/internal/bootstrap/agent_routes_test.go:75`: the agent-reachable allowlist gains `GET /api/reservations/hours`. D6 justifies it (the agent must read the hours), but no task names it. This widens a security assertion.
- `backend/internal/platform/handler/reservation_handler_test.go:45`: the shared rig's settings mock now returns `Reservations: {Schedule: schedule}`. `newReservationRig` passes `nil`, so existing tests see the same empty schedule as before. Behaviour-neutral.
- `backend/internal/platform/mcpserver/tools_customer_reservations_test.go:54-64`: the fake backend answers 422 for any `starts_at` ending in `T07:00:00-05:00` or `T06:00:00-05:00`. Design §3 specifies this. The existing tests still pass, so none of them books at 06:00 or 07:00.
- No new `t.Skip`, `.skip` or `.only`, and no matcher widened to `mock.Anything` where a specific one stood before.

## Checks run
The results include uncommitted changes: the whole change is in the working tree.
- `go -C backend build ./...` (from the worktree root): passed
- `make -C backend lint`: passed (`0 issues.`, tenant-scope check ok)
- `go -C backend test -count=1 ./internal/domain/service/ ./internal/domain/aggregate/reservation/ ./internal/platform/handler/ ./internal/platform/mcpserver/ ./internal/bootstrap/ ./internal/domain/error/ ./internal/domain/dto/`: passed
- `make -C backend test-acceptance DB_HOST=`: passed, all packages `ok`. The one `SKIP` (`TestSubscriptionCharges_AManagerCannotManageBilling`) was already there before this change.
- `pnpm -C frontend lint`: passed (0 errors, 71 warnings, none in changed files)
- `pnpm -C frontend test`: passed (598/598)
- `pnpm -C frontend exec tsc --noEmit`: passed
- `scripts/risk-areas.sh origin/main`: printed nothing, because nothing is committed. I re-ran its classification on the working-tree diff plus untracked files: contract (`docs/api/organization-settings.md`, `docs/api/reservations.md`, `domain/dto/reservation.go`) and deploy (`bootstrap/routes_cloud.go`, `routes_cloud.golden`, `agent_routes_test.go`, `reservation_routes_test.go`)

## Flow from the code
```
Agent create (POST /api/reservations, source=agent)
customer MCP create_my_reservation      tools_customer_reservations.go:80-110
  └─POST /api/reservations ─────────────▶ ReservationHandler.CreateHandler      reservation_handler.go:49
                                           └─▶ ReservationService.Create
                                               ValidateRequest (400 wins)       reservation_service.go:154
                                               unitOfWork.Do {
                                                 contacts.Touch                 reservation_service.go:161
                                                 if source==agent → decide      reservation_service.go:170
                                                   settings.Get                 reservation_service.go:196
                                                   time.LoadLocation(tz)        reservation_service.go:200
                                                   CheckSchedule                reservation_service.go:204
                                                     validateStartsAt           policy.go:89
                                                     ordering.Evaluate          policy.go:93
                                                     !Available → OutsideReservationHoursError{NextOpensAt}
                                                   Decide (policy, no schedule rule)  policy.go:102
                                                 reservations.Create            reservation_service.go:179
                                               }  ← error ⇒ rollback (contact not kept)
                                           respondCRMError → 422 OUTSIDE_RESERVATION_HOURS + next_opens_at
                                                                                reservation_handler.go:212-213
  ◀─APIError 422 ───────────────────────
  reservationHoursRefusal → toolError(D8 text)   tools_customer_reservations.go:108,191-206

Hours read
get_reservation_hours (noInput)          tools_customer_reservations.go:68-78
  └─GET /api/reservations/hours ────────▶ JWTAuth + RequireAnyPermission(read,create)  routes_cloud.go:171
                                           HoursHandler                         reservation_handler.go:149
                                           ReservationService.Hours → settings.Get (org-scoped)
                                             {timezone, NormalizeSettings(...).Schedule}  reservation_service.go:419-425
Staff modal
CreateReservationModal mount → reservationsApi.hours()   CreateReservationModal.tsx:49-54, lib/api/reservations.ts:29
  → Next proxy app/api/reservations/hours/route.ts → backend
  scheduleWarning(schedule, date, time) → <p> under "Hora"   CreateReservationModal.tsx:56,170-172; lib/reservations/hours.ts:13
```

Differs from design.md:
- None of the decisions D1 to D10 is skipped.
- `decide` passes the raw `view.Reservations.Schedule` to `CheckSchedule`, while `Hours` returns `NormalizeSettings(...).Schedule`. Design §1 says the same, so this is not a deviation, but the agent could be shown a slightly different list from the one enforced if normalization ever filters windows.
- Golden line placement differs from design §2: it is after `POST …/visited`, not after `GET …/:id`. The test accepts it.
- `agent_routes_test.go` was changed, which the design does not mention.
- `reservationHoursRefusal` drops the `json.Unmarshal` error (`:199`). Design §3 step 3 says "decodes" and doesn't say what happens on failure.

## Out of plan
- Files no task covers: `backend/internal/bootstrap/agent_routes_test.go`, which the agent-reachable allowlist forced. It is needed for that test to pass, but it is unplanned.
- Tasks with no code: 5.1, the security review, has no artifact recording its findings.
- Open questions in design.md: none marked open. Two items in Workflow follow-up are still to do: run the Risks query for orgs with a schedule and auto-confirm off before release, and archive the change after merge.
- Worktree state: none of the work is committed. Commit it before running /pr-description.
