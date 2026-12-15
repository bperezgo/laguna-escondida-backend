# Spec Delta

## RENAMED Requirements

- FROM: `### Requirement: Reservation tools identify the customer by phone or channel user id`
- TO: `### Requirement: Customer tools identify the customer by phone or channel user id`

- FROM: `### Requirement: Customer tools act only for the phone and location the channel supplied`
- TO: `### Requirement: Customer tools act only for the identity and location the channel supplied`

## MODIFIED Requirements

### Requirement: Customer tools identify the customer by phone or channel user id

The order and reservation tools SHALL take the customer only from headers set by the agent runtime, never from a tool argument: `X-Customer-Phone` (a valid international number), and `X-Customer-Channel` (`whatsapp`, `instagram`, `messenger`, `tiktok` or `web`) with `X-Customer-User-Id` (that channel's user id). A user id SHALL be matched only together with its channel. A present but invalid header SHALL fail the call, and so SHALL a user id without its channel. `X-Customer-Phone` SHALL be accepted only with `X-Customer-Channel` `whatsapp`, the only channel that verifies the number; with another channel, or with no channel, the call SHALL fail. A call with neither a phone nor a user id SHALL fail with a tool error saying the customer identity is missing. Every one of these failures SHALL happen before any backend request.

#### Scenario: Neither header

- **WHEN** `get_my_reservations` is called with neither `X-Customer-Phone` nor `X-Customer-User-Id`
- **THEN** the tool returns an error saying the customer identity is missing and no backend request is made

#### Scenario: Neither header on an order tool

- **WHEN** `get_my_orders` is called with neither `X-Customer-Phone` nor `X-Customer-User-Id`
- **THEN** the tool returns an error saying the customer identity is missing, no backend request is made, and no order is listed

#### Scenario: A malformed user id header

- **WHEN** `create_my_reservation` is called with `X-Customer-Channel` `whatsapp`, `X-Customer-User-Id` `CO.<script>` and no phone
- **THEN** the tool returns an error saying the customer user id is not valid and no backend request is made

#### Scenario: A user id without its channel

- **WHEN** `get_my_reservations` is called with `X-Customer-User-Id` `CO.1708865504238704` and no `X-Customer-Channel`
- **THEN** the tool returns an error saying the user id needs its channel and no backend request is made

#### Scenario: A phone without its channel

- **WHEN** `create_delivery_order` is called with `X-Customer-Phone` `573005551234` and no `X-Customer-Channel`
- **THEN** the tool returns an error saying the phone needs its channel, no backend request is made, and no order is created

#### Scenario: A phone typed into a web chat

- **WHEN** `cancel_my_reservation` is called with `X-Customer-Channel` `web`, a session user id, and `X-Customer-Phone` `573005551234`
- **THEN** the tool returns an error saying the phone is only accepted from WhatsApp, no backend request is made, and the reservations of `+573005551234` are unchanged

#### Scenario: A phone typed into Instagram for an order

- **WHEN** `create_delivery_order` is called with `X-Customer-Channel` `instagram`, a user id, and `X-Customer-Phone` `573005551234`
- **THEN** the tool returns an error saying the phone is only accepted from WhatsApp and no order is created

#### Scenario: The conversation names another user id

- **WHEN** the request headers carry `whatsapp` and `CO.1708865504238704` and the model was told to look up `CO.1869986527527817`
- **THEN** the tool can only return reservations for `CO.1708865504238704`, because no tool argument can carry another identity

### Requirement: Customer tools act only for the identity and location the channel supplied

Every customer tool that touches orders SHALL take the customer only as "Customer tools identify the customer by phone or channel user id" defines. `check_delivery_location` and `create_delivery_order` SHALL take the delivery location only from the `X-Customer-Location` header (`<latitude>,<longitude>` in decimal degrees), set by the runtime from the location the customer shared in the channel. No customer tool SHALL accept a phone, a user id or coordinates as a tool argument.

A call that needs a header and finds it missing, empty or invalid SHALL fail with a tool error saying which, and SHALL NOT reach the backend.

#### Scenario: Phone header missing

- **WHEN** `get_my_orders` is called with neither `X-Customer-Phone` nor `X-Customer-User-Id`
- **THEN** the tool returns an error saying the customer identity is missing and no backend request is made

#### Scenario: The conversation names another number

- **WHEN** the request header carries `+573005551234` and the model was told to look up `+573119998877`
- **THEN** the tool can only return orders for `+573005551234`, because no tool argument can carry the other number

#### Scenario: No pin shared yet

- **WHEN** `check_delivery_location` is called without `X-Customer-Location`
- **THEN** the tool returns an error asking for the customer's location and no backend request is made

### Requirement: Customer tools act only on the caller's orders

`update_my_order` and `cancel_my_order` take an order id. The server SHALL act on it only if it is among the active orders of the caller's identity from the headers: their phone when `X-Customer-Phone` is present, otherwise their channel and user id together. Any other id, including one belonging to another customer or one already paid or voided, SHALL fail with the same "order not found" tool error, without revealing whether such an order exists, and SHALL NOT change anything. An empty identity SHALL never match, and SHALL never be read as "every order".

#### Scenario: Another customer's order id

- **WHEN** `cancel_my_order` is called with the id of an active order stored with a different phone
- **THEN** the tool returns "order not found" and that order is unchanged

#### Scenario: Another user id's order

- **WHEN** `cancel_my_order` is called with `whatsapp` user id `CO.1708865504238704` and the id of an active order of `CO.1869986527527817`
- **THEN** the tool returns "order not found" and that order is unchanged

#### Scenario: A staff order with a phone

- **WHEN** `update_my_order` is called with `whatsapp` user id `CO.1708865504238704` and no phone, and the id of an active staff takeaway order
- **THEN** the tool returns "order not found" and that order is unchanged

#### Scenario: Cancelling one's own order by user id

- **WHEN** `cancel_my_order` is called with `whatsapp` user id `CO.1708865504238704` and the id of that guest's unpaid order created without a phone
- **THEN** the order is voided

### Requirement: The agent creates takeaway and delivery orders for the calling customer

`create_delivery_order` SHALL take the order type (`takeaway` or `delivery`), the lines (product id, quantity, optional notes, and optional choice ids for a plate with option slots), an optional customer name, an optional `payment_terms_accepted` flag, and, for `delivery`, the address reference for the rider. It SHALL create the order with the caller's identity from the headers (the phone when present, the channel and user id when present, or both) and, for `delivery`, the header location. It SHALL generate all order and line identifiers itself. `dine_in` SHALL be rejected before reaching the backend. `update_my_order` SHALL take its lines in the same shape. It SHALL NOT take a delivery fee as an argument.

`payment_terms_accepted` SHALL mean the customer confirmed a summary that showed the payment terms `get_ordering_availability` reported. The order SHALL get a QR only when it is true (see `payment-links`); without it the order SHALL still be created.

The tool SHALL return the created order's id, type, total, zone and delivery fee (for delivery), payment state `awaiting_payment`, its `payment_strategy`, how to pay it, `payment_expires_at`, and its lines with names, quantities and, for plates with option slots, each slot's resolved choice name. The total SHALL include the delivery fee. How to pay SHALL be, under `wompi`, `payment_url` (the order's active payment link) and `payment_qr_url` (the public image URL of its active QR), each omitted when the order has none; and under `manual`, `payment_instructions`. Its description SHALL say the order is paid only with what the tool returned for it, that `payment_qr_url` is an image to send to the customer with `payment_url` as the alternative, that a manual order is confirmed by staff, and that the order is cancelled if unpaid at `payment_expires_at`. Backend failures SHALL be returned as tool errors that state the reason: unknown product, a choice that is not an option of the plate, two choices for one slot, missing address, outside delivery zone, the order type paused (with its reason), the order type outside its hours (with when it next opens), and payment links not configured (`the order was not created: payment links are not configured for this organization`).

#### Scenario: A delivery order from WhatsApp

- **WHEN** `create_delivery_order` is called with header phone `573005551234`, a header location inside zone "Centro", type `delivery`, an address and two lines
- **THEN** an unpaid `delivery` order stored with phone `+573005551234`, that location and zone "Centro" exists, and the tool returns it as `awaiting_payment` with `payment_strategy: wompi` and an `https://checkout.wompi.co/l/…` `payment_url`

#### Scenario: A takeaway for a guest WhatsApp hides the number of

- **WHEN** `create_delivery_order` is called with no `X-Customer-Phone`, `X-Customer-Channel` `whatsapp`, `X-Customer-User-Id` `CO.1708865504238704`, type `takeaway` and one line
- **THEN** an unpaid `takeaway` order with no phone exists, linked to the contact holding that user id, and the tool returns it as `awaiting_payment`

#### Scenario: A delivery from Instagram

- **WHEN** `create_delivery_order` is called with `X-Customer-Channel` `instagram`, `X-Customer-User-Id` `17841400000000000`, a header location inside zone "Centro", type `delivery` and an address
- **THEN** an unpaid `delivery` order with no phone and `origin.channel` `instagram` exists, and the tool returns it

#### Scenario: An order with a QR

- **WHEN** `create_delivery_order` is called with `payment_terms_accepted: true` for an organization that can offer a QR
- **THEN** the tool returns the order with a `payment_url` and a `payment_qr_url`

#### Scenario: The terms were not shown

- **WHEN** `create_delivery_order` is called without `payment_terms_accepted` for an organization that can offer a QR
- **THEN** the tool returns the order with a `payment_url` and no `payment_qr_url`

#### Scenario: A manual order

- **WHEN** `create_delivery_order` is called for an organization on `manual`
- **THEN** the tool returns the order as `awaiting_payment` with `payment_strategy: manual`, the organization's `payment_instructions` and its `payment_expires_at`, and no `payment_url`

#### Scenario: Dine-in is not offered

- **WHEN** `create_delivery_order` is called with type `dine_in`
- **THEN** the tool returns an error and no order is created

#### Scenario: Delivery outside the area

- **WHEN** `create_delivery_order` is called with type `delivery` and a header location outside every zone
- **THEN** the tool returns an "outside delivery zone" error and no order is created

#### Scenario: Delivery without a pin

- **WHEN** `create_delivery_order` is called with type `delivery` and no `X-Customer-Location`
- **THEN** the tool returns an error asking for the location and no order is created

#### Scenario: Delivery paused between the check and the order

- **WHEN** `get_ordering_availability` reported delivery available, delivery is then paused, and `create_delivery_order` is called with type `delivery`
- **THEN** the tool returns an error saying deliveries are paused, with the reason, and no order is created

#### Scenario: Takeaway after hours

- **WHEN** `create_delivery_order` is called with type `takeaway` outside the takeaway hours
- **THEN** the tool returns an error saying takeaway is closed and when it next opens, and no order is created

#### Scenario: No payment links configured

- **WHEN** `create_delivery_order` is called for an organization on `wompi` without payment links configured
- **THEN** the tool returns an error containing "payment links are not configured" and no order is created

#### Scenario: Wompi did not create the link

- **WHEN** `create_delivery_order` creates an order but Wompi failed to create its link
- **THEN** the tool returns the order as `awaiting_payment` with no `payment_url`

#### Scenario: A tilapia with fries

- **WHEN** `create_delivery_order` is called with a tilapia line carrying the choice id of "Papas"
- **THEN** the order is created and the tool returns the line with Arroz blanco, Papas and Ensalada

#### Scenario: The customer insists on two sides in one slot

- **WHEN** `create_delivery_order` is called with a tilapia line carrying both "Canastas" and "Papas"
- **THEN** the tool returns an error saying the "Acompañante" slot takes one choice, and no order is created

#### Scenario: The fee is in the returned order

- **WHEN** `create_delivery_order` creates a delivery order with lines worth `32000` inside zone "Centro" (fee `5000`)
- **THEN** the tool returns delivery fee `5000` and total `37000`

### Requirement: The agent can report the calling customer's order progress

`get_my_orders` SHALL return, newest first, the orders of the caller's identity from the headers (their phone when `X-Customer-Phone` is present, otherwise their channel and user id together) that are unpaid and active, paid during the current business day, or expired unpaid during the current business day, and nothing about any other order. For each order it SHALL return the id, type, creation time, total (including any delivery fee), the delivery fee for a delivery order, payment state (`awaiting_payment`, `paid` or `expired`), its `payment_strategy`, and each line's product name, quantity and kitchen state (`created`, `in_progress`, `completed`, `cancelled`). For an order that is `awaiting_payment` it SHALL also return `payment_expires_at` and how to pay it: under `wompi`, the `payment_url` of its active link and the `payment_qr_url` of its active QR, each when it has one; under `manual`, its `payment_instructions` and `payment_under_review`. Orders voided for any other reason SHALL NOT be returned. When there is no such order it SHALL return an empty list, not an error.

#### Scenario: Two customers with orders

- **WHEN** customers A and B each have an order and `get_my_orders` is called with A's phone in the header
- **THEN** only A's order is returned

#### Scenario: Two user ids with orders

- **WHEN** `whatsapp` user ids `CO.1708865504238704` and `CO.1869986527527817` each have an order with no phone, and `get_my_orders` is called with only the first user id
- **THEN** only the first guest's order is returned

#### Scenario: Paid and being prepared

- **WHEN** a customer's delivery order was paid and has one line `completed` and one `in_progress`
- **THEN** `get_my_orders` returns it as `paid` with both lines and their states, and no `payment_url`

#### Scenario: Awaiting payment

- **WHEN** a customer's order is unpaid and its link was replaced by a change
- **THEN** `get_my_orders` returns it as `awaiting_payment` with the new link's `payment_url`

#### Scenario: A manual order being checked

- **WHEN** a customer's manual order is unpaid and staff marked its payment under review
- **THEN** `get_my_orders` returns it as `awaiting_payment` with `payment_under_review: true` and its `payment_instructions`

#### Scenario: Expired today

- **WHEN** a customer's order expired unpaid an hour ago
- **THEN** `get_my_orders` returns it as `expired`, with no `payment_url`, `payment_qr_url` or `payment_instructions`

#### Scenario: No orders

- **WHEN** `get_my_orders` is called for a phone with no order today
- **THEN** the tool returns an empty list

#### Scenario: No orders for a user id

- **WHEN** `get_my_orders` is called for a user id with no contact, while other guests have orders today
- **THEN** the tool returns an empty list

#### Scenario: A delivery's fee

- **WHEN** a customer has an unpaid delivery order with fee `5000`
- **THEN** `get_my_orders` returns it with delivery fee `5000` and a total that includes it

### Requirement: The agent takes a reservation for the calling customer

`create_my_reservation` SHALL take a `name`, a `party_size`, a `starts_at` (date and time with offset) and optional `notes`, and SHALL create a reservation with `source` `agent`, the caller's identity from the headers (see "Customer tools identify the customer by phone or channel user id"), the origin from the headers and the channel the guest wrote on, stored `confirmed` or `requested` as the organization's auto-confirm policy decides. It SHALL require `X-Channel-Id`; without it the tool SHALL fail with an error saying the channel is missing, and SHALL NOT reach the backend. It SHALL book for a phone or for a user id of any supported channel. The tool SHALL return the reservation's id, name, party size, time and status, and, when the status is `requested`, its `pending_reason`. Its description SHALL tell the agent that a `confirmed` reservation is confirmed and that staff will confirm a `requested` one. Validation failures SHALL be returned as tool errors naming the field.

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

### Requirement: Customer tools pass on the origin the runtime supplied

`create_my_reservation` and `create_delivery_order` SHALL read `X-Channel-Id`, `X-Conversation-Id`, `X-Contact-Id`, `X-Attribution-Source`, `X-Attribution-Ad-Id`, `X-Attribution-Clicked-At`, `X-Attribution-Campaign-Id` and `X-Attribution-Campaign-Name` from the incoming MCP request and SHALL send them as the created item's origin, `X-Contact-Id` as `marketing_contact_id`, together with the channel the guest wrote on (see "Customer tools identify the customer by phone or channel user id"). No customer tool SHALL accept any of these as a tool argument, and no tool response SHALL include them. On `create_delivery_order` every one of these headers SHALL be optional. An `X-Contact-Id` that is not a UUID SHALL be dropped and the item created without it.

#### Scenario: An order from an ad

- **WHEN** `create_delivery_order` is called with `X-Attribution-Source: meta_ctwa` and `X-Attribution-Ad-Id: 120210000000001`
- **THEN** the order is stored with that attribution, and the tool's response does not mention it

#### Scenario: An order before marketing-app sends the headers

- **WHEN** `create_delivery_order` is called with a phone and none of these headers
- **THEN** the order is created with no channel id, conversation id, contact id or attribution, and channel `whatsapp`

#### Scenario: A reservation with the contact id

- **WHEN** `create_my_reservation` is called with `X-Contact-Id: 7f3a2b1c-0000-4000-8000-000000000001`
- **THEN** the reservation's origin has `marketing_contact_id` `7f3a2b1c-0000-4000-8000-000000000001`, and the tool's response does not mention it

#### Scenario: A malformed contact id

- **WHEN** `create_delivery_order` is called with `X-Contact-Id: '; DROP TABLE contacts;--` or a 300-character value
- **THEN** the order is created with no `marketing_contact_id`

#### Scenario: The contact id as an argument

- **WHEN** a client lists the customer tools and reads their input schemas
- **THEN** no tool has a `marketing_contact_id` or `contact_id` property, so the agent cannot set it

#### Scenario: The channel in the origin

- **WHEN** `create_delivery_order` is called with `X-Customer-Channel` `messenger` and a Messenger user id
- **THEN** the order's origin has channel `messenger`, and the tool's response does not mention it
