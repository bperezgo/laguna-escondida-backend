# Spec Delta

## MODIFIED Requirements

### Requirement: The dashboard lists takeaway and delivery orders by status

Admins and managers SHALL be able to list the organization's paid, not voided takeaway and delivery orders with, for each: the order identifier, order type, customer name and phone (or no phone, shown as "Sin teléfono"), the channel of an agent order, delivery address, location and map link for deliveries, delivery status, courier, the instant it entered its current status and its last failure reason.

The list SHALL include every order that is not `delivered`, whatever its day, and orders `delivered` during the current business day. It SHALL accept an optional delivery status filter and an optional order type filter. An invalid filter value SHALL be rejected with a validation error.

Changes to a listed order's delivery status, and orders becoming `ready`, SHALL be reflected in an open dashboard without a reload.

#### Scenario: Orders on the road

- **WHEN** the list is requested with status `out_for_delivery`
- **THEN** only orders on the road are returned, each with its courier

#### Scenario: Yesterday's undelivered order

- **WHEN** a delivery order paid yesterday is still `failed`
- **THEN** it is on today's list

#### Scenario: Courier cannot read the dashboard

- **WHEN** a courier requests the dashboard list
- **THEN** the request fails with `403`

#### Scenario: A paid agent order without a phone

- **WHEN** a paid agent delivery order with no phone, taken on WhatsApp, is listed
- **THEN** it shows "Sin teléfono" and no call link, and its channel "WhatsApp"

### Requirement: A courier sees what they can claim and what they carry

A courier SHALL be able to list:
- the organization's `ready` delivery orders with no courier, oldest ready first;
- their own `out_for_delivery` orders, in the order they were set out for delivery, oldest first.

Each SHALL carry the order identifier, customer name and phone (or no phone, shown as "Sin teléfono"), delivery address, map link and lines. Neither list SHALL include other couriers' orders or amounts beyond whether the order is paid.

#### Scenario: Juan's queue

- **WHEN** Juan claimed order A at 12:10 and order B at 12:05, and Pedro has order C on the road
- **THEN** Juan's list returns B then A, and not C

#### Scenario: Carrying an order without a phone

- **WHEN** Juan carries an agent delivery order with no phone
- **THEN** his list shows it with "Sin teléfono" and no call link

### Requirement: Orders can be printed as a bag slip

From the dashboard, staff SHALL be able to print a slip for a takeaway or delivery order with: the order identifier, order type, customer name and phone (or "Sin teléfono" when the order has none), the delivery address, a QR code of the map link for deliveries, and the lines with their quantities. The slip SHALL show that the order is paid and SHALL NOT show the amount.

#### Scenario: Printing a delivery slip

- **WHEN** a manager prints the slip of a paid delivery order
- **THEN** the slip shows the address and a QR code that opens the order's map link

#### Scenario: Printing the slip of an order without a phone

- **WHEN** a manager prints the slip of a paid agent takeaway order with no phone
- **THEN** the slip shows "Sin teléfono" where the phone goes
