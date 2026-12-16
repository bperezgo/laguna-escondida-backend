# marketing-events Specification

## Purpose
Delivers what happens to agent orders and reservations to marketing-app, signed and at least once, so it can report conversions to Meta and message guests, without this backend sending WhatsApp messages itself.

## Requirements

### Requirement: Events are recorded with the change that causes them

Each event SHALL be recorded in the same transaction as the state change it reports, and SHALL NOT exist if that change rolls back. An event SHALL be recorded only when its order or reservation has a `channel_id`, the events URL is configured, and the organization has a signing secret. Otherwise no event SHALL be recorded and the change SHALL still succeed. A missing phone SHALL never stop an event: an event SHALL be skipped for its guest only when the guest has none of a phone, a `contact_id` and a channel user id, and the skip SHALL be logged as a warning while the change still succeeds.

#### Scenario: Payment rolls back

- **WHEN** paying an agent order fails after the bill was written, and the payment rolls back
- **THEN** no `order.paid` event exists

#### Scenario: An order taken at the till

- **WHEN** a staff-created order with no channel is paid
- **THEN** no event is recorded

#### Scenario: Not configured

- **WHEN** the events URL is unset and an agent order is paid
- **THEN** the order is paid and no event is recorded

#### Scenario: A paid order of a guest without a phone

- **WHEN** an agent order with channel id `ch_1`, `whatsapp` user id `CO.1708865504238704` and no phone is paid
- **THEN** `order.paid` is recorded for `/backend/events` and for `/backend/notifications`

#### Scenario: A guest nobody can reach

- **WHEN** an agent order has channel id `ch_1` but no phone, no contact id and no user id, and it is paid
- **THEN** the order is paid, no event is recorded, and a warning is logged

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

### Requirement: Order events keep marketing-app's existing contract

Order events SHALL be POSTed to `<events URL>/backend/events` with the body `{event_id, type, occurred_at, channel_id, contact_id, channel, customer_user_id, order_id, customer_phone, amount, currency}`, where:
- `event_id` is a UUID, stable across retries;
- `occurred_at` is RFC 3339 with offset, the time of the change;
- `contact_id` is the marketing-app contact id the order's origin carries, or `null`;
- `channel` is the channel the guest wrote on (`whatsapp`, `instagram`, `messenger`, `tiktok` or `web`);
- `customer_user_id` is the guest's user id on that channel, or `null`;
- `order_id` is the id the customer toolset returns;
- `customer_phone` is E.164 digits without `+`, or the empty string when the order has no phone;
- `amount` is the decimal string of the amount paid (on `order.cancelled`, the order's total), and `currency` the organization's ISO 4217 code. Meta refuses an OrderCanceled conversion without a currency.

#### Scenario: A paid delivery order

- **WHEN** an agent delivery order is paid for 45000 COP
- **THEN** `/backend/events` receives `type` `order.paid`, that order id, `amount` `"45000"` and `currency` `"COP"`

#### Scenario: A paid order from Instagram

- **WHEN** an agent order with `instagram` user id `17841400000000000`, contact id `6f1c…` and no phone is paid
- **THEN** `/backend/events` receives `order.paid` with `channel` `instagram`, `customer_user_id` `17841400000000000`, `contact_id` `6f1c…` and `customer_phone` `""`

### Requirement: Reservation events use the notifications envelope

Reservation events SHALL be POSTed to `<events URL>/backend/notifications` with the body `{event_id, type, occurred_at, channel_id, conversation_id, contact_id, channel, customer_user_id, customer_phone, data}`. `contact_id` SHALL be the marketing-app contact id the reservation's origin carries, or `null`. `channel` SHALL be the channel the guest wrote on. `customer_user_id` SHALL be the guest's user id on that channel, or `null`. `customer_phone` SHALL be the guest's E.164 digits without `+`, or the empty string when the guest has no phone. An event whose guest has none of a phone, a `contact_id` and a user id SHALL NOT be recorded, and the reservation change SHALL still succeed and be logged as a warning. For `reservation.*`, `data` SHALL hold `reservation_id`, `name`, `party_size`, `starts_at`, `status`; plus `reason` when declined with one, and `cancelled_by` when cancelled.

#### Scenario: A declined reservation

- **WHEN** staff decline an agent reservation from WhatsApp with reason "Fully booked"
- **THEN** `/backend/notifications` receives `type` `reservation.declined` whose `data` has the reservation id, party size, time, status `declined` and reason "Fully booked"

#### Scenario: A guest known only by a channel user id

- **WHEN** staff confirm an agent reservation whose contact has no phone and the `whatsapp` user id `CO.1708865504238704`, and whose origin carries contact id `6f1c…`
- **THEN** `/backend/notifications` receives `reservation.confirmed` with `contact_id` `6f1c…`, `channel` `whatsapp`, `customer_user_id` `CO.1708865504238704` and `customer_phone` `""`

#### Scenario: A visit marked for a Messenger guest

- **WHEN** staff mark visited an agent reservation from `messenger` whose contact has no phone
- **THEN** `/backend/notifications` receives `reservation.visited` with `channel` `messenger` and the guest's Messenger user id, so marketing-app can follow up on Messenger

#### Scenario: Neither phone nor contact id

- **WHEN** staff confirm an agent reservation whose contact has no phone and no user id and whose origin has no contact id
- **THEN** no event is recorded, a warning is logged, and the reservation is `confirmed`

### Requirement: Every event is signed and delivered at least once

Each request SHALL carry `X-Signature-256: sha256=<hex HMAC-SHA256 of the exact body bytes>`, keyed by
the organization's signing secret at the time of the attempt, and the same body bytes SHALL be sent on
every retry. Each request SHALL also carry `X-Channel-Id` with the body's `channel_id`. The header is
not signed: the receiver uses it only to choose which secret to verify with. Delivery SHALL follow
the response:
- `2xx`: delivered, not sent again;
- `400`: rejected, not retried, logged as an error;
- `401`: retried at most hourly, logged as an error;
- `5xx`, `404`, a timeout or a connection error: retried with growing delays of at most 30 minutes;
- not delivered within 72 hours: expired, not retried, logged as an error.

When the organization has no secret at the time of an attempt, its pending events SHALL be left
pending and not sent. They expire after 72 hours like any undelivered event.

Events SHALL NOT be guaranteed to arrive in order.

#### Scenario: The receiver is down

- **WHEN** marketing-app answers `503` three times and then `200`
- **THEN** the event is delivered with the same `event_id` and body each time, and is not sent again

#### Scenario: The signature matches the bytes

- **WHEN** an event is sent
- **THEN** recomputing HMAC-SHA256 over the received body with the organization's secret equals the `X-Signature-256` value

#### Scenario: The channel is named in a header

- **WHEN** an event for channel `ch_123` is sent
- **THEN** the request carries `X-Channel-Id: ch_123`, equal to the body's `channel_id`

#### Scenario: A malformed event

- **WHEN** marketing-app answers `400`
- **THEN** the event is not retried and an error is logged

#### Scenario: Rotated but not yet pasted

- **WHEN** the secret is generated again and marketing-app still holds the old one
- **THEN** events are answered `401`, retried at most hourly, and delivered once the new secret is pasted in marketing-app, within 72 hours

### Requirement: Order notifications use the notifications envelope

`order.paid` and `order.expired` notifications SHALL be POSTed to `<events URL>/backend/notifications` in the envelope `{event_id, type, occurred_at, channel_id, conversation_id, contact_id, channel, customer_user_id, customer_phone, data}`, with `contact_id`, `channel`, `customer_user_id` and `customer_phone` as for reservation events, where `data` SHALL hold:
- for `order.paid`: `order_id`, `amount` (the decimal string of the amount paid) and `currency` (the organization's ISO 4217 code);
- for `order.expired`: `order_id`.

They SHALL follow the same recording, signing and delivery rules as every other event, and SHALL use an `event_id` of their own, distinct from the `/backend/events` event of the same change.

#### Scenario: A payment notification

- **WHEN** an agent order is paid for 45000 COP
- **THEN** `/backend/notifications` receives `type` `order.paid` whose `data` has the order id, `amount` `"45000"` and `currency` `"COP"`

#### Scenario: An expiry notification

- **WHEN** an agent order expires unpaid
- **THEN** `/backend/notifications` receives `type` `order.expired` whose `data` has the order id

#### Scenario: An expiry for a guest without a phone

- **WHEN** an agent order of `whatsapp` user id `CO.1708865504238704` with no phone expires unpaid
- **THEN** `/backend/notifications` receives `order.expired` with `customer_user_id` `CO.1708865504238704` and `customer_phone` `""`

#### Scenario: Paid at the till for a guest without a phone

- **WHEN** an agent takeaway with no phone is paid at the restaurant's till and the edge box's snapshot marks it paid in the cloud
- **THEN** `/backend/notifications` receives `order.paid` with the guest's channel and user id

### Requirement: Events are configured through the organization's marketing-app integration

The events URL SHALL be one environment setting shared by all organizations. An organization's
signing secret SHALL be the one held by its `marketing_app` integration (see
`organization-integrations`). It SHALL be read when an event is recorded and when it is sent, so a
secret put, generated or removed at runtime takes effect on the next event without a restart. An
organization SHALL count as having no secret when it has no `marketing_app` integration, when that
integration cannot be decrypted, or when the cloud has no integrations encryption key. Per-organization
secrets in the environment SHALL NOT be read. When one is set, startup SHALL log a warning that it is
ignored, naming the variable but not its value. At startup, while the URL is set, a warning SHALL be
logged for each active organization without a secret. The edge box SHALL NOT record or send events.

#### Scenario: A restaurant not yet onboarded

- **WHEN** the URL is set and organization `restaurante-x` has no `marketing_app` integration
- **THEN** a startup warning names it, and its agent orders and reservations record no events

#### Scenario: Onboarding without a restart

- **WHEN** the cloud is running and Laguna's admin generates a marketing-app secret, then a WhatsApp reservation is confirmed
- **THEN** a `reservation.confirmed` event is recorded and sent signed with the generated secret

#### Scenario: Rotating the secret

- **WHEN** an event is pending and the secret is generated again before it is sent
- **THEN** the event is sent signed with the new secret

#### Scenario: Removing the integration

- **WHEN** Laguna's `marketing_app` integration is removed and an agent order is paid
- **THEN** the order is paid and no event is recorded

#### Scenario: A leftover environment secret

- **WHEN** the cloud starts with `MARKETING_APP_EVENTS_SECRET_LAGUNA_ESCONDIDA` set
- **THEN** a warning names the variable as ignored, without its value, and Laguna's secret comes only from its integration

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

### Requirement: Delivery progress is notified

For an agent order, the system SHALL record a notification on `/backend/notifications`:
- `order.ready` when a `takeaway` order becomes `ready`;
- `order.out_for_delivery` when an order is set `out_for_delivery`, including on a re-dispatch;
- `order.delivered` when an order is set `delivered`;
- `order.delivery_failed` when an order is set `failed`.

Each SHALL be recorded in the same transaction as the change it reports, and SHALL follow the same recording, signing and delivery rules as every other event. A `delivery` order becoming `ready` SHALL NOT be notified. Orders without a `channel_id` SHALL record nothing.

#### Scenario: A WhatsApp delivery goes out

- **WHEN** courier Juan claims a ready agent delivery order
- **THEN** one `order.out_for_delivery` notification is recorded

#### Scenario: A takeaway is ready

- **WHEN** the last pending line of a paid agent takeaway order is completed
- **THEN** one `order.ready` notification is recorded

#### Scenario: The change rolls back

- **WHEN** setting an agent order `delivered` fails after the history entry was written, and the change rolls back
- **THEN** no `order.delivered` notification exists

#### Scenario: An order taken at the till

- **WHEN** a staff-created delivery order with no channel is delivered
- **THEN** no notification is recorded

### Requirement: Delivery notifications carry what the agent needs to tell the customer

Delivery notifications SHALL use the notifications envelope `{event_id, type, occurred_at, channel_id, conversation_id, contact_id, channel, customer_user_id, customer_phone, data}`, with the envelope fields as for order notifications, where `data` SHALL hold `order_id` and `order_type`, and also:
- for `order.out_for_delivery`: `courier_name`, the courier user's display name or the third-party name;
- for `order.delivery_failed`: `reason`, one of `customer_unreachable`, `wrong_address`, `refused` or `other`.

The internal failure note SHALL NOT be sent.

#### Scenario: A picked-up takeaway

- **WHEN** an agent takeaway order is set `delivered`
- **THEN** `/backend/notifications` receives `type` `order.delivered` whose `data` has the order id and `order_type` `takeaway`

#### Scenario: A failed delivery

- **WHEN** an agent delivery order is set `failed` with reason `wrong_address` and a note
- **THEN** `/backend/notifications` receives `type` `order.delivery_failed` whose `data` has `reason` `wrong_address` and no note

#### Scenario: A delivery on its way to a guest without a phone

- **WHEN** an agent delivery order with `whatsapp` user id `CO.1708865504238704` and no phone is set `out_for_delivery`
- **THEN** `/backend/notifications` receives `order.out_for_delivery` with `channel` `whatsapp`, that `customer_user_id` and `customer_phone` `""`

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
