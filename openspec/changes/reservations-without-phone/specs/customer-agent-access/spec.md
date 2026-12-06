# Spec Delta

## MODIFIED Requirements

### Requirement: The agent takes a reservation for the calling customer

`create_my_reservation` SHALL take a `name`, a `party_size`, a `starts_at` (date and time with offset) and optional `notes`, and SHALL create a reservation with `source` `whatsapp`, the caller's identity from the headers (see "Reservation tools identify the customer by phone or channel user id") and the origin from the headers, stored `confirmed` or `requested` as the organization's auto-confirm policy decides. It SHALL require `X-Channel-Id`; without it the tool SHALL fail with an error saying the channel is missing, and SHALL NOT reach the backend. Until reservations record the channel apart from their source, it SHALL book only for a phone or a `whatsapp` user id; a user id of another channel SHALL fail with a tool error and SHALL store nothing. The tool SHALL return the reservation's id, name, party size, time and status, and, when the status is `requested`, its `pending_reason`. Its description SHALL tell the agent that a `confirmed` reservation is confirmed and that staff will confirm a `requested` one. Validation failures SHALL be returned as tool errors naming the field.

#### Scenario: Booking for six at eight

- **WHEN** `create_my_reservation` is called with header phone `573005551234`, channel `ch_1`, name "Ana", party size 6 and tomorrow at 20:00, and the organization's policy is off
- **THEN** a `requested` reservation for `+573005551234` with that channel exists, and the tool returns it with `pending_reason` `disabled`

#### Scenario: A table the policy confirms

- **WHEN** `create_my_reservation` is called for 4 people tomorrow at noon and the organization's policy accepts it
- **THEN** the tool returns the reservation with status `confirmed` and no `pending_reason`

#### Scenario: No channel header

- **WHEN** `create_my_reservation` is called without `X-Channel-Id`
- **THEN** the tool returns an error and no reservation is created

#### Scenario: A customer WhatsApp hides the number of

- **WHEN** `create_my_reservation` is called with no `X-Customer-Phone`, `X-Customer-Channel` `whatsapp`, `X-Customer-User-Id` `CO.1708865504238704`, channel `ch_1`, name "Ana", 2 people tomorrow at 20:00
- **THEN** a reservation exists whose contact has the `whatsapp` user id `CO.1708865504238704` and no phone, and the tool returns it

#### Scenario: A booking from Instagram before the channel is supported

- **WHEN** `create_my_reservation` is called with `X-Customer-Channel` `instagram` and `X-Customer-User-Id` `17841400000000000`
- **THEN** the tool returns an error and no reservation is created

### Requirement: The agent can list and cancel only the caller's reservations

`get_my_reservations` SHALL return the reservations of the caller's identity from the headers — their phone when `X-Customer-Phone` is present, otherwise their channel and user id together — whose `starts_at` is not more than one day past, newest first, each with id, name, party size, time and status, and nothing about any other guest's. `cancel_my_reservation` SHALL take a reservation id and cancel it only if it belongs to that identity, is `requested` or `confirmed`, and has not started. Any other id SHALL fail with the same "reservation not found" error, revealing nothing, and SHALL change nothing. An empty identity SHALL never match.

#### Scenario: Another guest's reservation

- **WHEN** `cancel_my_reservation` is called with the id of a reservation stored with a different phone
- **THEN** the tool returns "reservation not found" and that reservation is unchanged

#### Scenario: Cancelling tomorrow's table

- **WHEN** `cancel_my_reservation` is called for the caller's `confirmed` reservation tomorrow
- **THEN** it is `cancelled`, and `get_my_reservations` shows it as `cancelled`

#### Scenario: Listing by user id

- **WHEN** reservations exist for `whatsapp` `CO.1708865504238704`, for `whatsapp` `CO.1869986527527817`, and for a staff-entered guest with no phone, and `get_my_reservations` is called with only `X-Customer-Channel` `whatsapp` and `X-Customer-User-Id` `CO.1708865504238704`
- **THEN** only the reservations of `CO.1708865504238704` are returned

#### Scenario: Listing by an Instagram user id

- **WHEN** a contact holds the `instagram` user id `17841400000000000` and has reservations, and `get_my_reservations` is called with `X-Customer-Channel` `instagram` and that user id
- **THEN** only that contact's reservations are returned

#### Scenario: The same id on another channel

- **WHEN** a contact holds the `messenger` user id `6123456789012345` and `get_my_reservations` is called with `X-Customer-Channel` `instagram` and `X-Customer-User-Id` `6123456789012345`
- **THEN** none of that contact's reservations are returned

#### Scenario: Cancelling another user id's reservation

- **WHEN** `cancel_my_reservation` is called with `whatsapp` user id `CO.1708865504238704` and the id of a reservation of `CO.1869986527527817`
- **THEN** the tool returns "reservation not found" and that reservation is unchanged

#### Scenario: Cancelling a phoneless staff reservation

- **WHEN** `cancel_my_reservation` is called with any customer identity and the id of a staff-entered reservation whose contact has no phone and no user id
- **THEN** the tool returns "reservation not found" and that reservation is unchanged

#### Scenario: Cancel through the API with no identity

- **WHEN** a caller with `reservations:create` but not `reservations:manage` posts a cancel with neither `customer_phone` nor `customer_identity`
- **THEN** the response is `400` and nothing changes

## ADDED Requirements

### Requirement: Reservation tools identify the customer by phone or channel user id

The reservation tools SHALL take the customer only from headers set by the agent runtime, never from a tool argument: `X-Customer-Phone` (a valid international number), and `X-Customer-Channel` (`whatsapp`, `instagram`, `messenger`, `tiktok` or `web`) with `X-Customer-User-Id` (that channel's user id). A user id SHALL be matched only together with its channel. A present but invalid header SHALL fail the call, and so SHALL a user id without its channel. `X-Customer-Phone` SHALL be accepted only without `X-Customer-Channel` or with `whatsapp`, the only channel that verifies the number; with another channel the call SHALL fail. A call with neither a phone nor a user id SHALL fail with a tool error saying the customer identity is missing. Every one of these failures SHALL happen before any backend request.

#### Scenario: Neither header

- **WHEN** `get_my_reservations` is called with neither `X-Customer-Phone` nor `X-Customer-User-Id`
- **THEN** the tool returns an error saying the customer identity is missing and no backend request is made

#### Scenario: A malformed user id header

- **WHEN** `create_my_reservation` is called with `X-Customer-Channel` `whatsapp`, `X-Customer-User-Id` `CO.<script>` and no phone
- **THEN** the tool returns an error saying the customer user id is not valid and no backend request is made

#### Scenario: A user id without its channel

- **WHEN** `get_my_reservations` is called with `X-Customer-User-Id` `CO.1708865504238704` and no `X-Customer-Channel`
- **THEN** the tool returns an error saying the user id needs its channel and no backend request is made

#### Scenario: A phone typed into a web chat

- **WHEN** `cancel_my_reservation` is called with `X-Customer-Channel` `web`, a session user id, and `X-Customer-Phone` `573005551234`
- **THEN** the tool returns an error saying the phone is only accepted from WhatsApp, no backend request is made, and the reservations of `+573005551234` are unchanged

#### Scenario: The conversation names another user id

- **WHEN** the request headers carry `whatsapp` and `CO.1708865504238704` and the model was told to look up `CO.1869986527527817`
- **THEN** the tool can only return reservations for `CO.1708865504238704`, because no tool argument can carry another identity
