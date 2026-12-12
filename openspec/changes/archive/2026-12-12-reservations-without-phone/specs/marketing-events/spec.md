# Spec Delta

## MODIFIED Requirements

### Requirement: Reservation and feedback events use the notifications envelope

Reservation and feedback events SHALL be POSTed to `<events URL>/backend/notifications` with the body `{event_id, type, occurred_at, channel_id, conversation_id, contact_id, customer_phone, data}`. `contact_id` SHALL be the marketing-app contact id the reservation's origin carries, or `null`. `customer_phone` SHALL be the guest's E.164 digits without `+`, or the empty string when the guest has no phone. An event whose guest has neither a phone nor a `contact_id` SHALL NOT be recorded, and the reservation change SHALL still succeed and be logged as a warning. `data` SHALL hold:
- for `reservation.*`: `reservation_id`, `name`, `party_size`, `starts_at`, `status`; plus `reason` when declined with one, and `cancelled_by` when cancelled;
- for `feedback.requested`: `feedback_request_id`, `reservation_id`, `name`, `starts_at` of the visit, and `expires_at` of the request.

#### Scenario: A declined reservation

- **WHEN** staff decline a WhatsApp reservation with reason "Fully booked"
- **THEN** `/backend/notifications` receives `type` `reservation.declined` whose `data` has the reservation id, party size, time, status `declined` and reason "Fully booked"

#### Scenario: A guest known only by a channel user id

- **WHEN** staff confirm a WhatsApp reservation whose contact has no phone and whose origin carries contact id `6f1c…`
- **THEN** `/backend/notifications` receives `reservation.confirmed` with `contact_id` `6f1c…` and `customer_phone` `""`

#### Scenario: Neither phone nor contact id

- **WHEN** staff confirm a WhatsApp reservation whose contact has no phone and whose origin has no contact id
- **THEN** no event is recorded, a warning is logged, and the reservation is `confirmed`
