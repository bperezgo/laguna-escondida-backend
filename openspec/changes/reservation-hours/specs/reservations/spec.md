## ADDED Requirements

### Requirement: An agent booking must fall inside the reservation schedule

When a reservation with `source` `agent` is created and `reservations.schedule` is not empty, its `starts_at`, read in the organization's timezone, SHALL fall inside one of the schedule's windows. Otherwise it SHALL be refused with `422`, code `OUTSIDE_RESERVATION_HOURS`, and `next_opens_at`: the first window opening after `starts_at` within seven days, or `null`. Nothing SHALL be stored. This SHALL hold whether auto-confirm is on or off.

#### Scenario: Seven in the morning

- **WHEN** the schedule has Saturday 10:00–22:00 and the agent requests a table for Saturday 07:00
- **THEN** the response is `422` with code `OUTSIDE_RESERVATION_HOURS` and `next_opens_at` Saturday 10:00 in the organization's timezone, and no reservation or contact is stored

#### Scenario: Auto-confirm is off

- **WHEN** auto-confirm was never enabled, the schedule has Saturday 10:00–22:00, and the agent requests Saturday 07:00
- **THEN** the response is `422` with code `OUTSIDE_RESERVATION_HOURS` and nothing is stored

#### Scenario: Inside the hours

- **WHEN** the schedule has Saturday 10:00–22:00 and the agent requests Saturday 13:00
- **THEN** the reservation is stored, and its status follows the auto-confirm policy

#### Scenario: The closing minute

- **WHEN** the schedule has Saturday 10:00–22:00 and the agent requests Saturday 22:00
- **THEN** the response is `422` with code `OUTSIDE_RESERVATION_HOURS` and `next_opens_at` is the next window's opening

#### Scenario: A window past midnight

- **WHEN** the schedule has Friday 18:00–02:00 and the agent requests Saturday 01:00
- **THEN** the reservation is stored

#### Scenario: A closed day

- **WHEN** the schedule has only Saturday 10:00–22:00 and the agent requests Monday 13:00
- **THEN** the response is `422` with code `OUTSIDE_RESERVATION_HOURS` and `next_opens_at` is the following Saturday 10:00

#### Scenario: No schedule

- **WHEN** the schedule is empty and the agent requests a table for Saturday 07:00
- **THEN** the reservation is stored, and its status follows the auto-confirm policy

#### Scenario: Validation comes first

- **WHEN** the schedule has Saturday 10:00–22:00 and the agent requests Saturday 07:00 with `party_size` 80
- **THEN** the response is a validation error naming `party_size`, not `OUTSIDE_RESERVATION_HOURS`

### Requirement: Staff can book outside the reservation schedule

A reservation created with `source` `phone`, `walk_in` or `staff` SHALL NOT be refused for its time of day. When the reservations page's create form holds a date and time outside a non-empty schedule, it SHALL show "Fuera del horario de reservas" with that day's windows, or "Ese día no hay horario de reservas" when the day has none. Staff SHALL still be able to save it.

#### Scenario: A private breakfast

- **WHEN** the schedule has Saturday 10:00–22:00 and a manager creates a reservation with `source` `phone` for Saturday 07:00
- **THEN** it is stored `confirmed`

#### Scenario: The form warns

- **WHEN** the schedule has Saturday 10:00–22:00 and a manager picks Saturday 07:00 in the create form
- **THEN** the form shows "Fuera del horario de reservas" with "10:00–22:00", and the save button stays enabled

#### Scenario: No warning inside the hours

- **WHEN** the manager picks Saturday 13:00 in the same form
- **THEN** no hours warning is shown

### Requirement: The reservation hours can be read

`GET /api/reservations/hours` SHALL return the organization's `timezone` and its reservation `schedule` (the same windows as in `reservations.schedule`, empty meaning any time). A caller with `reservations:read` or `reservations:create` SHALL be allowed. Any other caller SHALL get `403`. The data SHALL be the caller's organization's only. The endpoint SHALL be served in the cloud only.

#### Scenario: The agent reads the hours

- **WHEN** a caller with only `reservations:create` reads the hours of an organization whose schedule has Saturday 10:00–22:00
- **THEN** the response is `200` with that window and the organization's timezone

#### Scenario: Staff read the hours

- **WHEN** a user with only `reservations:read` reads the hours
- **THEN** the response is `200`

#### Scenario: Without either permission

- **WHEN** a user with neither `reservations:read` nor `reservations:create` reads the hours
- **THEN** the response is `403`

#### Scenario: Unauthenticated

- **WHEN** a request without credentials reads the hours
- **THEN** the response is `401`

#### Scenario: Two restaurants

- **WHEN** organization A's schedule has Saturday 10:00–22:00, B's has Saturday 18:00–23:00, and a caller of A reads the hours
- **THEN** the response holds only A's window

## MODIFIED Requirements

### Requirement: Staff set the reservation auto-confirm policy

`GET /api/organization/settings` SHALL include a `reservations` section with
`auto_confirm_enabled` (boolean, default `false`), `max_party_size` (integer
1–50, default 8), `min_notice_minutes` (integer 0–10080, default 120),
`daily_guest_cap` (positive integer, or null) and `schedule` (a list of
opening windows in the format and with the validation of the ordering
schedules; empty means any time). The schedule limits agent bookings whether
or not auto-confirm is enabled. An organization with no saved section
SHALL read these defaults. Changing it through `PATCH
/api/organization/settings` SHALL require `settings:reservations:update`,
granted to admins and managers. Enabling the policy without a
`daily_guest_cap`, or saving any field out of range, SHALL be rejected with a
validation error naming the field, saving nothing. The section SHALL be
served in the cloud only.

#### Scenario: Turning auto-confirm on

- **WHEN** a manager patches `reservations` with `auto_confirm_enabled: true` and `daily_guest_cap: 120`
- **THEN** the settings are saved, with `max_party_size` 8 and `min_notice_minutes` 120

#### Scenario: Enabled without a cap

- **WHEN** a manager patches `reservations` with `auto_confirm_enabled: true` and no `daily_guest_cap`
- **THEN** the request fails with a validation error naming `daily_guest_cap` and the settings are unchanged

#### Scenario: Without the permission

- **WHEN** a user without `settings:reservations:update` patches `reservations`
- **THEN** the response is `403` and nothing changes

#### Scenario: Setting hours with auto-confirm off

- **WHEN** a manager patches `reservations` with only `schedule` Saturday 10:00–22:00
- **THEN** the schedule is saved and `auto_confirm_enabled` stays `false`

### Requirement: An agent request that meets the policy is confirmed at once

When a reservation with `source` `agent` is created, from any channel, and is
not refused for the schedule, the system SHALL store it `confirmed` if all of
these hold. Otherwise it SHALL store it `requested`, with a `pending_reason`
naming the first rule that failed, in this order:

1. `disabled`: the policy is enabled.
2. `party_size`: `party_size` is at most `max_party_size`.
3. `notice`: `starts_at` is at least `min_notice_minutes` after now.
4. `daily_cap`: the guests of that day's `confirmed` and `visited`
   reservations, of every source, plus this `party_size`, are at most
   `daily_guest_cap`. The day is the organization's calendar day.

The policy SHALL be the same for every channel. It SHALL NOT refuse a
reservation, and a `requested` one SHALL follow the existing transitions.
Reservations for the same organization and day SHALL be checked against the
cap one at a time, so concurrent requests never confirm more guests than the
cap. Staff-created reservations SHALL be unaffected and SHALL keep being
stored `confirmed`. They do count toward the cap. A reservation stored with
`pending_reason` `outside_schedule` before this change SHALL read back with
it unchanged.

#### Scenario: An ordinary table

- **WHEN** the policy is enabled with the defaults and a cap of 120, 40 guests are already confirmed for tomorrow, and the agent requests a table for 4 tomorrow at noon
- **THEN** the reservation is stored `confirmed`

#### Scenario: The same table from Instagram

- **WHEN** under the same policy the agent requests a table for 4 tomorrow at noon from `instagram`
- **THEN** the reservation is stored `confirmed`

#### Scenario: A large party

- **WHEN** the agent requests a table for 10 under the same policy
- **THEN** the reservation is stored `requested` with `pending_reason` `party_size`

#### Scenario: Too little notice

- **WHEN** the agent requests a table starting in 90 minutes
- **THEN** the reservation is stored `requested` with `pending_reason` `notice`

#### Scenario: The day is full

- **WHEN** 118 guests are confirmed for Saturday, the cap is 120, and the agent requests a table for 4 on Saturday
- **THEN** the reservation is stored `requested` with `pending_reason` `daily_cap`

#### Scenario: Two requests for the last seats

- **WHEN** 116 guests are confirmed for Saturday, the cap is 120, and two requests for 4 arrive at the same moment
- **THEN** exactly one is `confirmed` and the other is `requested` with `pending_reason` `daily_cap`

#### Scenario: Auto-confirm is off

- **WHEN** the organization never enabled the policy and the agent requests a table
- **THEN** the reservation is stored `requested` with `pending_reason` `disabled`

#### Scenario: An old outside-schedule request

- **WHEN** a reservation stored `requested` with `pending_reason` `outside_schedule` before this change is read
- **THEN** it is returned with `pending_reason` `outside_schedule`
