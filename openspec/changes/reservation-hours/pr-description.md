## Why (intent)
`openspec/changes/reservation-hours`: a guest could book a 7:00 table at a restaurant that opens at 10:00. The reservation schedule only fed the auto-confirm policy, and only while that policy was on. With the policy on, the agent stored the impossible request as `requested` / `outside_schedule` and told the guest staff would confirm it. With the policy off, the schedule was ignored. The agent also had no way to read the hours before booking.

## What changed
- **Domain / service (backend):** `reservation.CheckSchedule` (`backend/internal/domain/aggregate/reservation/policy.go`) runs in `ReservationService.decide` before the policy, for every `source=agent` create, whether auto-confirm is on or off. It reuses `ordering.Evaluate` in the org timezone. A time outside a non-empty schedule returns the new `OutsideReservationHoursError{NextOpensAt}` (`backend/internal/domain/error/reservation_error.go`), and nothing is stored. The `outside_schedule` rule is removed from `Decide`. Old rows with that `pending_reason` still read back. `ReservationService.Hours` returns `{timezone, schedule}`.
- **HTTP (backend):** a new `GET /api/reservations/hours` (`routes_cloud.go:171`, `RequireAnyPermission(reservations:read, reservations:create)`, `HoursHandler`). `POST /api/reservations` maps the new error to `422 OUTSIDE_RESERVATION_HOURS` with `next_opens_at` (`reservation_handler.go`). Docs: `backend/docs/api/reservations.md`, `organization-settings.md`, `docs/examples/curl-examples.md`.
- **MCP customer server:** a new `get_reservation_hours` tool (the customer toolset goes from 12 to 13 tools). `create_my_reservation` turns the 422 into an instruction to the agent: no reservation was created, here is the next opening, offer a time from `get_reservation_hours` (`tools_customer_reservations.go`, `backend/docs/mcp-server.md`).
- **Frontend:** `CreateReservationModal` loads the hours on mount. When the chosen date and time fall outside the schedule, it shows "Fuera del horario de reservas (<día>: <ventanas>)" under "Hora", and staff can still save. The logic is the pure helper `frontend/lib/reservations/hours.ts`, called through the Next proxy `app/api/reservations/hours/route.ts` and `reservationsApi.hours()`. The settings page copy now says the schedule limits agent bookings too (`ReservationSettingsPageClient.tsx`).
- **Tests:** service table tests (`reservation_service_auto_confirm_test.go`), handler and permission tests, the route golden and the agent-route allowlist, MCP tool tests, a new acceptance suite `backend/test/acceptance/reservations/hours_test.go`, and `frontend/lib/reservations/hours.test.ts`.

## Spec conformance
Verification is for `b1bdfe5` with the whole change uncommitted in the working tree. It has since been committed as `d51ff8b`, so `git diff b1bdfe5 HEAD` lists every changed file. I spot-checked the lines the report cites (`reservation_service.go` `decide`, `policy.go` `CheckSchedule`, `routes_cloud.go:171`, `reservationHoursRefusal`, the modal wiring) and they match HEAD. Rerun /pr-verify to confirm against the commit.

Ready for human review: every backend scenario that the change adds is proven at the service, handler or acceptance level, and every check passes. The gaps are the untested frontend modal wiring (accepted in D9) and two permission or tenant scenarios that are proven only indirectly. Scenarios 38 proven, 6 weak, 0 missing. Tasks 19/19 checked, 0 false claims (4 unverified). Checks: all green.

| Requirement | Status | Evidence |
|---|---|---|
| reservations: An agent booking must fall inside the reservation schedule | met | `hours_test.go` (TestReservations_AnAgentBookingOutsideTheHoursIsRefused: 422, nothing stored, no contact kept), `reservation_service_auto_confirm_test.go` (TestReservationService_Create_OutsideReservationHours: closing minute, past midnight, closed day, no schedule, validation first), `reservation_handler_test.go` |
| reservations: Staff can book outside the reservation schedule | met, untested | Backend proven (`hours_test.go`, "staff book at any hour"). "The form warns" and "No warning inside the hours" are proven only for the helper `scheduleWarning` in `hours.test.ts`. The modal render is untested (D9); the user's manual check covers it |
| reservations: The reservation hours can be read | met, untested | `reservation_handler_test.go` (TestReservationHandler_Hours_Permissions: manager 200, cooker 403), `hours_test.go` (TestReservations_TheHoursAreReadPerOrganization, unauthenticated 401). Weak: no test uses a caller holding only `reservations:create`, because the agent role holds both permissions |
| reservations: Staff set the reservation auto-confirm policy | met | `organization_settings_reservations_test.go` (TestOrganizationSettingsService_Update_ScheduleWithAutoConfirmOff, plus existing cases), `auto_confirm_test.go` |
| reservations: An agent request that meets the policy is confirmed at once | met | `reservation_service_auto_confirm_test.go` (existing reason cases), `auto_confirm_test.go` (TestReservations_TwoRequestsForTheLastSeats), `hours_test.go` (TestReservations_AnOldOutsideScheduleReasonReadsBack) |
| customer-agent-access: The agent can read the reservation hours | met, untested | `tools_customer_reservations_test.go` (TestGetReservationHours_ReturnsTheSchedule, also without customer headers). Weak: "No schedule" (`"schedule":[]`) is proven only in the service (TestReservationService_Hours). "Another restaurant's hours" is proven at the HTTP level only, not through the tool's org API key |
| customer-agent-access: The MCP server can run a customer-only toolset | met | `tools_customer_test.go` (TestNewMCPServer_CustomerToolsetIsExactlyTheThirteenTools, plus existing staff-tool rejections) |
| customer-agent-access: The agent takes a reservation for the calling customer | met, untested | `tools_customer_reservations_test.go` (TestCreateMyReservation_OutsideTheHours/with a next opening). Weak: in "no opening this week", the wording is proven, but no backend test produces a 422 with `"next_opens_at":null`; the fake backend assumes it |

Tasks: 19/19 checked, 0 false claims. Four tasks are unverified: 1.1, 2.1, 3.1 and 4.1 are red-first test-order claims that can't be reconstructed from a single commit. Two more are open: the 4.4 manual check had no record at verification time (the user has since confirmed it, see below), and 5.1, the security review, has no recorded findings.
Test integrity: none unjustified. Two auto-confirm table cases that expected `outside_schedule` were deleted and re-expressed as refusal cases (D5). `customerToolNames` grows to 13. The route golden gains one line. `agent_routes_test.go` gains `GET /api/reservations/hours` in the agent-reachable allowlist; D6 justifies it, but no task names it.
Out of plan: `backend/internal/bootstrap/agent_routes_test.go`, the allowlist widening the new route forced. Task 5.1, the security review, left no artifact.

## How to validate
- Checks (from verification.md, run on the uncommitted tree):
  - `go build ./...`: passed
  - `make lint`: passed, 0 issues
  - `go test -count=1` on the changed packages (service, reservation aggregate, handler, mcpserver, bootstrap, error, dto): passed. The full `make test` was not run.
  - `DB_HOST= make test-acceptance`: passed; the one pre-existing skip is unrelated
  - `pnpm lint`: passed, 0 errors, no warnings in changed files
  - `pnpm test`: passed, 598/598
  - `pnpm exec tsc --noEmit`: passed
- Read in full:
  - `backend/internal/domain/service/reservation_service.go:195-215` (`decide`): the timezone is now loaded for every agent create, so an org with a bad `Timezone` fails all agent bookings. The refusal comes after `contacts.Touch`, so the rollback in the unit of work is what discards the contact.
  - `backend/internal/domain/aggregate/reservation/policy.go:85-105` (`CheckSchedule`, and `Decide` without the schedule rule)
  - `backend/internal/bootstrap/agent_routes_test.go:75`: widens the agent route allowlist
  - `backend/internal/bootstrap/routes_cloud.go:171`: the permission set
  - `backend/internal/platform/mcpserver/tools_customer_reservations.go:191-206`: the `json.Unmarshal` error is ignored, so an unparseable 422 body reads as "no opening in seven days"
  - `frontend/components/reservations/CreateReservationModal.tsx:47-56,170-172`
- Manual check (the user ran this on the local cloud rig and confirmed it works):
  1. In Reservas › Ajustes, set a schedule such as Sat 10:00–22:00 (auto-confirm on or off).
  2. Open "Nueva reserva" and pick a Saturday at 07:00. The warning "Fuera del horario de reservas (Sábado: 10:00–22:00)" shows under "Hora", and saving still works.
  3. Pick 12:00. The warning disappears.
  4. Optional: `POST /api/reservations` with `source: "agent"` at 07:00 returns `422 OUTSIDE_RESERVATION_HOURS` with `next_opens_at`, and `GET /api/reservations/hours` returns `{timezone, schedule}`. See `docs/examples/curl-examples.md`.

## Risk & blast radius
- **Behaviour change (BREAKING for the agent flow):** an agent booking outside a non-empty schedule used to be stored as `requested` / `outside_schedule`. It is now refused, whether auto-confirm is on or off. Organizations that set a narrow schedule only to limit auto-confirm, and still took other requests by hand, will now see those requests refused. Before release, run the query from design.md's Risks section and tell the affected organizations:
  `SELECT id FROM organizations WHERE jsonb_array_length(settings->'reservations'->'schedule') > 0 AND NOT (settings->'reservations'->>'auto_confirm_enabled')::boolean`
- **Contract (`risk-areas.sh`: contract):**
  - `POST /api/reservations` has a new 422 code.
  - There is a new `GET /api/reservations/hours`.
  - The DTOs in `domain/dto/reservation.go` change.
  - The frontend (`types/reservation.ts`, `lib/api/reservations.ts`) and the MCP customer server ship in this same PR.
  - Any agent prompt or playbook may want a line saying "check `get_reservation_hours` first". The refusal text already tells the agent what to do.
- **Trust boundary / deploy (`risk-areas.sh`: deploy):**
  - The new route is readable by the agent role: the allowlist in `agent_routes_test.go` is widened, and the route accepts `reservations:read` OR `reservations:create`.
  - The data returned is the caller's own organization's opening hours, read through the org-scoped settings.
  - There is no new env var and no new wiring beyond the route registration.
- **Migrations:** none.
- **Sync / edge:** none. Reservations are cloud-only; `edge/compat.json` is untouched.
- **Irreversible effects:** none. Refused requests write nothing, because the contact touch rolls back.
- **Rollback:** revert the PR and release a new `cloud/v*` tag. Old `outside_schedule` rows remain readable either way.

## Assumptions & not verified
- The verification ran on the uncommitted working tree at `b1bdfe5`, not on commit `d51ff8b`. The cited lines match HEAD on spot checks, but a full re-verify was not done.
- Task 5.1, the focused security review, has no recorded findings.
- The full backend `make test` was not run; only the changed packages and the acceptance suite were.
- The red-first order for tasks 1.1, 2.1, 3.1 and 4.1 is unverifiable.
- Task 4.4: the modal fetch and the warning render have no automated test. The user reports that the manual browser check on the local cloud rig works. No other evidence exists.
- Weak scenarios:
  - Agent with only `reservations:create` reading the hours
  - `"schedule":[]` at the tool or HTTP level
  - Tenant scoping through the MCP tool path
  - A 422 with `next_opens_at: null` produced by the real backend
  - The modal warning and no-warning render (helper only)
- If loading the hours fails, the modal swallows the error (`.catch(() => {})`), so no warning is shown. This is intentional: the warning is advisory.
- `decide` enforces the raw `Reservations.Schedule`, while `Hours` returns `NormalizeSettings(...).Schedule`. These are identical today, but they could drift if normalization ever filters windows.
- No uncommitted changes in the worktree.

## Simple explanation
```mermaid
flowchart TD
  G[Guest asks the agent for a table] --> H[get_reservation_hours]
  H -->|GET /api/reservations/hours| S1[timezone + schedule for this org]
  G --> C[create_my_reservation]
  C -->|POST /api/reservations source=agent| V{Valid request?}
  V -- no --> E400[400 validation error]
  V -- yes --> K{Inside the schedule?<br/>empty schedule = any time}
  K -- no --> R[422 OUTSIDE_RESERVATION_HOURS<br/>+ next_opens_at, nothing stored]
  R --> T[Agent tells the guest the hours<br/>and offers the next opening]
  K -- yes --> P[Auto-confirm policy<br/>confirmed or requested]
  ST[Staff in CreateReservationModal] --> W{Outside the schedule?}
  W -- yes --> WARN[Warning shown, save still allowed]
  W -- no --> OK[No warning]
```
