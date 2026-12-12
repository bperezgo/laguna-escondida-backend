## MODIFIED Requirements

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

## ADDED Requirements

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

## REMOVED Requirements

### Requirement: A confirmed reservation counts as visited two hours after it starts

**Reason**: A presumed visit now makes Encargado message the guest for feedback. Only staff know whether the guest came.

**Migration**: Staff mark "Llegó" or "No llegó"; unmarked reservations appear as "Falta marcar asistencia". The `RESERVATION_VISITED_CRON` setting is removed and ignored if still set.
