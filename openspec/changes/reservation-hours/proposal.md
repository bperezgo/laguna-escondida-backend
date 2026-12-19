# Proposal

## Why

A guest can book a table for 7:00 at a restaurant that opens at 10:00. The reservation schedule (Reservas › Ajustes) exists, but it only feeds the auto-confirm policy, and only while that policy is on. With the policy on, the agent stores the request as `requested` / `outside_schedule` and tells the guest that staff will confirm it, when the only possible answer is no. With the policy off, the schedule is ignored completely. The agent can't read the hours either, so it can't offer a valid time before it books.

## What Changes

- **Agent bookings outside the reservation schedule are refused.** `POST /api/reservations` with `source` `agent` whose `starts_at` falls outside a non-empty `reservations.schedule` (read in the organization's timezone) fails with `422` and a new error code `OUTSIDE_RESERVATION_HOURS`, the same status the ordering-hours refusal uses. The error carries the next opening of a window on or after the requested time, so the agent can offer it. Nothing is stored. This holds whether auto-confirm is on or off. An empty schedule still means any time. **BREAKING** for the agent's flow: a request that used to be stored as `requested` / `outside_schedule` is now refused.
- **The `outside_schedule` rule leaves the auto-confirm policy.** An agent request that reaches the policy is already inside the schedule. Reservations already stored with `pending_reason` `outside_schedule` still read back unchanged.
- **The agent can read the reservation hours.** A new customer tool, `get_reservation_hours`, returns the schedule's windows and the organization's timezone. Its backing endpoint is readable by the agent role. `create_my_reservation` turns `OUTSIDE_RESERVATION_HOURS` into an instruction to tell the guest the hours and the next opening.
- **Staff can still book outside the hours, with a warning.** Staff-entered reservations (`phone`, `walk_in`, `staff`) are never refused for the time. In `CreateReservationModal`, a date and time outside the schedule shows a warning ("Fuera del horario de reservas") with the day's windows. Staff can still save, for example for a private event.
- The settings page copy says the schedule now limits agent bookings as well as auto-confirm.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `reservations`:
  - The reservation schedule becomes a hard limit for `agent` bookings and a warning for staff ones.
  - Auto-confirm loses rule 4 (`outside_schedule`).
  - A new requirement covers reading the reservation hours (`GET /api/reservations/hours`).
- `customer-agent-access`:
  - The customer toolset grows from twelve to thirteen tools with `get_reservation_hours`.
  - `create_my_reservation` explains the hours refusal to the agent.

## Impact

- **API**:
  - `POST /api/reservations` gains a `422 OUTSIDE_RESERVATION_HOURS` response for `agent` requests.
  - New read endpoint for the reservation hours.
  - `backend/docs/api/reservations.md` is updated in the same PR.
- **Agent behaviour**:
  - The customer runtime gets a new tool and a new error to explain to the guest.
  - The playbook or prompt text that talks about reservations may need a line about checking the hours first.
- **Trust boundary**:
  - Yes: MCP tools (a new customer-server tool) and roles (a new endpoint the agent role can read).
  - The data returned is the organization's own public opening hours, scoped to the caller's organization.
  - No auth, payment, webhook or sync change.
- **Edge**: none. Reservations are cloud-only.

Touches:
- `backend/internal/domain/aggregate/reservation/policy.go`
- `backend/internal/domain/aggregate/ordering/ordering.go` (reuses `Evaluate`, read only)
- `backend/internal/domain/service/reservation_service.go`
- `backend/internal/domain/dto/reservation.go`
- `backend/internal/domain/error/`
- `backend/internal/platform/handler/reservation_handler.go`
- `backend/internal/bootstrap/routes_cloud.go` and `testdata/routes_cloud.golden`
- `backend/internal/platform/mcpserver/tools_customer_reservations.go`
- `backend/docs/api/reservations.md`
- `backend/docs/mcp-server.md`
- `frontend/components/reservations/CreateReservationModal.tsx`
- `frontend/components/reservations/ReservationSettingsPageClient.tsx`
- `frontend/lib/reservations/`
- `frontend/lib/api/reservations.ts`

Depends on: none.
