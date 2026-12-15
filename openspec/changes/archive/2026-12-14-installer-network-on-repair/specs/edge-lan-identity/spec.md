## ADDED Requirements

### Requirement: The box's shortcut opens the address the restaurant uses

The "Kuenta" shortcut on the box SHALL open the POS at `https://<name>` when the box has a local name and the PC resolves that name to the box's IP, and at `https://<ip>` otherwise. It SHALL be rebuilt whenever the box's IP or name changes through the installer or the IP-change tool.

#### Scenario: Name resolves

- **GIVEN** a box with IP `192.168.10.10` and name `pos.kuenta.lan`, and the gateway resolves `pos.kuenta.lan` to `192.168.10.10`
- **WHEN** the installer finishes
- **THEN** the shortcut opens `https://pos.kuenta.lan`

#### Scenario: Name doesn't resolve yet

- **GIVEN** a box with name `pos.kuenta.lan` that the PC can't resolve
- **WHEN** the installer finishes
- **THEN** the shortcut opens `https://<the box's IP>`

#### Scenario: Box without a name

- **WHEN** the box has no local name
- **THEN** the shortcut opens `https://<the box's IP>`
