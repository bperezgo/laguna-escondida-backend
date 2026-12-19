## ADDED Requirements

### Requirement: The agent can read the reservation hours

`get_reservation_hours` SHALL return the organization's `timezone` and its reservation `schedule` (each window's `day`, `opens` and `closes`; empty meaning any time) through `GET /api/reservations/hours`. The tool SHALL take no arguments, SHALL NOT need the customer phone or channel headers, and SHALL create nothing. Its description SHALL tell the agent to check the hours before offering or booking a time.

#### Scenario: The agent asks before booking

- **WHEN** `get_reservation_hours` is called for an organization whose schedule has Saturday 10:00–22:00 and timezone `America/Bogota`
- **THEN** the result holds that window and `America/Bogota`, and no reservation is created

#### Scenario: No schedule

- **WHEN** `get_reservation_hours` is called for an organization with an empty schedule
- **THEN** the result holds an empty `schedule`

#### Scenario: Without customer headers

- **WHEN** `get_reservation_hours` is called without `X-Customer-Phone` or `X-Customer-Channel`
- **THEN** it returns the hours

#### Scenario: Another restaurant's hours

- **WHEN** the customer server of organization A calls `get_reservation_hours`, A's schedule has Saturday 10:00–22:00 and B's has Saturday 18:00–23:00
- **THEN** the result holds only A's window

## MODIFIED Requirements

### Requirement: The MCP server can run a customer-only toolset

The MCP server SHALL choose its toolset from configuration at startup. With the customer toolset selected it SHALL register only the thirteen customer tools listed in the scenario below, and no other tool. With no toolset configured, or the full toolset selected, it SHALL register today's tools plus the delivery-zone management tools and the staff reservation tools, and SHALL NOT register `list_feedback`. An unknown toolset value SHALL stop startup with an error.

The customer toolset SHALL only be served over the authenticated HTTP transport. Startup with the customer toolset on the local stdio transport SHALL fail with an error.

#### Scenario: Customer toolset tool list

- **WHEN** a client lists tools on a server started with the customer toolset
- **THEN** exactly these thirteen tools are listed: `list_menu`, `get_side_dish_options`, `get_product_photos`, `get_ordering_availability`, `check_delivery_location`, `create_delivery_order`, `update_my_order`, `cancel_my_order`, `get_my_orders`, `get_reservation_hours`, `create_my_reservation`, `get_my_reservations`, `cancel_my_reservation`

#### Scenario: A staff tool on the customer server

- **WHEN** a client calls `pay_order` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

#### Scenario: A staff reservation tool on the customer server

- **WHEN** a client calls `confirm_reservation` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

#### Scenario: The removed feedback tool

- **WHEN** a client calls `record_my_feedback` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

#### Scenario: Photo upload is a staff tool

- **WHEN** a client calls `upload_product_photo` on a server started with the customer toolset
- **THEN** the call fails as an unknown tool and nothing is sent to the backend

### Requirement: The agent takes a reservation for the calling customer

`create_my_reservation` SHALL take a `name`, a `party_size`, a `starts_at` (date and time with offset) and optional `notes`, and SHALL create a reservation with `source` `agent`, the caller's identity from the headers (see "Customer tools identify the customer by phone or channel user id"), the origin from the headers and the channel the guest wrote on, stored `confirmed` or `requested` as the organization's auto-confirm policy decides. It SHALL require `X-Channel-Id`; without it the tool SHALL fail with an error saying the channel is missing, and SHALL NOT reach the backend. It SHALL book for a phone or for a user id of any supported channel. The tool SHALL return the reservation's id, name, party size, time and status, and, when the status is `requested`, its `pending_reason`. Its description SHALL tell the agent that a `confirmed` reservation is confirmed and that staff will confirm a `requested` one. Validation failures SHALL be returned as tool errors naming the field. A refusal for the reservation hours SHALL be returned as a tool error saying no reservation was created, giving the next opening when the backend sent one, and telling the agent to offer a time inside the hours from `get_reservation_hours`.

#### Scenario: Booking for six at eight

- **WHEN** `create_my_reservation` is called with header phone `573005551234`, channel `ch_1`, name "Ana", party size 6 and tomorrow at 20:00, and the organization's policy is off
- **THEN** a `requested` reservation with `source` `agent` and channel `whatsapp` for `+573005551234` with that channel id exists, and the tool returns it with `pending_reason` `disabled`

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

- **WHEN** `create_my_reservation` is called with `X-Customer-Channel` `instagram`, `X-Customer-User-Id` `17841400000000000`, channel `ch_9`, name "Ana", 2 people tomorrow at 20:00
- **THEN** a reservation with `source` `agent` and channel `instagram` exists whose contact holds that user id, and the tool returns it

#### Scenario: A booking outside the hours

- **WHEN** `create_my_reservation` is called for Saturday 07:00 and the backend answers `422` with code `OUTSIDE_RESERVATION_HOURS` and `next_opens_at` `2026-12-19T10:00:00-05:00`
- **THEN** the tool returns an error that says no reservation was created, contains `2026-12-19T10:00:00-05:00`, and names `get_reservation_hours`

#### Scenario: Outside the hours with no opening this week

- **WHEN** the backend answers `422` with code `OUTSIDE_RESERVATION_HOURS` and `next_opens_at` `null`
- **THEN** the tool returns an error that says no reservation was created and that no reservation hours open in the next seven days
