# reservations Specification

## Purpose
Lets a restaurant record table reservation requests from guests, whether they arrive through the WhatsApp agent or are entered by staff, keep one contact per guest phone, and move each reservation from request to confirmed, visited, declined, cancelled or no-show.

## Requirements

### Requirement: A contact is one guest phone within an organization

The system SHALL keep at most one contact per organization and E.164 phone, and at most one per organization, channel and channel user id, where the channel is `whatsapp`, `instagram`, `messenger`, `tiktok` or `web`. A contact SHALL hold at most one user id per channel, and a stored phone or user id SHALL never change. Creating a reservation, or an order through the customer agent, for a phone or channel user id with no contact SHALL create one. A reservation with neither SHALL create a new contact without a phone. A contact SHALL have an id, its phone and channel user ids when known, a name, `first_seen_at` and `last_seen_at`. Each later reservation or agent order for the phone or user id SHALL set `last_seen_at`, and SHALL replace the name when it brings a non-empty one. A contact of one organization SHALL never be visible to another.

#### Scenario: First reservation creates the contact

- **WHEN** a reservation is created for phone `+573005551234`, which has no contact
- **THEN** a contact with that phone and the reservation's name exists

#### Scenario: A returning guest

- **WHEN** a second reservation is created for the same phone with name "Ana María"
- **THEN** no new contact is created, and the existing contact's name is "Ana María" and its `last_seen_at` is updated

#### Scenario: Same phone in two restaurants

- **WHEN** organizations A and B each get a reservation from the same phone
- **THEN** each has its own contact, and neither can read the other's

#### Scenario: A guest known only by a channel user id

- **WHEN** two reservations are created for the `whatsapp` user id `CO.1708865504238704` with no phone
- **THEN** one contact with that user id and no phone exists, and both reservations belong to it

#### Scenario: A guest with neither

- **WHEN** staff create two reservations with no phone, for "Laura" and for "Pedro"
- **THEN** each has its own new contact without a phone

#### Scenario: The phone arrives for a known user id

- **WHEN** a contact exists for the `whatsapp` user id `CO.1708865504238704` with no phone, and a reservation is created with that user id and phone `+573005551234`, which no contact holds
- **THEN** the same contact now has phone `+573005551234`

#### Scenario: Same user id in two restaurants

- **WHEN** organizations A and B each get a reservation for the `whatsapp` user id `CO.1708865504238704`
- **THEN** each has its own contact, and neither can read the other's

#### Scenario: The same id on two channels

- **WHEN** a contact holds the `messenger` user id `6123456789012345`, and a contact is touched with the `instagram` user id `6123456789012345`
- **THEN** they are two contacts

#### Scenario: A malformed user id

- **WHEN** a reservation is created with `customer_identity` `{"channel":"whatsapp","id":"CO.<script>"}`
- **THEN** it is refused with a validation error naming `customer_identity.id` and nothing is stored

#### Scenario: An unknown channel

- **WHEN** a reservation is created with `customer_identity` `{"channel":"snapchat","id":"abc"}`
- **THEN** it is refused with a validation error naming `customer_identity.channel` and nothing is stored

### Requirement: A reservation records who, how many, when and from where

A reservation SHALL have an id, its contact, a `name` (1–100 characters after trimming), a `party_size` (integer 1–50), a `starts_at` (date and time with offset), optional `notes` (at most 500 characters), a `source` saying who entered it (`agent`, `phone`, `walk_in` or `staff`), a status, and `created_at` and `updated_at`. An `agent` reservation SHALL also record in its origin the channel the guest wrote on (`whatsapp`, `instagram`, `messenger`, `tiktok` or `web`), returned as `origin.channel`; a staff-entered one SHALL have none. `starts_at` SHALL be in the future and at most 60 days ahead when the reservation is created. Invalid input SHALL be rejected with a validation error that names the field, storing nothing.

#### Scenario: Party size too large

- **WHEN** a reservation is created with `party_size` 80
- **THEN** the request fails with a validation error naming `party_size` and nothing is stored

#### Scenario: Time in the past

- **WHEN** a reservation is created with a `starts_at` one hour ago
- **THEN** the request fails with a validation error naming `starts_at`

#### Scenario: An agent reservation from Messenger

- **WHEN** a reservation is created with `source` `agent` and `customer_identity` `{"channel":"messenger","id":"6123456789012345"}`
- **THEN** it is stored with `source` `agent` and `origin.channel` `messenger`

#### Scenario: An agent reservation with only a phone

- **WHEN** a reservation is created with `source` `agent`, phone `+573005551234` and no identity
- **THEN** it is stored with `origin.channel` `whatsapp`

#### Scenario: Existing WhatsApp reservations

- **WHEN** reservations stored with `source` `whatsapp` before this change are read
- **THEN** each is returned with `source` `agent` and `origin.channel` `whatsapp`

#### Scenario: An older runtime still sends whatsapp

- **WHEN** during the release after this change a reservation is created with `source` `whatsapp`
- **THEN** it is stored with `source` `agent` and `origin.channel` `whatsapp`

#### Scenario: An unknown source

- **WHEN** a reservation is created with `source` `instagram`
- **THEN** the request fails with a validation error naming `source` and nothing is stored

#### Scenario: The agent role creates an agent reservation

- **WHEN** a caller with `reservations:create` and without `reservations:manage` creates a reservation with `source` `agent`
- **THEN** it is stored, as a `whatsapp` reservation was before this change

#### Scenario: The agent role cannot enter a staff reservation

- **WHEN** a caller with `reservations:create` and without `reservations:manage` creates a reservation with `source` `phone`
- **THEN** the response is `403` and nothing is stored

### Requirement: Reservations move through a fixed set of states

A reservation SHALL be in exactly one of `requested`, `confirmed`, `visited`, `declined`, `cancelled` or `no_show`. Only these transitions SHALL be allowed:
- `requested` → `confirmed`, `declined` or `cancelled`; → `no_show` once its `starts_at` has passed; → `visited` from 60 minutes before its `starts_at`
- `confirmed` → `cancelled` or `no_show`; → `visited` from 60 minutes before its `starts_at`
- `visited` → `no_show`
- `no_show` → `visited`

Any other transition SHALL be refused with HTTP `409` and SHALL change nothing. A decline SHALL accept an optional reason of at most 255 characters.

#### Scenario: Confirming a request

- **WHEN** staff confirm a `requested` reservation
- **THEN** it is `confirmed`

#### Scenario: Confirming a declined reservation

- **WHEN** staff confirm a `declined` reservation
- **THEN** the response is `409` and the reservation stays `declined`

#### Scenario: A guest arrives

- **WHEN** staff mark a `confirmed` reservation for 20:00 as visited at 19:55
- **THEN** it is `visited`

#### Scenario: Marked visited far too early

- **WHEN** staff mark a `confirmed` reservation for 20:00 as visited at 18:30
- **THEN** the response is `409` and it stays `confirmed`

#### Scenario: A walk-in on an unconfirmed request

- **WHEN** a `requested` reservation for 20:00 is marked visited at 20:10
- **THEN** it is `visited`

#### Scenario: Correcting a no-show the next morning

- **WHEN** a reservation was marked `visited` last night and staff mark it `no_show` the next morning
- **THEN** it is `no_show`

#### Scenario: Correcting a mistaken no-show

- **WHEN** staff mark a `no_show` reservation visited
- **THEN** it is `visited`

### Requirement: Staff manage reservations in the cloud

The cloud SHALL serve, under `/api/reservations`:
- a list filtered by date (in the organization's timezone) and optionally by status, ordered by `starts_at`, each entry including the contact's phone when known (`null` otherwise) and attribution;
- reading one reservation;
- creating one, with `source` `phone`, `walk_in` or `staff`, stored directly as `confirmed`, with or without a phone;
- confirming, declining (with optional reason), cancelling, marking visited (`POST /api/reservations/:id/visited`) and marking no-show.

Reading SHALL require `reservations:read` and every change SHALL require `reservations:manage`. The edge box SHALL NOT serve these endpoints.

#### Scenario: Tonight's list

- **WHEN** a manager lists reservations for today
- **THEN** the response holds today's reservations in time order, in every state, with each guest's phone, or `null` for a guest without one

#### Scenario: A phone booking entered by staff

- **WHEN** a manager creates a reservation with `source` `phone`
- **THEN** it is stored as `confirmed`

#### Scenario: A booking without a phone

- **WHEN** a manager creates a reservation with `source` `staff`, name "Laura", 2 people and no `customer_phone`
- **THEN** it is stored as `confirmed` and the list shows it with `contact_phone` `null`

#### Scenario: An invalid phone is still refused

- **WHEN** a manager creates a reservation with `customer_phone` `12`
- **THEN** the response is `400` naming `customer_phone` and nothing is stored

#### Scenario: A user without the permission

- **WHEN** a user without `reservations:manage` confirms a reservation
- **THEN** the response is `403` and nothing changes

#### Scenario: Marking visited without the permission

- **WHEN** a user with only `reservations:read` posts `/api/reservations/:id/visited`
- **THEN** the response is `403` and the reservation is unchanged

#### Scenario: Another organization's reservation

- **WHEN** a manager of organization A posts `/api/reservations/:id/visited` for a reservation of organization B
- **THEN** the response is `404` and B's reservation is unchanged

#### Scenario: On the edge box

- **WHEN** any `/api/reservations` endpoint is called on the edge box
- **THEN** it is not served

### Requirement: Staff can look up a contact's history

The cloud SHALL serve `GET /api/contacts` (search by phone or name, paginated) and `GET /api/contacts/:id`, which SHALL return the contact, its first-touch attribution and its reservations newest first. Both SHALL require `reservations:read`. A reservation SHALL NOT carry a `feedback_requested` field.

#### Scenario: A regular

- **WHEN** a manager opens a contact with three past reservations
- **THEN** the response lists all three reservations and has no `feedback` field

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

### Requirement: An unmarked reservation is shown as awaiting attendance

The reservations page SHALL show a `requested` or `confirmed` reservation whose `starts_at` is more than two hours past as "Falta marcar asistencia", with the actions "Llegó" and "No llegó". Nothing SHALL change the reservation's state on its own.

#### Scenario: Last night's table nobody marked

- **WHEN** staff open today's page and yesterday's 20:00 reservation is still `confirmed`
- **THEN** it is shown as "Falta marcar asistencia" with "Llegó" and "No llegó", and it is still `confirmed`

### Requirement: Staff tools can mark a reservation visited

The staff MCP toolset SHALL include `mark_reservation_visited`, taking a reservation id, which marks it visited through `POST /api/reservations/:id/visited`, next to `mark_reservation_no_show`. The customer toolset SHALL NOT include it.

#### Scenario: A manager's assistant marks a visit

- **WHEN** `mark_reservation_visited` is called on the full toolset for a `confirmed` reservation that started 10 minutes ago
- **THEN** the reservation is `visited`

#### Scenario: On the customer server

- **WHEN** a client calls `mark_reservation_visited` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

### Requirement: Staff see an agent reservation's channel

Wherever staff see a reservation's source, an `agent` reservation SHALL read "Agente · <canal>", where the channel label is "WhatsApp", "Instagram", "Messenger", "TikTok" or "Web". The staff sources SHALL keep their current labels. The auto-confirm settings SHALL describe the policy as applying to the agent's reservations, not to WhatsApp's.

#### Scenario: Tonight's list

- **WHEN** a manager opens tonight's reservations, with one booked by the agent on Instagram and one entered by phone
- **THEN** the first shows "Agente · Instagram" and the second "Teléfono"

#### Scenario: A reservation from before this change

- **WHEN** a manager opens a reservation the agent took on WhatsApp before this change
- **THEN** it shows "Agente · WhatsApp"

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
