# Design

## Context

See proposal.md for why. The current state that shapes the approach:

- **The hours setting already exists.** `reservations.schedule` is stored in the organization settings JSON. It is validated by `ordering.ValidateWindows` and read by `ReservationService.decide` (`backend/internal/domain/service/reservation_service.go:195`), which calls `reservation.Decide` (`backend/internal/domain/aggregate/reservation/policy.go:87`).
- **The schedule is only consulted when auto-confirm is on.** `Decide` returns `disabled` first. `decide` loads the timezone only when auto-confirm is on (UTC otherwise).
- **`decide` runs inside the create's unit of work, after `contacts.Touch`.** An error returned from it rolls the whole transaction back, so neither the contact nor the reservation is kept.
- **Ordering already solves "inside the hours?" and "when does it next open?".** `ordering.Evaluate(settings, loc, at)` (`backend/internal/domain/aggregate/ordering/ordering.go:214`) handles past-midnight windows, DST and a 7-day lookahead. Its refusal error `OutsideOrderingHoursError` (`backend/internal/domain/error/ordering_error.go:29`) is answered with `422` (`backend/internal/platform/handler/order_handler.go:591`). The customer MCP turns that answer into agent wording (`backend/internal/platform/mcpserver/tools_customer.go:678`).
- **Organization settings are scoped by tenant.** `OrganizationSettingsRepository.Get` reads `postgres.OrgID(ctx)` (`backend/internal/platform/postgres/repository/organization_settings_repository.go:40`).
- **Permissions.** The agent role holds `reservations:read` and `reservations:create`; managers hold `reservations:read` and `reservations:manage` (`backend/docs/api/reservations.md:52`).

## Goals / Non-Goals

**Goals:**
- One rule for "inside the reservation hours", shared by the backend refusal and by the auto-confirm policy (which no longer needs it).
- The agent learns the hours before booking, and gets a clear refusal when it books outside them anyway.
- Staff see a warning but are never blocked.

**Non-Goals:**
- No "restaurant opening hours" concept separate from the reservation schedule. The reservation schedule is the hours a table can be booked.
- No duration or last-seating logic. A reservation is a start time only.
- No change to staff MCP tools (`tools_reservations.go`). Staff bookings are never refused.
- No migration. Old `outside_schedule` rows stay as they are.

## Decisions

### D1. Check the hours inside `decide`, before the policy

`decide` will:
1. Always load the organization timezone for an agent request.
2. Call `reservation.CheckSchedule`.
3. Run `reservation.Decide` only when the check passes.

The error rolls the unit of work back, so the touched contact is not kept.

- *Alternative:* check before the unit of work, so the contact is never touched. Rejected: it adds a second settings read per create, and it changes `TestReservationService_Create_SettingsFailureStoresNothing`, which expects `Touch` before the settings read.

### D2. Reuse `ordering.Evaluate` for the check and for `next_opens_at`

`CheckSchedule` calls `ordering.Evaluate(dto.OrderTypeSettings{Schedule: schedule}, loc, startsAt)`, with `startsAt` as the "now" argument. This gives the spec's rules for free:
- The window is `[opens, closes)`: the closing minute is outside.
- Past-midnight windows count.
- `NextOpensAt` is the first opening strictly after `startsAt` and no later than `startsAt + 7 days`, or `nil`.
- Stored windows that don't parse are ignored. If none parse, any time is allowed, as ordering does.

### D3. Status `422`, code `OUTSIDE_RESERVATION_HOURS`

This matches `OUTSIDE_ORDERING_HOURS`: the input is valid, but the time is not available. The response body is:

```json
{ "error": "the reservation is outside the reservation hours", "code": "OUTSIDE_RESERVATION_HOURS", "next_opens_at": "2026-12-19T10:00:00-05:00" }
```

`next_opens_at` is `null` when nothing opens within 7 days. The time is serialized in the organization's zone, because `Evaluate` builds it with `loc`.

### D4. Validation errors win over the hours error

`reservation.ValidateRequest` already runs before the unit of work (`reservation_service.go:158`). An 80-person request at 07:00 therefore fails on `party_size` first. No new code is needed for this.

### D5. `outside_schedule` leaves `Decide`, but the value stays

The schedule branch is removed from `Decide`. The `PendingReasonOutsideSchedule` constant stays in `backend/internal/domain/dto/reservation.go:48`, with its comment changed to "set only before reservation-hours; kept so old rows read back". No migration is needed: the column is free text.

### D6. A dedicated read endpoint for the hours: `GET /api/reservations/hours`

- *Alternative:* expose `GET /api/organization/settings` to the agent. Rejected: that endpoint returns the whole settings document and needs settings permissions the agent must not get.

The new endpoint:
- returns only `{timezone, schedule}`;
- allows `RequireAnyPermission(ReservationsRead, ReservationsCreate)`;
- is registered before `/:id` (Gin 1.12 lets a static segment sit beside a parameter);
- is cloud-only, like the rest of `RegisterReservationRoutes`.

### D7. `get_reservation_hours` exists only in the customer toolset

It is registered in `registerCustomerReservationTools`. `TestNewMCPServer_FullToolsetKeepsStaffToolsAndAddsZones` asserts that no customer tool name appears in the full toolset, so it must not be registered there. The tool takes `noInput` and calls `c.Get(ctx, "/api/reservations/hours", nil)`. It passes the backend JSON through unchanged with `jsonOK`.

Its description is exactly:

> Read the restaurant's reservation hours: the timezone and the weekly windows (day, opens, closes) in which a table can start. An empty schedule means any time. Call this before offering or booking a time; a booking outside these windows is refused.

### D8. Refusal wording in `create_my_reservation`

When the backend answers `422` with code `OUTSIDE_RESERVATION_HOURS`, the tool returns an error with one of these texts:

- With `next_opens_at`:

  > the requested time is outside the restaurant's reservation hours; no reservation was created. The restaurant next takes reservations at <next_opens_at RFC 3339>. Tell the customer and offer a time inside the hours from get_reservation_hours.

- With `next_opens_at` `null`:

  > the requested time is outside the restaurant's reservation hours; no reservation was created. No reservation hours open in the next seven days. Tell the customer and offer a time inside the hours from get_reservation_hours.

Any other error goes to `backendFailure` as today.

The `create_my_reservation` description gains one sentence at the end: "Check get_reservation_hours first: a time outside the reservation hours is refused."

### D9. Staff warning computed in the browser

`CreateReservationModal` fetches `GET /api/reservations/hours` once when it mounts. The modal is mounted only while open (`ReservationsPageClient.tsx:661`). The warning is computed locally with a new pure helper, `scheduleWarning(schedule, day, time)`, in `frontend/lib/reservations/hours.ts`. The wall-clock `day` and `time` are already in the organization's timezone (the modal builds `starts_at` from them with `startsAtInZone`), so no time-zone math is needed.

Inside rule, mirroring the backend:
- Minute `m` of `time` on weekday `d` of `day` is inside if:
  - a window with `day == d` and `opens <= closes` has `opens <= m < closes`; or
  - a window with `day == d` that runs past midnight has `m >= opens`; or
  - a past-midnight window on the previous weekday has `m < closes`.
- An empty schedule, or one where no window parses, gives no warning.

The warning text, shown under the time input:
- When the weekday has windows: `Fuera del horario de reservas (Sábado: 10:00–22:00)`. Several windows are joined with `, ` in the order `sortSchedule` gives. The day label comes from `DAYS`.
- When the weekday has no window starting that day: `Ese día no hay horario de reservas`.

The warning sits in a full-width `<p>` styled with `color: var(--color-warning-text)` and `margin: 0`. It never disables the save button.

If loading the hours fails, no warning is shown and nothing else changes. The warning helps staff; it does not guard anything.

The modal itself has no component test. The project has no React test setup (`pnpm test` runs `node --test` on `*.test.ts`). The warning's logic is pinned by `hours.test.ts`, and the wiring by the manual check in task 4.4. This is accepted.

### D10. Settings page copy

`ReservationSettingsPageClient.tsx`:
- Line 96, the header paragraph, becomes:

  > Qué reservas del agente confirma el agente sin esperar al equipo. Las demás llegan al tablero como solicitudes. Fuera del horario de reservas, el agente no toma la reserva.

- Lines 275–278, the "Horario" paragraph, become:

  > El agente solo toma reservas que empiezan dentro de estas franjas, en la zona horaria del restaurante ({timezone}); fuera de ellas le dice al cliente cuándo puede reservar. El equipo puede crear reservas a cualquier hora. Sin franjas: a cualquier hora. Si el cierre es antes de la apertura, la franja termina al día siguiente.

## Implementation Map

### §1 Backend domain: the hours check

- `backend/internal/domain/error/reservation_error.go`: add the error after `ReservationTransitionError`:
  ```go
  var ErrOutsideReservationHours = errors.New("outside reservation hours")

  // OutsideReservationHoursError: NextOpensAt is nil when no window opens within a week of the requested time.
  type OutsideReservationHoursError struct{ NextOpensAt *time.Time }
  func (e *OutsideReservationHoursError) Error() string { return "the reservation is outside the reservation hours" }
  func (e *OutsideReservationHoursError) Unwrap() error { return ErrOutsideReservationHours }
  ```
  Add `"time"` to the imports, and put the `var` inside the existing `var (...)` block.
- `backend/internal/domain/aggregate/reservation/policy.go`:
  - Add the check:
    ```go
    // CheckSchedule refuses an agent request outside a non-empty schedule; validateStartsAt has already passed.
    func CheckSchedule(schedule []dto.OpeningWindow, req *dto.CreateReservationRequest, now time.Time, loc *time.Location) error
    ```
    It does the following:
    1. Returns `nil` when `len(schedule) == 0`.
    2. Parses `startsAt` with `validateStartsAt(req.StartsAt, now)` (`reservation.go:260`) and returns that error if any.
    3. Computes `a := ordering.Evaluate(dto.OrderTypeSettings{Schedule: schedule}, loc, startsAt)`.
    4. Returns `nil` if `a.Available`, else `&domainError.OutsideReservationHoursError{NextOpensAt: a.NextOpensAt}`.
  - In `Decide` (`policy.go:87-121`), delete the `outside_schedule` branch (lines 106-108). Update the doc comment to "checks an agent request that is inside the hours against the policy".
- Leave `backend/internal/domain/service/staff_notification_messages.go:133` (the `PendingReasonOutsideSchedule` label "Fuera del horario de atención") and `migrations/cloud/000080_add_reservation_pending_reason.up.sql` unchanged: old rows still notify and read back with that value.
- `backend/internal/domain/dto/reservation.go:48`: comment `PendingReasonOutsideSchedule` as kept for rows stored before reservation-hours. Add after `ReservationSettingsPatch`:
  ```go
  // ReservationHours is what the agent and the staff form read: the schedule in the organization's timezone.
  type ReservationHours struct {
      Timezone string          `json:"timezone"`
      Schedule []OpeningWindow `json:"schedule"`
  }
  ```
- `backend/internal/domain/service/reservation_service.go`:
  - `decide` (`:195-213`):
    - Always run `loc, err = time.LoadLocation(view.Timezone)`, with the existing error wrap.
    - Then `if err := reservation.CheckSchedule(view.Reservations.Schedule, req, now, loc); err != nil { return reservation.Decision{}, err }`.
    - Then the existing `reservation.Decide(...)` call, unchanged.
  - Add after `location` (`:405`):
    ```go
    func (s *ReservationService) Hours(ctx context.Context) (*dto.ReservationHours, error)
    ```
    It reads `s.settings.Get(ctx)`. On error it wraps as `fmt.Errorf("%w: read reservation hours: %w", domainError.ErrReservationOperation, err)`. It returns `&dto.ReservationHours{Timezone: view.Timezone, Schedule: reservation.NormalizeSettings(view.Reservations).Schedule}`, which gives `[]`, never `null`.
- Tests:
  - `backend/internal/domain/service/reservation_service_auto_confirm_test.go`:
    - In `TestReservationService_Create_AutoConfirmPolicy`, delete the two cases that expect `PendingReasonOutsideSchedule` ("outside the schedule", "after a window past midnight closes"). Their behaviour moves to the new test below; the user approved this behaviour change in this change.
    - Add `TestReservationService_Create_OutsideReservationHours`, a table test using `newAutoConfirmFixture` (copy the fixture usage from `TestReservationService_Create_AutoConfirmPolicy`), with these cases:

      | Case | Setup | Expected |
      |---|---|---|
      | seven in the morning | schedule `sat 10:00-22:00`, policy on | error; `NextOpensAt` = `crmAt(t,14,10,0)` |
      | auto-confirm off | `reservationSettingsDefaults()` + the same schedule | error |
      | the closing minute | starts `crmAt(t,14,22,0)` | error; `NextOpensAt` = `crmAt(t,21,10,0)` |
      | a closed day | Monday `crmAt(t,9,13,0)` | error; `NextOpensAt` = `crmAt(t,14,10,0)` |
      | after a past-midnight window closes | `fri 18:00-02:00`, starts `crmAt(t,14,3,0)` | error |

      Each error case asserts:
      - `errors.As` gives `*domainError.OutsideReservationHoursError` with the expected `NextOpensAt`;
      - `f.repo` `Create` and `LockDayAndCountGuests` are not called;
      - `f.live.statuses()` is empty.

      Each error case expects `f.contacts.EXPECT().Touch(...).Once()`, because the check runs after `Touch` inside the unit of work. Use the same expectation as in `TestReservationService_Create_CountFailureStoresNothing`.

      Add a case "no schedule" (`reservationSettingsDefaults()`, Saturday `crmAt(t,14,7,0)`): `f.acceptsCreate()`, stored `requested` / `disabled`. Add a case "inside the hours, policy off" (Saturday 13:00, defaults + schedule): `f.acceptsCreate()`, stored `requested` / `disabled`. Add a case "a window past midnight" (`fri 18:00-02:00`, Saturday 01:00, policy on, guests 0, countDay 14): stored `confirmed`.
    - Add `TestReservationService_Hours`, with these cases:
      - the schedule and `crmTimezone` are returned;
      - an empty or nil schedule returns `[]` (non-nil);
      - a settings failure returns `ErrReservationOperation`.

### §2 Backend HTTP: refusal, hours endpoint, docs

- `backend/internal/platform/handler/reservation_handler.go`:
  - In `respondCRMError` (`:194`), add a case before `default`:
    ```go
    var outside *domainError.OutsideReservationHoursError
    ...
    case errors.As(err, &outside):
        c.JSON(http.StatusUnprocessableEntity, gin.H{"error": outside.Error(), "code": "OUTSIDE_RESERVATION_HOURS", "next_opens_at": outside.NextOpensAt})
    ```
  - Add `HoursHandler` after `VisitedHandler` (`:140`). It calls `h.reservations.Hours(c.Request.Context())`, sends errors to `respondCRMError(c, "reading reservation hours", err)`, and answers `200` with the result.
- `backend/internal/bootstrap/routes_cloud.go:170`: insert this line before the `GET "/:id"` line:
  ```go
  r.GET("/hours", handler.RequireAnyPermission(permissions.ReservationsRead, permissions.ReservationsCreate), reservations.HoursHandler)
  ```
- `backend/internal/bootstrap/testdata/routes_cloud.golden`: add this line after line 159 (`GET /api/reservations/:id ...`), keeping the file's sort order:
  ```
  GET /api/reservations/hours laguna-escondida/backend/internal/platform/handler.(*ReservationHandler).HoursHandler-fm
  ```
  The order is checked by `internal/bootstrap/app_test.go:110`.
- `backend/internal/bootstrap/reservation_routes_test.go`: add `{http.MethodGet, "/api/reservations/hours"}` to `reservationRoutes()`, which makes `TestRegisterReservationRoutes_AbsentOnTheEdge` cover it.
- `backend/internal/platform/handler/reservation_handler_test.go`:
  - Leave `newReservationRig(t, roles)` (`:31`) and `post(source)` behaving as today, so the existing rig tests keep passing. `post` books `now+48h` on any weekday and must not meet a schedule.
  - Add `func newReservationRigWithSchedule(t *testing.T, roles []int, schedule []dto.OpeningWindow) *reservationRig`. It holds today's body of `newReservationRig`, with the settings mock returning `&dto.OrganizationSettingsView{Timezone: "America/Bogota", Reservations: dto.ReservationSettings{Schedule: schedule}}`. `newReservationRig` becomes `return newReservationRigWithSchedule(t, roles, nil)`.
  - In `newReservationRigWithSchedule`, also register the hours route, with the same inline role middleware as the `POST`:
    ```go
    rig.router.GET("/api/reservations/hours",
        func(c *gin.Context) { c.Set("role_ids", roles) },
        RequireAnyPermission(permissions.ReservationsRead, permissions.ReservationsCreate),
        NewReservationHandler(svc).HoursHandler)
    ```
  - Add `func (r *reservationRig) postAt(source, startsAt string) *httptest.ResponseRecorder` (the body of `post` with the given `starts_at`), and make `post` call `r.postAt(source, time.Now().Add(48*time.Hour).Format(time.RFC3339))`.
  - Add `func nextSaturdayAt(t *testing.T, hour int) time.Time`. It loads `America/Bogota`, starts from `time.Now().In(loc).AddDate(0, 0, 3)`, steps one day at a time until the weekday is Saturday, and returns that date at `hour:00` in `loc`.
  - Add these tests:
    - `TestReservationHandler_Create_OutsideHoursIs422`:
      1. Build the rig with `newReservationRigWithSchedule(t, []int{permissions.RoleAgent}, []dto.OpeningWindow{{Day: "sat", Opens: "10:00", Closes: "22:00"}})`.
      2. Expect `Touch` once, as `expectStored` does, but not `Create`.
      3. `postAt("agent", nextSaturdayAt(t, 7).Format(time.RFC3339))` answers `422` with `code` `OUTSIDE_RESERVATION_HOURS`.
      4. `next_opens_at` is parsed with `time.Parse(time.RFC3339, ...)` and `.Equal(nextSaturdayAt(t, 10))`.
    - `TestReservationHandler_Hours_Permissions`, a table over roles using the same schedule:
      - `[]int{permissions.RoleAgent}` gives 200, and the body holds `"sat"` and `America/Bogota`.
      - `[]int{permissions.RoleManager}` gives 200.
      - `[]int{permissions.RoleCooker}` gives 403.
- Acceptance: `backend/test/acceptance/reservations/hours_test.go` (new; copy the setup of `auto_confirm_test.go:137`). Times are built with `localDay(t, 1)` and `at(day, hour, minute)` (`reservations_test.go:22,30`), which use the `bogota` zone the seeded restaurants already rely on. Compare `next_opens_at` as an instant (`time.Parse(time.RFC3339, …)` then `.Equal`), never as a string. Keys: `r.agentKey` for agent calls, `r.managerKey` for staff calls and reads.
  - Add `func (c *cloud) setReservationSchedule(r *restaurant, windows []dto.OpeningWindow)`. It patches `/api/organization/settings` with `{"reservations":{"schedule":windows}}` using `r.managerKey` and requires `200`. Copy `enableAutoConfirm` (`auto_confirm_test.go:50`).
  - Add `func everyDay(opens, closes string) []dto.OpeningWindow`, returning one window per day code `mon`…`sun`, so "tomorrow" is inside the schedule whatever the weekday.
  - `TestReservations_AnAgentBookingOutsideTheHoursIsRefused`, with `tomorrow := localDay(t, 1)` and `c.setReservationSchedule(r, everyDay("10:00", "22:00"))`, auto-confirm left off:
    - `c.withKey(r.agentKey, POST, "/api/reservations", agentBody(4, at(tomorrow, 7, 0)))` gives `422`, with `code` `OUTSIDE_RESERVATION_HOURS` and `next_opens_at` equal to `at(tomorrow, 10, 0)`.
    - `GET /api/reservations?date=<tomorrow as YYYY-MM-DD>` as the manager has an empty `reservations` list.
    - `GET /api/contacts?search=573005551234` as the manager has an empty `contacts` list.
    - `c.staffReservationFor(r, 4, at(tomorrow, 7, 0))` is `confirmed`.
    - `c.agentReservationFor(r, 4, at(tomorrow, 13, 0))` succeeds, `requested` with `pending_reason` `disabled`.
  - `TestReservations_TheHoursAreReadPerOrganization`:
    - Restaurant `a` gets `[{sat 10:00 22:00}]` and `b` gets `[{sat 18:00 23:00}]`.
    - `GET /api/reservations/hours` with `a.agentKey` gives `200`, a `schedule` equal to A's single window, and `timezone` `America/Bogota`.
    - `c.call(GET, "/api/reservations/hours", nil, nil)`, with no credentials, gives `401`.
  - `TestReservations_AnOldOutsideScheduleReasonReadsBack`: see task 2.4.
- `backend/docs/api/reservations.md`:
  - Endpoint table (`:62`): add `GET /api/reservations/hours`, permission `reservations:read` or `:create`.
  - Add a section "## Reservation hours" before "## Auto-confirm policy" (`:342`). It covers the response example and what an empty schedule means, plus a 403 row.
  - Create errors (`:329`): add a `422 OUTSIDE_RESERVATION_HOURS` row and a JSON example (D3 body).
  - Policy table (`:353`): delete the `outside_schedule` row and add a sentence: agent requests outside the schedule are refused before the policy runs, and `outside_schedule` appears only on reservations stored before this change.
- `backend/docs/api/organization-settings.md:3`: change "the WhatsApp auto-confirm policy" to "the agent's reservation hours and auto-confirm policy".
- `backend/docs/examples/curl-examples.md`: after "Turn On Reservation Auto-confirm" (`:1191`), add:
  - "### Read Reservation Hours", a curl of `GET /api/reservations/hours` showing the `200` body;
  - the agent `422` example.

### §3 Customer MCP: `get_reservation_hours` and refusal wording

- `backend/internal/platform/mcpserver/tools_customer_reservations.go`:
  - In `registerCustomerReservationTools` (`:67`), before `create_my_reservation`, register `get_reservation_hours` with `noInput` and the D7 description. The body:
    ```go
    body, err := c.Get(ctx, "/api/reservations/hours", nil)
    if err != nil { return backendFailure("the reservation hours could not be loaded", err) }
    return jsonOK(body, nil)
    ```
    `jsonOK` (`tools_customer.go:158`) takes `([]byte, error)`.
  - In `create_my_reservation`, replace `if err != nil { return backendFailure("the reservation was not created", err) }` with:
    ```go
    if err != nil {
        if refusal := reservationHoursRefusal(err); refusal != nil { return toolError(refusal) }
        return backendFailure("the reservation was not created", err)
    }
    ```
    Append D8's extra sentence to the description.
  - Add this function at the end of the file:
    ```go
    // reservationHoursRefusal words the backend's 422 OUTSIDE_RESERVATION_HOURS for the agent, or nil for any other error.
    func reservationHoursRefusal(err error) error
    ```
    It does the following:
    1. Uses `errors.As` to get `*APIError` (`client.go:172`).
    2. Returns `nil` unless `Status == http.StatusUnprocessableEntity && refusalCode(apiErr) == "OUTSIDE_RESERVATION_HOURS"`.
    3. Decodes `{"next_opens_at": *time.Time}` from `apiErr.Body`.
    4. Returns `errors.New` with D8's text, formatting the time with `time.RFC3339`.
- `backend/internal/platform/mcpserver/tools_customer_test.go:339`: add `"get_reservation_hours"` to `customerToolNames`, in alphabetical position after `"get_product_photos"`. Rename `TestNewMCPServer_CustomerToolsetIsExactlyTheTwelveTools` to `...TheThirteenTools`.
- `backend/internal/platform/mcpserver/tools_customer_reservations_test.go`:
  - The empty-schedule case of `get_reservation_hours` is covered at the service level (`TestReservationService_Hours`, "nil schedule reads as empty"): the tool passes the backend body through unchanged, so no MCP case is added for it.
  - In `reservationBackend` (`:42`), add these branches:
    - `GET /api/reservations/hours` answers `200 {"timezone":"America/Bogota","schedule":[{"day":"sat","opens":"10:00","closes":"22:00"}]}`.
    - A `POST /api/reservations` whose `starts_at` ends in `T07:00:00-05:00` answers `422 {"error":"...","code":"OUTSIDE_RESERVATION_HOURS","next_opens_at":"2026-12-19T10:00:00-05:00"}`.
    - One whose `starts_at` ends in `T06:00:00-05:00` answers the same with `"next_opens_at":null`.
  - Add these tests:
    - `TestGetReservationHours_ReturnsTheSchedule`: called with `connectCustomer(t, backend, map[string]string{})` (no customer headers). Asserts `America/Bogota` and `"sat"` appear and no `POST` reached the backend.
    - `TestCreateMyReservation_OutsideTheHours`: subtests "with a next opening" (expects `isErr`, the text contains `no reservation was created`, `2026-12-19T10:00:00-05:00` and `get_reservation_hours`) and "no opening this week" (expects `isErr`, text contains `No reservation hours open in the next seven days`).
    - `TestCustomerTools_GetReservationHoursIsNotAStaffTool`: the full toolset's names do not contain `get_reservation_hours`. This is already covered by `TestNewMCPServer_FullToolsetKeepsStaffToolsAndAddsZones` once the name is in `customerToolNames`, so make this an assertion in that existing loop and add no new function.
- `backend/docs/mcp-server.md`:
  - `:16`: "12 customer tools" becomes "13 customer tools".
  - After the `get_ordering_availability` row (`:169`), add a `get_reservation_hours` row: no arguments, no headers, `GET /api/reservations/hours`.
  - In the `create_my_reservation` row (`:175`), add "refused outside the reservation hours with `next_opens_at`".

### §4 Frontend: staff warning and copy

- `frontend/types/reservation.ts`: add
  ```ts
  export interface ReservationHours { timezone: string; schedule: OpeningWindow[] }
  ```
  importing `OpeningWindow` from `./organizationSettings`.
- `frontend/app/api/reservations/hours/route.ts` (new; copy the `GET` of `frontend/app/api/reservations/route.ts`): `export async function GET() { return serverApiRequest<ReservationHours>("/reservations/hours"); }`
- `frontend/lib/api/reservations.ts`: add `hours(): Promise<ReservationHours> { return apiRequest<ReservationHours>("/reservations/hours"); }`
- `frontend/lib/reservations/hours.ts` (new):
  ```ts
  export function scheduleWarning(schedule: OpeningWindow[], day: string, time: string): string | null
  ```
  It implements D9 using `parseClock`, `isPastMidnight`, `sortSchedule`, `DAYS` and `dayLabel`. `pnpm test` runs plain `node --test`, so the `@/` alias does not resolve: import them with `import { … } from "../deliveries/schedule.ts"` and types with `import type { DayCode, OpeningWindow } from "../../types/organizationSettings.ts"`, as `reservations.test.ts` does. It returns `null` when `parseClock(time)` is `null` or `day` does not match `/^\d{4}-\d{2}-\d{2}$/`, because the modal's time is `""` while staff type. The weekday of `day` (`YYYY-MM-DD`) comes from `new Date(Date.UTC(y, m-1, d)).getUTCDay()`, mapped Sunday=0 → `"sun"`. It returns `null` when the time is inside the hours, when the schedule is empty, or when no window parses.
- `frontend/lib/reservations/hours.test.ts` (new; copy the imports style of `frontend/lib/reservations/reservations.test.ts`).
- `frontend/components/reservations/CreateReservationModal.tsx`:
  - Import `useEffect` and `scheduleWarning`.
  - Add `const [schedule, setSchedule] = useState<OpeningWindow[]>([]);`.
  - Add `useEffect(() => { reservationsApi.hours().then((h) => setSchedule(h.schedule)).catch(() => {}); }, []);`.
  - Compute `const hoursWarning = scheduleWarning(schedule, date, time);`.
  - Right after the "Hora" `<Input>` (`:150-157`), render `{hoursWarning && <p style={{ gridColumn: "1 / -1", margin: 0, color: "var(--color-warning-text)" }}>{hoursWarning}</p>}`.
- `frontend/components/reservations/ReservationSettingsPageClient.tsx`: replace the two paragraphs at `:96-99` and `:275-278` with the D10 texts.

## Security

The trust boundaries this change adds or alters:

1. **New read endpoint `GET /api/reservations/hours`** (tenant scoping, roles).
   - *Lower-trust principal:* any authenticated JWT or API-key holder of an organization, including the customer agent's org API key.
   - *Input:* none. The organization comes only from the authenticated context.
   - *Control:* `JWTAuthMiddleware` plus `RequireAnyPermission(ReservationsRead, ReservationsCreate)` (`routes_cloud.go`), and `OrganizationSettingsRepository.get` filters on `postgres.OrgID(ctx)` (`organization_settings_repository.go:40`).
   - *Protected resource:* other organizations' settings. The endpoint returns only `timezone` and `schedule`, never ordering, payment or auto-confirm fields.
   - *If the control fails:* one restaurant could read another's reservation hours. That data is low-sensitivity, since it is public opening hours, but it would still be a tenant-isolation break.
   - *Attack classes considered* (DATA-ISOLATION-AND-LIFECYCLE.md): cross-tenant object read (there is no id parameter), and over-broad derived data (the DTO is a narrow projection, not the settings document).
   - *Tests:* `TestReservations_TheHoursAreReadPerOrganization` (other org, unauthenticated) and `TestReservationHandler_Hours_Permissions` (wrong role).
2. **New customer MCP tool `get_reservation_hours`** (MCP tools).
   - *Lower-trust principal:* the guest chatting with the agent. They control model input, so they effectively control tool calls.
   - *Action:* a no-argument read.
   - *Control:* the tool takes `noInput`, so there is nothing to inject into a path or query. It runs under the customer deployment's org API key (`caller_key.go`), so it cannot reach another organization.
   - *Protected resource:* other tenants; staff-only data.
   - *If the control fails:* nothing beyond reading this restaurant's own public hours.
   - *Attack classes considered* (AI-AND-LLM.md): tool-argument injection (no arguments); excessive agency and confused deputy (read-only, same identity as the existing customer tools); MCP metadata as policy (the tool description guides the model, but the hours refusal is enforced in `ReservationService.decide`, not by the prompt).
3. **Agent create refusal** (alters an existing MCP-reachable write).
   - The refusal is a deterministic server-side check in `reservation.CheckSchedule`, called from `ReservationService.decide` for every `source` `agent` request whatever the channel. A guest who talks the model into booking at 07:00 still gets `422`.
   - Staff sources skip the check by design. Only callers with `reservations:manage` can create them, enforced in `ReservationHandler.CreateHandler` (`reservation_handler.go:49`).
   - The `next_opens_at` in the error is the caller organization's own data.

No facts outside the repo are relied on, so there is nothing to mark as needs validation.

## Risks / Trade-offs

- [The agent was running with an old prompt that never checks hours] → The refusal text tells it what to do. The tool description says to call `get_reservation_hours` first. The behaviour is still correct without a prompt change.
- [A restaurant set a narrow schedule only to limit auto-confirm (for example "auto-confirm only at lunch") and still wants to take dinner requests by hand] → After this change those dinner requests are refused instead of left for staff. The settings copy (D10) makes the new meaning clear. A manager who relied on the old meaning must widen the schedule. List any affected organizations before release with `SELECT id FROM organizations WHERE jsonb_array_length(settings->'reservations'->'schedule') > 0 AND NOT (settings->'reservations'->>'auto_confirm_enabled')::boolean` and tell them.
- [The browser warning and the backend rule drift apart] → Both are pinned by the same cases: the past-midnight, closing-minute and closed-day cases appear in both `hours.test.ts` and the service test.
- [The touched contact is written and then rolled back on refusal] → One wasted write per refused request. This is accepted in exchange for a single settings read (D1).

## Migration Plan

- No schema or data migration.
- Deploy backend and frontend together in one cloud release. The customer MCP server is part of the backend image.
- Rollback: redeploy the previous image. Rows written meanwhile are ordinary reservations. The only new behaviour, refusals, leaves nothing stored.
