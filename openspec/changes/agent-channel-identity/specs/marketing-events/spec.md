# Spec Delta

## MODIFIED Requirements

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

### Requirement: Order events keep marketing-app's existing contract

Order events SHALL be POSTed to `<events URL>/backend/events` with the body `{event_id, type, occurred_at, channel_id, contact_id, channel, customer_user_id, order_id, customer_phone, amount, currency}`, where:
- `event_id` is a UUID, stable across retries;
- `occurred_at` is RFC 3339 with offset, the time of the change;
- `contact_id` is the marketing-app contact id the order's origin carries, or `null`;
- `channel` is the channel the guest wrote on (`whatsapp`, `instagram`, `messenger`, `tiktok` or `web`);
- `customer_user_id` is the guest's user id on that channel, or `null`;
- `order_id` is the id the customer toolset returns;
- `customer_phone` is E.164 digits without `+`, or the empty string when the order has no phone;
- `amount` is the decimal string of the amount paid, and `currency` the organization's ISO 4217 code. Both are omitted on `order.cancelled`.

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
