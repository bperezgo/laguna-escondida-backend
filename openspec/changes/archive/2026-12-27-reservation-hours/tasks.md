# Tasks

Backend commands run from `backend/`, frontend commands from `frontend/`. File and line references are in design.md's Implementation Map.

## 1. Backend domain: the hours check

- [x] 1.1 Write the failing service tests in `backend/internal/domain/service/reservation_service_auto_confirm_test.go`.
  - In `TestReservationService_Create_AutoConfirmPolicy`, delete the cases "outside the schedule" and "after a window past midnight closes".
  - Add `TestReservationService_Create_OutsideReservationHours`, with the error cases from design §1 ("seven in the morning", "auto-confirm off", "the closing minute", "a closed day", "after a past-midnight window closes") and the stored cases ("no schedule", "inside the hours, policy off", "a window past midnight").
  - Add a case "validation comes first": schedule `sat 10:00-22:00`, `party_size` 80, Saturday 07:00. It expects a `*domainError.ValidationError` with `Field` `party_size`, and no `Touch` call.
  - Add `TestReservationService_Hours`, with the cases "returns the schedule and timezone", "nil schedule reads as empty" and "settings failure".
  - Verify: `go test ./internal/domain/service/ -run 'TestReservationService_Create_OutsideReservationHours|TestReservationService_Hours'` fails to compile on the missing `domainError.OutsideReservationHoursError` and `(*ReservationService).Hours`.
- [x] 1.2 Add `ErrOutsideReservationHours` and `OutsideReservationHoursError` to `backend/internal/domain/error/reservation_error.go`, exactly as design §1 gives them. Verify: `go build ./...` succeeds.
- [x] 1.3 In `backend/internal/domain/aggregate/reservation/policy.go`, add `CheckSchedule` as design §1 and D2 describe, and delete the `outside_schedule` branch from `Decide`. In `backend/internal/domain/dto/reservation.go`, add `ReservationHours` and change the comment on `PendingReasonOutsideSchedule`. Verify: `go build ./...` succeeds.
- [x] 1.4 In `backend/internal/domain/service/reservation_service.go`, change `decide` to always load the timezone and call `reservation.CheckSchedule` before `reservation.Decide`, and add `Hours`, as design §1 gives them. Verify: `go test ./internal/domain/service/ -run 'TestReservationService'` passes, including every case from 1.1 and the unchanged `TestReservationService_Create_SettingsFailureStoresNothing` and `TestReservationService_Create_StaffReservationsIgnoreThePolicy`.
- [x] 1.5 Add `TestOrganizationSettingsService_Update_ScheduleWithAutoConfirmOff` to `backend/internal/domain/service/organization_settings_reservations_test.go`. Patching `reservations` with only `schedule` `[{sat 10:00 22:00}]` saves that schedule and leaves `auto_confirm_enabled` `false`. Copy the fixture of the nearest existing test in that file. Verify: `go test ./internal/domain/service/ -run TestOrganizationSettingsService_Update_ScheduleWithAutoConfirmOff` passes, then `make lint` reports no findings.

## 2. Backend HTTP: refusal, hours endpoint, docs

- [x] 2.1 Write the failing handler and route tests.
  - In `backend/internal/platform/handler/reservation_handler_test.go`, add `newReservationRigWithSchedule`, `postAt` and `nextSaturdayAt`, keeping `newReservationRig` and `post` behaving as today. Then add `TestReservationHandler_Create_OutsideHoursIs422` and `TestReservationHandler_Hours_Permissions` (cases `RoleAgent` → 200, `RoleManager` → 200, `RoleCooker` → 403), as design §2 describes.
  - In `backend/internal/bootstrap/reservation_routes_test.go`, add `{http.MethodGet, "/api/reservations/hours"}` to `reservationRoutes()`.
  - Verify: `go test ./internal/platform/handler/ -run 'TestReservationHandler_(Create_OutsideHoursIs422|Hours_Permissions)'` fails to compile on the missing `HoursHandler`.
- [x] 2.2 In `backend/internal/platform/handler/reservation_handler.go`, add the `OUTSIDE_RESERVATION_HOURS` case to `respondCRMError` and add `HoursHandler`, as design §2 gives them. Verify: `go test ./internal/platform/handler/ -run TestReservationHandler` passes, including the existing `TestReservationHandler_Create_AgentRoleCreatesAgent`, `TestReservationHandler_Create_AgentRoleCannotEnterPhone` and `TestReservationHandler_Create_LegacyWhatsAppNeedsCreatePermission`.
- [x] 2.3 Register `GET /api/reservations/hours` in `backend/internal/bootstrap/routes_cloud.go`, before the `/:id` line, and add its line to `backend/internal/bootstrap/testdata/routes_cloud.golden` after `GET /api/reservations/:id`. Verify: `go test ./internal/bootstrap/` passes, including the golden route test in `app_test.go` and `TestRegisterReservationRoutes_AbsentOnTheEdge`.
- [x] 2.4 Write `backend/test/acceptance/reservations/hours_test.go` with the `setReservationSchedule` and `everyDay` helpers and these tests from design §2, building times with `localDay` and `at` and comparing `next_opens_at` as an instant:
  - `TestReservations_AnAgentBookingOutsideTheHoursIsRefused`: refused with nothing stored and no contact; a staff 07:00 booking is confirmed; an agent 13:00 booking is created.
  - `TestReservations_TheHoursAreReadPerOrganization`: A's agent key sees only A's window; no credentials gives `401`.
  - `TestReservations_AnOldOutsideScheduleReasonReadsBack`: create an agent reservation with the policy off, set its `pending_reason` to `outside_schedule` with `cloudDB.Exec("UPDATE reservations SET pending_reason = 'outside_schedule' WHERE id = ?", id)`, then `GET /api/reservations/:id` as the manager returns `pending_reason` `outside_schedule`.

  Verify: `DB_HOST= make test-acceptance` passes, and these three tests run without being skipped.
- [x] 2.5 Update the docs:
  - `backend/docs/api/reservations.md`: endpoint row, a "Reservation hours" section, a `422` row with example, and the policy-table change, as design §2 lists them.
  - `backend/docs/api/organization-settings.md:3`: the wording.
  - `backend/docs/examples/curl-examples.md`: "Read Reservation Hours" and the agent `422` example.

  Verify: `grep -c "OUTSIDE_RESERVATION_HOURS" docs/api/reservations.md docs/examples/curl-examples.md` prints at least 1 for each file, and `grep -n "outside_schedule" docs/api/reservations.md` shows it only in the sentence about old reservations. Then run `make lint`: no findings.

## 3. Customer MCP: `get_reservation_hours` and refusal wording (parallel-safe with §4)

- [x] 3.1 Write the failing MCP tests.
  - In `backend/internal/platform/mcpserver/tools_customer_test.go`, add `"get_reservation_hours"` to `customerToolNames` and rename the test to `TestNewMCPServer_CustomerToolsetIsExactlyTheThirteenTools`.
  - In `backend/internal/platform/mcpserver/tools_customer_reservations_test.go`, add the three `reservationBackend` branches, `TestGetReservationHours_ReturnsTheSchedule` and `TestCreateMyReservation_OutsideTheHours` (subtests "with a next opening" and "no opening this week"), as design §3 describes.
  - Verify: `go test ./internal/platform/mcpserver/ -run 'TestNewMCPServer_CustomerToolsetIsExactlyTheThirteenTools|TestGetReservationHours|TestCreateMyReservation_OutsideTheHours'` fails: the tool list lacks `get_reservation_hours`, and the refusal text lacks `get_reservation_hours`.
- [x] 3.2 In `backend/internal/platform/mcpserver/tools_customer_reservations.go`:
  - register `get_reservation_hours` with D7's description;
  - add `reservationHoursRefusal` with D8's texts;
  - call it in `create_my_reservation`;
  - append D8's sentence to that tool's description.

  Verify: `go test ./internal/platform/mcpserver/` passes, including `TestNewMCPServer_FullToolsetKeepsStaffToolsAndAddsZones` (the full toolset has no `get_reservation_hours`), `TestCreateMyReservation_DescriptionSaysStaffConfirm` and `TestNewMCPServer_RegistersAllToolsWithoutPanic`.
- [x] 3.3 Update `backend/docs/mcp-server.md`: the tool count goes to 13, add a `get_reservation_hours` row, and add the refusal note in the `create_my_reservation` row, as design §3 lists them. Verify: `grep -n "get_reservation_hours" docs/mcp-server.md` shows the new row, and `make lint` reports no findings.

## 4. Frontend: staff warning and copy (parallel-safe with §3)

- [x] 4.1 Write `frontend/lib/reservations/hours.test.ts` for `scheduleWarning`, with `node:test` and `node:assert/strict`. The cases, using the weekdays of December 2026 (2026-12-19 is a Saturday):

  | Case | Schedule | Input | Expected |
  |---|---|---|---|
  | empty schedule | `[]` | any | `null` |
  | inside | `sat 10:00-22:00` | `2026-12-19 13:00` | `null` |
  | before opening | same | `2026-12-19 07:00` | `"Fuera del horario de reservas (Sábado: 10:00–22:00)"` |
  | the closing minute | same | `2026-12-19 22:00` | the same warning |
  | two windows | `sat 12:00-15:00`, `sat 19:00-23:00` | `2026-12-19 16:00` | `"Fuera del horario de reservas (Sábado: 12:00–15:00, 19:00–23:00)"` |
  | closed day | `sat 10:00-22:00` | `2026-12-21 13:00` | `"Ese día no hay horario de reservas"` |
  | past midnight, early hours | `fri 18:00-02:00` | `2026-12-19 01:00` | `null` |
  | past midnight, same day | same | `2026-12-18 23:00` | `null` |
  | after a past-midnight window | same | `2026-12-19 03:00` | `"Ese día no hay horario de reservas"` |
  | unparseable only | `sat 25:00-26:00` | `2026-12-19 07:00` | `null` |
  | time being typed | `sat 10:00-22:00` | `2026-12-19` and `""` | `null` |
  | bad day | `sat 10:00-22:00` | `""` and `07:00` | `null` |

  Verify: `pnpm test` fails on the missing `./hours.ts` module.
- [x] 4.2 Create `frontend/lib/reservations/hours.ts` with `scheduleWarning`, as design §4 and D9 give it, importing with relative `.ts` paths (`../deliveries/schedule.ts`, `../../types/organizationSettings.ts`). Verify: `pnpm test` passes, including every case in `hours.test.ts`.
- [x] 4.3 Add the hours read:
  - `ReservationHours` in `frontend/types/reservation.ts`;
  - the new proxy `frontend/app/api/reservations/hours/route.ts`;
  - `reservationsApi.hours()` in `frontend/lib/api/reservations.ts`.

  Verify: `pnpm lint` and `pnpm exec tsc --noEmit` report no errors.
- [x] 4.4 In `frontend/components/reservations/CreateReservationModal.tsx`, load the hours on mount and render the warning under "Hora", as design §4 gives it. In `frontend/components/reservations/ReservationSettingsPageClient.tsx`, replace the two paragraphs with the D10 texts. Verify:
  - `pnpm lint` and `pnpm exec tsc --noEmit` report no errors.
  - With the local cloud rig (`frontend/` dev server against a backend from §2), set a Saturday `10:00–22:00` schedule in Reservas › Ajustes. In "Nueva reserva", pick that Saturday at 07:00: "Fuera del horario de reservas (Sábado: 10:00–22:00)" shows, "Crear reserva" stays enabled, and saving creates a confirmed reservation. At 13:00 no warning shows.

## 5. Security review

- [x] 5.1 Run the security-audit skill in guidance mode (a focused review, not the full audit) over `git diff origin/main...HEAD`, checking it against design.md's Security section: tenant scoping of `GET /api/reservations/hours`, its permission set, the `get_reservation_hours` tool taking no input, and the server-side enforcement of the refusal for every agent channel. Fix confirmed findings. Record any needs-validation item in design.md under Security. Verify: the review's findings list is empty or every finding is fixed, and `make test` (backend) and `pnpm test` (frontend) pass.

## Workflow follow-up

- Before implementing, run the spec-readiness skill on this change and fix every blocking question it reports.
- Before release, run the query in design.md "Risks / Trade-offs". Tell any organization that has a schedule but auto-confirm off that the schedule now limits the agent.
- After implementing, run /pr-verify and /pr-description, open one PR for backend and frontend, then archive the change.
