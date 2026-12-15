# closed-order-detail Specification

## Purpose

Lets staff explain a closed order's charges after it is paid, by seeing each of its lines as it was taken, alongside the grouped cuenta the customer received.

## Requirements

### Requirement: A closed order offers a grouped and a detailed view

The closed-order screen SHALL offer two views of the order's lines: "Cuenta", the grouped list that matches the printed cuenta, and "Detalle", every line individually. It SHALL open on "Cuenta". Switching views SHALL NOT change the totals shown or what the reprint button prints.

#### Scenario: Opening a closed order

- **WHEN** staff open a closed order
- **THEN** the "Cuenta" view is shown with one row per product

#### Scenario: Switching to the detail

- **WHEN** staff choose "Detalle"
- **THEN** every line of the order is listed individually and the totals are unchanged

#### Scenario: Reprinting from the detail

- **GIVEN** the "Detalle" view is shown
- **WHEN** staff reprint the cuenta
- **THEN** the printed cuenta is grouped

### Requirement: The detail lists lines in the order they were taken

The "Detalle" view SHALL list the order's lines sorted by the time each was added, oldest first. A line without an added time SHALL be listed after those with one, keeping its received order.

#### Scenario: Two rounds of the same plate

- **GIVEN** a line of 1 Carnada added at 19:42 and another added at 20:20
- **WHEN** the "Detalle" view is shown
- **THEN** it lists two Carnada lines, the 19:42 one first

#### Scenario: A line with no added time

- **GIVEN** a line whose added time is missing
- **WHEN** the "Detalle" view is shown
- **THEN** that line is listed last

### Requirement: An order's lines are returned oldest first

Reading a single order with its lines, open (`GET /api/orders/:id`) or closed (`GET /api/orders/closed/:id`), SHALL return its lines sorted by the time each was added, oldest first. Lines added at the same instant SHALL be ordered by line id ascending.

#### Scenario: Lines stored out of order

- **GIVEN** a closed order whose lines were added at 20:20, 19:42 and 20:05
- **WHEN** the closed order is read
- **THEN** its lines come back as 19:42, 20:05, 20:20

#### Scenario: Open order

- **GIVEN** an open order whose lines were added at 20:20 and 19:42
- **WHEN** the order is read
- **THEN** the 19:42 line comes first

#### Scenario: Same added time

- **GIVEN** two lines of one order added at the same instant
- **WHEN** the order is read
- **THEN** the line with the smaller id comes first

### Requirement: Each detail line explains itself

Each line in the "Detalle" view SHALL show the time it was added (hours and minutes, restaurant time zone), the name of who added it, its quantity, its product name, its note when it has one, and each plate choice as "slot: choice". Missing time or name SHALL be left out rather than shown as a placeholder.

#### Scenario: A plate with a choice and a note

- **GIVEN** a line of 1 Carnada added by Pedro at 20:20, with the choice Acompañante: Papas and the note "sin cebolla"
- **WHEN** the "Detalle" view is shown
- **THEN** the line shows 08:20 p. m., Pedro, 1, Carnada, "sin cebolla" and "Acompañante: Papas"

#### Scenario: A line with no creator name

- **GIVEN** a line whose creator name is empty
- **WHEN** the "Detalle" view is shown
- **THEN** the line shows its time and product without a name
