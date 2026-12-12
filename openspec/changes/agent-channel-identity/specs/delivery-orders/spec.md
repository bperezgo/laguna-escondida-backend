# Spec Delta

## MODIFIED Requirements

### Requirement: Takeaway and delivery orders carry a contact

An order MAY carry a customer name, a customer phone and, when the customer agent creates it, a customer identity (a channel and that channel's user id, as `reservations` defines). A `takeaway` or `delivery` order created by staff SHALL require a customer phone. One created by the customer agent SHALL require a customer phone or a customer identity, or both. A `delivery` order SHALL also require a non-empty delivery address and a delivery location (see the next requirement), whoever creates it. A `dine_in` order SHALL NOT require any of these. Every `takeaway` and `delivery` order SHALL therefore have a phone or a linked contact.

A missing phone SHALL be stored as no value, never as an empty string or a placeholder number.

The delivery address is free text for the rider (street, building, apartment, door) and SHALL NOT be used to locate the order.

A request missing a required field SHALL be rejected with a validation error naming it, and no order SHALL be created.

The contact SHALL be stored on the order itself and SHALL NOT create, change or depend on a fiscal customer (bill owner). Choosing the fiscal customer for an invoice SHALL keep happening at payment time, unchanged.

#### Scenario: Takeaway without a phone

- **WHEN** staff create an order with `order_type: "takeaway"` and no phone
- **THEN** the request fails with a validation error naming `customer_phone` and no order exists

#### Scenario: Staff send only an identity

- **WHEN** staff create an order with `order_type: "takeaway"`, a `customer_identity` and no phone
- **THEN** the request fails with a validation error naming `customer_phone` and no order exists

#### Scenario: An agent takeaway for a guest without a phone

- **WHEN** the customer agent creates an order with `order_type: "takeaway"`, `customer_identity` `{"channel":"whatsapp","id":"CO.1708865504238704"}` and no phone
- **THEN** the order is created with no phone and linked to the contact holding that user id

#### Scenario: An agent order with neither

- **WHEN** the customer agent creates an order with `order_type: "delivery"`, an address, a location, and neither a phone nor a `customer_identity`
- **THEN** the request fails with a validation error naming `customer_phone` and no order exists

#### Scenario: An agent order with an invalid identity

- **WHEN** the customer agent creates an order with `customer_identity` `{"channel":"whatsapp","id":"CO.<script>"}`
- **THEN** the request fails with a validation error naming `customer_identity.id` and no order exists

#### Scenario: Delivery without an address

- **WHEN** an order is created with `order_type: "delivery"`, a phone, a location and no address
- **THEN** the request fails with a validation error and no order exists

#### Scenario: Dine-in with no contact

- **WHEN** an order is created with `order_type: "dine_in"` and no contact fields
- **THEN** the order is created exactly as orders are created today

#### Scenario: A delivery contact is not a fiscal customer

- **WHEN** a delivery order is created for a phone that matches no bill owner
- **THEN** the order is created and no bill owner is created or modified

### Requirement: The order lists can be filtered by type and phone

The active order list and the closed order list SHALL each accept an optional order type filter, an optional customer phone filter, and an optional customer identity filter (`identity_channel` with `identity_id`). The identity filter SHALL match orders linked to the contact holding that channel and user id. When several are given an order SHALL match all of them, except that a phone given together with an identity SHALL be used alone. With no filter each list SHALL return exactly what it returns today. An invalid order type, phone or identity, or only one of `identity_channel` and `identity_id`, SHALL be rejected with a validation error. A filter value that is present but empty SHALL be rejected, never read as no filter.

#### Scenario: Only delivery orders

- **WHEN** the active list is requested with `order_type=delivery` while two dine-in and one delivery order are active
- **THEN** only the delivery order is returned

#### Scenario: Paid deliveries being prepared

- **WHEN** the closed list is requested with `order_type=delivery`
- **THEN** only delivery orders closed during the business day are returned

#### Scenario: One customer's orders

- **WHEN** the active list is requested with a customer phone
- **THEN** only active orders stored with that phone are returned, of any type

#### Scenario: One user id's orders

- **WHEN** agent orders are active for `whatsapp` `CO.1708865504238704`, for `whatsapp` `CO.1869986527527817` and for a staff takeaway with a phone, and the active list is requested with `identity_channel=whatsapp` and `identity_id=CO.1708865504238704`
- **THEN** only the orders of `CO.1708865504238704` are returned

#### Scenario: The same id on another channel

- **WHEN** a contact holds the `messenger` user id `6123456789012345` and has an active order, and the active list is requested with `identity_channel=instagram` and `identity_id=6123456789012345`
- **THEN** that order is not returned

#### Scenario: An identity filter with only its id

- **WHEN** the active list is requested with `identity_id=CO.1708865504238704` and no `identity_channel`
- **THEN** the request fails with a validation error naming `identity_channel`

#### Scenario: An empty identity filter

- **WHEN** the active list is requested with `identity_channel=whatsapp` and `identity_id=` (empty)
- **THEN** the request fails with a validation error and no order is returned

#### Scenario: Another organization's guest

- **WHEN** organizations A and B each have an active agent order for the `whatsapp` user id `CO.1708865504238704`, and A's active list is requested with that identity
- **THEN** only A's order is returned

#### Scenario: No filter

- **WHEN** either list is requested with no filter
- **THEN** it returns the same orders as before this change

## ADDED Requirements

### Requirement: An agent order is linked to the guest's contact

An order the customer agent creates with a phone or a customer identity SHALL be linked to the guest's contact, found or created as `reservations` defines for a contact touch, and the contact SHALL gain the identity's user id when it has none for that channel. A staff order SHALL NOT be linked to a contact. The link SHALL be fixed at creation. Order responses SHALL NOT expose the contact's user ids.

#### Scenario: The guest's second order

- **WHEN** the agent creates two orders for `whatsapp` `CO.1708865504238704` with no phone
- **THEN** both orders are linked to the same contact

#### Scenario: A guest known by phone and user id

- **WHEN** a contact holds the phone `+573005551234` and no user id, and the agent creates an order with that phone and `whatsapp` user id `CO.1708865504238704`
- **THEN** the order is linked to that contact, which now holds the user id too

#### Scenario: A staff takeaway

- **WHEN** staff create a takeaway order with phone `+573005551234`
- **THEN** the order is not linked to any contact

### Requirement: An order records the channel the guest wrote on

An order the customer agent creates SHALL record in its origin the channel the guest wrote on (`whatsapp`, `instagram`, `messenger`, `tiktok` or `web`): the identity's channel, or `whatsapp` when the agent sends only a phone. Order responses SHALL return it as `origin.channel`. A staff order SHALL have no channel.

#### Scenario: An Instagram order

- **WHEN** the agent creates an order with `customer_identity` `{"channel":"instagram","id":"17841400000000000"}`
- **THEN** reading the order returns `origin.channel` `instagram`

#### Scenario: An older runtime sends only a phone

- **WHEN** the agent creates an order with phone `+573005551234` and no identity
- **THEN** the order's `origin.channel` is `whatsapp`
