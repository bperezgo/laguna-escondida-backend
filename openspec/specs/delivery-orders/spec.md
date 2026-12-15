# delivery-orders Specification

## Purpose
Lets an order say how it leaves the restaurant (eaten in, picked up, or delivered) and carry what is needed to hand it over, so takeaway and delivery orders can be taken from customers outside the restaurant, are only accepted where the rider can go, are only prepared once paid, and can be found by the customer's phone and shown apart from dine-in orders.

## Requirements

### Requirement: Every order has an order type

Every order SHALL have exactly one order type: `dine_in`, `takeaway` or `delivery`. An order created without an order type SHALL be `dine_in`. An order type outside these three values SHALL be rejected with a validation error, and no order SHALL be created.

The order type SHALL be returned on every order read (the active list, a single order, the closed list and a single closed order).

#### Scenario: Creating an order without a type

- **WHEN** an order is created with no order type
- **THEN** the order is created as `dine_in` and reads return `order_type: "dine_in"`

#### Scenario: An unknown order type

- **WHEN** an order is created with `order_type: "pickup"`
- **THEN** the request fails with a validation error and no order exists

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

### Requirement: A delivery is accepted only inside a delivery zone

A `delivery` order SHALL carry a location as latitude and longitude in decimal degrees (latitude in [-90, 90], longitude in [-180, 180]). It SHALL be created only if that point lies inside an active delivery zone (see `delivery-zones`), and the order SHALL record which zone. If the point lies in no active zone, or no zone is active, the request SHALL be rejected with an "outside delivery zone" error, and no order SHALL be created.

The location SHALL be returned on order reads together with a map link built from it, so the rider can navigate to it.

`takeaway` and `dine_in` orders SHALL NOT require a location; one sent with them SHALL be ignored.

#### Scenario: Inside a zone

- **WHEN** a delivery order is created with a location inside the active zone "Centro"
- **THEN** the order is created, records zone "Centro", and reads return the location and a map link

#### Scenario: Outside every zone

- **WHEN** a delivery order is created with a location outside all active zones
- **THEN** the request fails with an "outside delivery zone" error and no order exists

#### Scenario: No zone configured

- **WHEN** a delivery order is created while no delivery zone is active
- **THEN** the request fails with an "outside delivery zone" error and no order exists

#### Scenario: Delivery without a location

- **WHEN** a delivery order is created with a phone and an address but no location
- **THEN** the request fails with a validation error and no order exists

### Requirement: Customer phones are stored in one canonical form

A customer phone SHALL be stored in E.164 form (`+` followed by country code and number), and phones from any country SHALL be accepted. Spaces, dashes, dots and parentheses SHALL be ignored. Then:

- a number starting with `+` SHALL be read as an international number;
- a number without `+` SHALL be read as a number of the restaurant's configured home region, which also accepts that region's numbers written with their country code but no `+`.

The result SHALL be stored only if it is a valid number for its country. Any other value SHALL be rejected with a validation error. The same normalization SHALL be applied to a phone used as a search filter, so a search matches however either number was typed.

A phone that comes from the messaging channel's verified sender is always international (country code included, no `+`) and SHALL be read as international whatever the home region.

#### Scenario: A local number with home region Colombia

- **WHEN** the home region is Colombia and an order is created with phone `300 555 1234`
- **THEN** the stored phone is `+573005551234`

#### Scenario: A foreign number

- **WHEN** an order is created with phone `+1 415 555 0132`
- **THEN** the stored phone is `+14155550132`

#### Scenario: A WhatsApp sender from another country

- **WHEN** the channel supplies sender `34612345678` (Spain) while the home region is Colombia
- **THEN** the stored phone is `+34612345678`

#### Scenario: A malformed phone

- **WHEN** an order is created with phone `12345`
- **THEN** the request fails with a validation error and no order exists

#### Scenario: Searching with a differently formatted phone

- **WHEN** an order was stored with `+573005551234` and the active list is filtered by `300-555-1234`
- **THEN** that order is returned

### Requirement: Unpaid takeaway and delivery orders are held out of the kitchen

The lines of a `takeaway` or `delivery` order SHALL NOT appear on any kitchen board, and SHALL NOT be set in progress or completed, until the order is paid. An attempt to set such a line in progress or complete it SHALL be refused with an "awaiting payment" conflict error, whoever makes it. `dine_in` orders SHALL behave as before.

While held, the order SHALL stay editable and voidable like any open order, and its stock SHALL be reserved exactly as for any order at creation (voiding returns it).

#### Scenario: A delivery order before payment

- **WHEN** a delivery order is created with a kitchen line
- **THEN** the line is not on the kitchen board

#### Scenario: Starting a held line

- **WHEN** staff set a line of an unpaid takeaway order in progress
- **THEN** the request fails with an "awaiting payment" error and the line is unchanged

#### Scenario: Dine-in is not held

- **WHEN** a dine-in order is created with a kitchen line
- **THEN** the line is on the kitchen board immediately, as today

### Requirement: Paying a held order releases it to the kitchen

When a `takeaway` or `delivery` order is paid, its lines SHALL appear on the kitchen boards of their areas, live, without a reload, and SHALL then follow the kitchen line lifecycle of paid orders (`kitchen-line-lifecycle` in `kitchen-lines-outlive-payment`). The kitchen's waiting time for those lines SHALL be measured from the payment instant, not from when the order was created.

#### Scenario: Payment arrives

- **WHEN** a delivery order created at 12:00 is paid at 12:20
- **THEN** its lines appear on the kitchen board with a waiting time starting at 12:20

#### Scenario: Prepared after payment

- **WHEN** a released line is completed
- **THEN** the request succeeds and the order remains closed and paid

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

### Requirement: Orders replicated from the restaurant stay dine-in

An order replicated to the cloud from the restaurant SHALL be stored as `dine_in` with no contact or location, whatever its content, and replication SHALL keep working with nodes that know nothing about order types. Replicating an existing order again SHALL NOT change its order type, contact or location.

#### Scenario: A pushed restaurant order

- **WHEN** the restaurant pushes a new order to the cloud
- **THEN** the cloud stores it as `dine_in` and it does not appear in the `order_type=delivery` list

### Requirement: Changing an order keeps its type, contact and location

Updating an order's products or details SHALL NOT change its order type, contact, location, zone or delivery fee. The order's total after the update SHALL be the sum of its new lines plus its unchanged delivery fee.

#### Scenario: Changing the lines of a delivery order

- **WHEN** an unpaid delivery order's lines are replaced
- **THEN** the order is still `delivery` with the same phone, address, location and zone

#### Scenario: Changing lines after the zone was repriced

- **WHEN** an unpaid delivery order with fee `5000` has its lines replaced by lines worth `20000` after its zone's fee changed to `6000`
- **THEN** the order keeps fee `5000` and its total is `25000`

### Requirement: Deliveries are taken in the cloud only
A `delivery` order SHALL be created only in the cloud. A `delivery` order sent to the edge box SHALL be rejected with `422 Unprocessable Entity` and the code `DELIVERY_CLOUD_ONLY`, before any zone check, and no order SHALL be created. `dine_in` and `takeaway` orders on the box SHALL behave as before.

#### Scenario: Delivery on the box
- **WHEN** a delivery order with a valid location is sent to the box
- **THEN** the box responds `422` with code `DELIVERY_CLOUD_ONLY` and no order exists

#### Scenario: Takeaway on the box
- **WHEN** a takeaway order with a contact is sent to the box
- **THEN** the order is created as before

#### Scenario: Delivery in the cloud
- **WHEN** a delivery order with a location inside an active zone is sent to the cloud
- **THEN** the order is created and records the zone, as before

### Requirement: Takeaway and delivery orders are taken only while available

Creating a `takeaway` or `delivery` order SHALL be refused while that order type is unavailable for the organization at the moment of the request (see `ordering-availability`), and no order SHALL be created. The rule SHALL apply to every creator, staff and agent alike.
- A paused type SHALL be refused with `422 Unprocessable Entity`, code `ORDERING_PAUSED`, the order type and the `paused_reason`.
- A type outside its hours SHALL be refused with `422 Unprocessable Entity`, code `OUTSIDE_ORDERING_HOURS`, the order type and `next_opens_at`.

The check SHALL run after the request is validated and, on the box, after the delivery cloud-only refusal. For a delivery, it SHALL run before the zone check.

`dine_in` orders SHALL NOT be affected. Updating, voiding or paying an order that already exists SHALL NOT be affected.

#### Scenario: Delivery while paused

- **WHEN** delivery is paused and a valid delivery order inside an active zone is created
- **THEN** the request fails with `422` and code `ORDERING_PAUSED`, and no order exists

#### Scenario: Takeaway after closing

- **WHEN** the takeaway schedule has only Monday 11:30–22:30 and a takeaway order is created on Monday at 23:00
- **THEN** the request fails with `422`, code `OUTSIDE_ORDERING_HOURS` and `next_opens_at` the next Monday 11:30

#### Scenario: Delivery paused but takeaway open

- **WHEN** delivery is paused, takeaway is available, and a takeaway order is created
- **THEN** the takeaway order is created

#### Scenario: Dine-in is never gated

- **WHEN** both delivery and takeaway are paused and a dine-in order is created
- **THEN** the order is created as before

#### Scenario: An existing order during a pause

- **WHEN** an unpaid delivery order exists and delivery is then paused
- **THEN** its lines can still be changed and it can still be voided or paid

#### Scenario: Nothing configured

- **WHEN** an organization has no ordering settings and a takeaway order is created at any hour
- **THEN** the order is created as before

### Requirement: Agent orders are paid with a payment link

A `takeaway` or `delivery` order created by the customer agent (an agent order) SHALL be paid
the way its payment strategy says (see `payment-strategies`). Under `wompi` it SHALL be paid
through its payment link or its QR (see `payment-links`), or by staff. Under `manual` it SHALL
get neither and SHALL be paid by staff. Staff-created and `dine_in` orders SHALL NOT get a
payment link, a QR or a payment strategy and SHALL behave as before.

#### Scenario: A WhatsApp delivery order

- **WHEN** the customer agent creates a delivery order for an organization on `wompi`, with or without origin channel `laguna-escondida-whatsapp`
- **THEN** it has a payment link and stays held out of the kitchen until paid

#### Scenario: A WhatsApp order for a restaurant that confirms by hand

- **WHEN** the customer agent creates a takeaway order for an organization on `manual`
- **THEN** it has no payment link and no QR, and stays held out of the kitchen until staff pay it

#### Scenario: A takeaway order taken at the till

- **WHEN** staff create a takeaway order
- **THEN** it has no payment link, as before

### Requirement: Agent orders need payment links configured

Creating an agent order for an organization on the `wompi` strategy SHALL be refused with
`422 Unprocessable Entity` and the code `PAYMENT_LINKS_NOT_CONFIGURED` when the organization does
not have payment links configured, and no order SHALL be created. The check SHALL run after the
request is validated and after the ordering availability check, before the zone check. An
organization on the `manual` strategy SHALL NOT need payment links. Staff-created orders SHALL
NOT be affected.

#### Scenario: An organization without Wompi

- **WHEN** an agent takeaway order is created for an organization on `wompi` without payment links configured
- **THEN** the request fails with `422` and code `PAYMENT_LINKS_NOT_CONFIGURED`, and no order exists

#### Scenario: A manual organization without Wompi

- **WHEN** an agent takeaway order is created for an organization on `manual` with no Wompi integration
- **THEN** the order is created

#### Scenario: Staff in the same organization

- **WHEN** staff of that organization create a takeaway order
- **THEN** the order is created as before

### Requirement: An unpaid agent order expires

An agent order under `wompi` SHALL be voided when its active payment link has expired and it is
still unpaid, unless a signed pending transaction exists for it, in which case it SHALL wait
until that transaction resolves. An agent order under `wompi` with no payment link SHALL NOT
expire.

An agent order under `manual` SHALL be voided when its payment expiry has passed and it is still
unpaid, unless staff have marked its payment as under review, in which case it SHALL wait until
it is paid, voided or the mark is cleared.

Expiring SHALL deactivate the order's link and retire its QR, void the order exactly as staff
voiding it does (soft-deleted, stock returned, `order.cancelled` recorded), with the void reason
`payment_expired`, and SHALL record `order.expired`. Expiry SHALL run in the cloud at least once
a minute.

#### Scenario: Not paid in 30 minutes

- **WHEN** a `wompi` agent order created at 12:00 is still unpaid at 12:31
- **THEN** it is voided with reason `payment_expired`, its stock is returned, and `order.expired` is recorded

#### Scenario: A payment still pending

- **WHEN** an agent order's link expired and a signed `PENDING` transaction exists for it
- **THEN** the order is not voided until that transaction is approved (paid) or fails (voided on the next run)

#### Scenario: No link was created

- **WHEN** a `wompi` agent order has no payment link and 30 minutes pass
- **THEN** the order stays open for staff to pay or void

#### Scenario: A manual order nobody paid

- **WHEN** a `manual` agent order created at 12:00 with a 60 minute window is still unpaid at 13:01
- **THEN** it is voided with reason `payment_expired`, its stock is returned, and `order.expired` is recorded

#### Scenario: Staff are checking the transfer

- **WHEN** a `manual` agent order's payment expiry passes while it is marked under review
- **THEN** the order is not voided

#### Scenario: The review is dropped after the expiry

- **WHEN** staff clear the review mark of a `manual` order whose payment expiry has passed
- **THEN** the order is voided as expired on the next run

### Requirement: A delivery order records its zone's fee

When a `delivery` order is created, it SHALL record the delivery fee (with its base and ICO amount) of the zone it is accepted in, as that zone's fee is at that moment. `dine_in` and `takeaway` orders SHALL have no delivery fee. A delivery fee SHALL NOT be accepted from the request: one sent by the caller SHALL be ignored.

The order's total SHALL be the sum of its lines plus its delivery fee, and the amount charged for the order (the payment link and the paid amount) SHALL be that total. The delivery fee SHALL NOT be a line of the order: it SHALL NOT appear on any kitchen board, reserve or consume stock, or take a discount.

Every order read (the active list, a single order, the closed list and a single closed order) SHALL return the delivery fee apart from the lines, together with the total that includes it.

#### Scenario: Delivery into a zone with a fee

- **WHEN** a delivery order with lines worth `32000` is created with a pin inside zone "Centro" (fee `5000`)
- **THEN** the order records delivery fee `5000`, its total is `37000`, and its payment link charges `37000`

#### Scenario: Delivery into a free zone

- **WHEN** a delivery order with lines worth `32000` is created inside a zone with fee `0`
- **THEN** the order records delivery fee `0` and its total is `32000`

#### Scenario: Takeaway has no fee

- **WHEN** a takeaway order is created
- **THEN** it has no delivery fee and its total is the sum of its lines, as before

#### Scenario: A fee sent by the caller

- **WHEN** a delivery order is created inside zone "Centro" (fee `5000`) with a request that also says `delivery_fee: 0`
- **THEN** the order records delivery fee `5000`

#### Scenario: The fee is not cooked

- **WHEN** a delivery order with a fee is paid and released to the kitchen
- **THEN** only its product lines appear on the kitchen boards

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
