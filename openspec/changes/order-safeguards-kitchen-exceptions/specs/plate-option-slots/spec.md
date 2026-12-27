# Spec Delta

## ADDED Requirements

### Requirement: A line's choices say which ones are exceptions

Every read, kitchen event and replicated order that carries a line's resolved choices SHALL mark as an exception each choice that was not its slot's default when the line was taken or last changed. A default SHALL carry no mark. The server SHALL decide the mark; a client SHALL NOT be able to send it. Changing a slot's default afterwards SHALL NOT change the mark of existing lines. A choice recorded or replicated without a mark SHALL read as not an exception.

#### Scenario: One swapped side

- **WHEN** a tilapia line is created with "Papas" in place of the default "Canastas"
- **THEN** the kitchen feed marks Papas as an exception and leaves Arroz blanco and Ensalada unmarked

#### Scenario: The default sent explicitly

- **WHEN** a tilapia line is created sending "Canastas", the slot's default
- **THEN** no choice of the line is marked as an exception

#### Scenario: Going back to the default

- **GIVEN** a line taken with "Patacón", marked as an exception
- **WHEN** the order is updated with "Canastas" on that line
- **THEN** no choice of the line is marked as an exception

#### Scenario: The menu's default changes later

- **GIVEN** a line taken with "Papas", marked as an exception
- **WHEN** an admin makes "Papas" the slot's default
- **THEN** reading that line still marks Papas as an exception

#### Scenario: Replicated to the cloud

- **WHEN** the box sends the cloud an order whose line has "Papas" marked as an exception
- **THEN** the cloud reads that choice as an exception

#### Scenario: A box that predates the mark

- **WHEN** a box that predates this change sends an order with choices and no marks
- **THEN** the order is accepted and its choices read as not exceptions

#### Scenario: A client tries to set the mark

- **WHEN** an order request sends a line's choices as objects carrying their own exception mark
- **THEN** the request fails with `400 Bad Request` and no order is created
