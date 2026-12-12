## MODIFIED Requirements

### Requirement: Which changes produce which events

The system SHALL record:
- `order.paid` when the cloud records an agent order as paid, whether paid in the cloud, through its payment link, or applied from the edge box, both on `/backend/events` and as a notification on `/backend/notifications`;
- `order.cancelled` when an agent order is voided, before or after payment, including when it expires unpaid;
- `order.expired` when an agent order expires unpaid, as a notification;
- `reservation.confirmed`, `reservation.declined` and `reservation.cancelled` when a reservation enters that state, with `cancelled_by` `customer` or `staff`, except that a reservation stored `confirmed` when the agent creates it SHALL record no `reservation.confirmed` event, since the agent tells the guest in the chat.

The system SHALL NOT record `feedback.requested`.

#### Scenario: Staff confirm a WhatsApp reservation

- **WHEN** staff confirm a reservation created through the agent
- **THEN** one `reservation.confirmed` event is recorded

#### Scenario: Customer cancels

- **WHEN** a guest cancels their reservation through the agent
- **THEN** one `reservation.cancelled` event is recorded with `cancelled_by` `customer`

#### Scenario: Paid through the link

- **WHEN** Wompi's approved transaction pays an agent order
- **THEN** one `order.paid` is recorded for `/backend/events` and one for `/backend/notifications`

#### Scenario: An order expires

- **WHEN** an agent order expires unpaid
- **THEN** one `order.cancelled` is recorded for `/backend/events` and one `order.expired` for `/backend/notifications`

#### Scenario: The policy confirms a WhatsApp reservation

- **WHEN** the agent creates a reservation and the auto-confirm policy stores it `confirmed`
- **THEN** no `reservation.confirmed` event is recorded

#### Scenario: The morning after a visit

- **WHEN** a WhatsApp reservation was marked `visited` yesterday and it is 11:05 today
- **THEN** no `feedback.requested` event exists

### Requirement: Reservation events use the notifications envelope

Reservation events SHALL be POSTed to `<events URL>/backend/notifications` with the body `{event_id, type, occurred_at, channel_id, conversation_id, contact_id, customer_phone, data}`. `contact_id` SHALL be the marketing-app contact id the reservation's origin carries, or `null`. `customer_phone` SHALL be the guest's E.164 digits without `+`, or the empty string when the guest has no phone. An event whose guest has neither a phone nor a `contact_id` SHALL NOT be recorded, and the reservation change SHALL still succeed and be logged as a warning. For `reservation.*`, `data` SHALL hold `reservation_id`, `name`, `party_size`, `starts_at`, `status`; plus `reason` when declined with one, and `cancelled_by` when cancelled.

#### Scenario: A declined reservation

- **WHEN** staff decline a WhatsApp reservation with reason "Fully booked"
- **THEN** `/backend/notifications` receives `type` `reservation.declined` whose `data` has the reservation id, party size, time, status `declined` and reason "Fully booked"

#### Scenario: A guest known only by a channel user id

- **WHEN** staff confirm a WhatsApp reservation whose contact has no phone and whose origin carries contact id `6f1c…`
- **THEN** `/backend/notifications` receives `reservation.confirmed` with `contact_id` `6f1c…` and `customer_phone` `""`

#### Scenario: Neither phone nor contact id

- **WHEN** staff confirm a WhatsApp reservation whose contact has no phone and whose origin has no contact id
- **THEN** no event is recorded, a warning is logged, and the reservation is `confirmed`

### Requirement: Attendance changes produce events

The system SHALL record `reservation.visited` when an agent reservation enters `visited`, and
`reservation.no_show` when it enters `no_show`. Both are changes staff make. Each event SHALL be posted to `<events URL>/backend/notifications` with the notifications
envelope, and its `data` SHALL hold what `reservation.*` events hold (`reservation_id`, `name`,
`party_size`, `starts_at`, `status`) plus `previous_status`, the status the reservation left.
`occurred_at` SHALL be the time of the change. A reservation that is not an agent's (no
`channel_id`) SHALL record no attendance event, and the change SHALL still succeed.

#### Scenario: Staff mark a guest arrived

- **WHEN** staff mark a confirmed agent reservation visited
- **THEN** one `reservation.visited` event is recorded with `status` `visited` and `previous_status` `confirmed`

#### Scenario: The visit job marks a confirmed reservation visited

- **WHEN** a confirmed agent reservation is two hours past its start and nobody has marked it
- **THEN** it stays `confirmed` and no `reservation.visited` event is recorded, because no job marks visits

#### Scenario: Staff mark a no-show

- **WHEN** staff mark a confirmed agent reservation `no_show`
- **THEN** one `reservation.no_show` event is recorded with `status` `no_show` and `previous_status` `confirmed`

#### Scenario: A visit is corrected to a no-show

- **WHEN** staff mark a `visited` agent reservation `no_show`
- **THEN** a `reservation.no_show` event is recorded with `previous_status` `visited`
- **AND** the earlier `reservation.visited` event is neither withdrawn nor changed

#### Scenario: A reservation staff took at the till

- **WHEN** a reservation with no `channel_id` becomes `visited`
- **THEN** no event is recorded and the reservation is `visited`

#### Scenario: The change rolls back

- **WHEN** marking a reservation `no_show` fails and the change rolls back
- **THEN** no `reservation.no_show` event exists

### Requirement: A later attendance event corrects an earlier one

The system SHALL describe `reservation.visited` and `reservation.no_show` as staff's latest statement about attendance, which a later one may correct, and SHALL deliver events at least once and unordered as for every event. A receiver
SHALL be able to order a reservation's attendance events by `occurred_at`, and to recognise a
correction by `previous_status`.

#### Scenario: Events arrive out of order

- **WHEN** `reservation.no_show` (previous status `visited`) is delivered before `reservation.visited`
- **THEN** both carry the `occurred_at` of their own change, so the later one by time is the reservation's current attendance

#### Scenario: Redelivery

- **WHEN** the receiver is down and an attendance event is retried
- **THEN** each retry carries the same `event_id` and body

## RENAMED Requirements

- FROM: `### Requirement: Reservation and feedback events use the notifications envelope`
- TO: `### Requirement: Reservation events use the notifications envelope`

- FROM: `### Requirement: Visited is a presumption a later event may correct`
- TO: `### Requirement: A later attendance event corrects an earlier one`

## ADDED Requirements

### Requirement: Every event carries Encargado's contact id

Every event body, on `/backend/events` and on `/backend/notifications`, SHALL carry a top-level `contact_id`: the order's or reservation's origin `marketing_contact_id`, or `null` when it has none. It SHALL be included in the signed body like every other field, and no other field SHALL change.

#### Scenario: A reservation the agent created

- **WHEN** a reservation created with `X-Contact-Id: 7f3a2b1c-0000-4000-8000-000000000001` is marked visited
- **THEN** the `reservation.visited` body has `contact_id` `"7f3a2b1c-0000-4000-8000-000000000001"`

#### Scenario: An order from before this change

- **WHEN** an agent order created without `X-Contact-Id` is paid
- **THEN** both `order.paid` bodies have `contact_id` `null`

#### Scenario: The signature covers it

- **WHEN** a receiver verifies a delivered event whose `contact_id` was altered in transit
- **THEN** the `X-Signature-256` no longer matches the body
