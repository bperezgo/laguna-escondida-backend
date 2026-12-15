# bill-printing Specification

## Purpose

Defines what the printed bill (the "cuenta") shows the customer, so that the edge thermal printer and the browser print produce the same informative, grouped list of charges.

## Requirements

### Requirement: The cuenta groups lines of the same product

The printed cuenta SHALL show one row per product, whatever the number of order lines for it. A row's quantity SHALL be the sum of those lines' quantities and its total SHALL be the unit price times that sum. Rows SHALL appear in the order each product first appears in the order. The edge thermal ticket and the browser print SHALL group the same way.

#### Scenario: The same plate ordered twice

- **GIVEN** an order with a line of 1 Carnada and a later line of 1 Carnada at 32.000 each
- **WHEN** its cuenta is printed on the edge printer
- **THEN** the ticket has a single Carnada row with quantity 2 and total 64.000

#### Scenario: Different products keep first-appearance order

- **GIVEN** lines Cerveza ×2, Limonada ×1, Cerveza ×1, in that order
- **WHEN** the cuenta is printed
- **THEN** it shows Cerveza ×3 first and Limonada ×1 second

#### Scenario: Totals are unchanged by grouping

- **WHEN** an order's cuenta is printed with grouped rows
- **THEN** its subtotal, IVA, ICO and total equal those computed from the individual lines

### Requirement: The cuenta does not print line details

The printed cuenta SHALL NOT print a line's notes or its plate choices.

#### Scenario: A line with a note

- **GIVEN** a line of Cerveza with the note "sin hielo"
- **WHEN** the cuenta is printed on the edge printer
- **THEN** the ticket does not contain "sin hielo"
