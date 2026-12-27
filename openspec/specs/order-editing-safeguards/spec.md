# order-editing-safeguards Specification

## Purpose

Keeps staff from losing unsaved order changes, or from paying or removing an order by accident, by asking for a deliberate confirmation first.

## Requirements

### Requirement: Leaving an order with unsaved changes asks first

When an order being edited has unsaved changes, clicking outside the editor, pressing Esc or using its close button SHALL show a warning in Spanish instead of closing. The warning SHALL offer to keep editing, which keeps every change, and to leave without saving, which discards them. Without unsaved changes the editor SHALL close at once. Changes are any difference from the last saved identifier, description, lines, quantities, notes or plate choices.

#### Scenario: Clicking outside with a new line

- **GIVEN** an open order to which a beer was added without saving
- **WHEN** the staff member clicks outside the editor
- **THEN** the editor stays open and a warning reads "Tienes cambios sin guardar. ¿Seguro que quieres salir?"

#### Scenario: Keeping the changes

- **GIVEN** the unsaved-changes warning is shown
- **WHEN** the staff member picks "Seguir editando", clicks outside the warning or presses Esc
- **THEN** only the warning closes and the added beer is still in the editor

#### Scenario: Discarding the changes

- **GIVEN** the unsaved-changes warning is shown
- **WHEN** the staff member picks "Salir sin guardar"
- **THEN** the editor closes and the saved order is unchanged

#### Scenario: Nothing changed

- **WHEN** the staff member opens an order and clicks outside without changing it
- **THEN** the editor closes with no warning

#### Scenario: Changes already saved

- **GIVEN** a line was added and the order was saved
- **WHEN** the staff member clicks outside the editor
- **THEN** the editor closes with no warning

#### Scenario: A change that was undone

- **GIVEN** a line's quantity was changed from 1 to 2 and back to 1
- **WHEN** the staff member clicks outside the editor
- **THEN** the editor closes with no warning

### Requirement: Paying from the editor warns about unsaved changes

Starting a payment from the order editor with unsaved changes SHALL first show a warning in Spanish saying those changes will not be charged. The payment SHALL open only if the staff member confirms. Removing the order from the editor SHALL NOT show an unsaved-changes warning.

#### Scenario: Paying with an unsaved line

- **GIVEN** an open order to which two beers were added without saving
- **WHEN** the staff member taps "Pagar Cuenta"
- **THEN** a warning says the changes will not be charged and the payment does not open

#### Scenario: Paying without changes

- **WHEN** the staff member taps "Pagar Cuenta" on an order with no unsaved changes
- **THEN** the payment opens with no warning

#### Scenario: Removing with unsaved changes

- **GIVEN** an open order with unsaved changes
- **WHEN** a manager taps "Eliminar"
- **THEN** the removal confirmation opens with no unsaved-changes warning

### Requirement: Paying from the editor uses the saved order

A payment started from the order editor SHALL show the lines and total of the order as last saved, and SHALL compute the cash change from that total. If the saved order cannot be loaded, the payment SHALL NOT open and an error SHALL be shown.

#### Scenario: Paying right after adding a product

- **GIVEN** an order of $30.000 opened in the editor, to which a $5.000 beer was added and saved
- **WHEN** the staff member taps "Pagar Cuenta" in the same editor
- **THEN** the payment shows a total of $35.000, and $40.000 in cash gives $5.000 of change

#### Scenario: Paying without the unsaved changes

- **GIVEN** an order of $30.000 with a $5.000 beer added and not saved
- **WHEN** the staff member confirms "Pagar sin guardar"
- **THEN** the payment shows a total of $30.000

#### Scenario: The saved order cannot be loaded

- **WHEN** the staff member taps "Pagar Cuenta" and loading the order fails
- **THEN** the payment does not open and the orders page shows an error

### Requirement: Leaving a new order that was started asks first

When a new order has a line, a description, contact data, a delivery location or an identifier typed past its prefix, clicking outside the form, pressing Esc or using its close button SHALL show a warning in Spanish before discarding it. An untouched form SHALL close at once, and a form whose order was created SHALL close with no warning.

#### Scenario: A started order

- **GIVEN** the create-order form with one product added
- **WHEN** the staff member clicks outside the form
- **THEN** the form stays open and a warning reads "No has guardado esta orden. ¿Seguro que quieres salir?"

#### Scenario: An untouched form

- **WHEN** the staff member opens the create-order form, switches between "Para llevar" and "Domicilio" and clicks outside
- **THEN** the form closes with no warning

### Requirement: Removing an order asks for the manager PIN

Wherever order PINs are enabled, in the cloud and on the box, removing an open order SHALL ask for the manager PIN `4444`, and paying SHALL ask for the everyday PIN `1234`. Neither PIN SHALL work for the other action. A PIN SHALL NOT replace the permission to delete orders.

#### Scenario: Removing with the manager PIN

- **WHEN** a manager removes an order and enters 4444
- **THEN** the order is removed

#### Scenario: Removing with the everyday PIN

- **WHEN** someone removes an order and enters 1234
- **THEN** the PIN is refused as incorrect and the order stays open

#### Scenario: Paying keeps its PIN

- **WHEN** a payment is confirmed with 1234
- **THEN** the order is paid, and entering 4444 instead is refused as incorrect

#### Scenario: A server without permission

- **WHEN** a user whose only role is server sends the request to delete an order, whatever PIN they know
- **THEN** the request fails with `403 Forbidden` and the order stays open
