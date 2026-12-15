## MODIFIED Requirements

### Requirement: The owner can set the box's network before enrolling

The welcome screen SHALL offer an unticked option to set the network manually, on a fresh install and on a repair. Only when it is ticked SHALL a network screen follow, showing the box's IP (a choice among the IPv4 addresses the PC holds), the allowed network (editable) and the local name (editable), each with a short explanation. A fresh install SHALL prefill the detected IP, its network and `pos.kuenta.lan`; a repair SHALL prefill the box's current values. Invalid values SHALL keep the owner on that screen with a message.

#### Scenario: Advanced option not ticked

- **WHEN** the owner leaves the option unticked and continues
- **THEN** the wizard goes from the welcome screen to sign-in without showing the network screen
- **AND** the box is configured with the detected IP, its network and the name `pos.kuenta.lan`

#### Scenario: Owner picks another address

- **GIVEN** the PC holds `192.168.1.50` on Ethernet and `10.0.0.7` on Wi-Fi, and the default route is on Wi-Fi
- **WHEN** the owner ticks the option, picks `192.168.1.50` and continues
- **THEN** the allowed network shown is `192.168.1.0/24`
- **AND** the box serves on `192.168.1.50` and accepts connections from `192.168.1.0/24`

#### Scenario: Only addresses the PC holds can be chosen

- **WHEN** the network screen is shown
- **THEN** the IP choice lists only IPv4 addresses the PC holds, excluding `127.0.0.0/8` and `169.254.0.0/16`, and does not accept typed text

#### Scenario: Network that does not contain the IP

- **WHEN** the owner chooses `192.168.1.50` and types the network `192.168.2.0/24`
- **THEN** the wizard stays on the network screen and says the IP is not inside the network
- **AND** the installation code has not been sent to the cloud

#### Scenario: Network outside the private ranges

- **WHEN** the owner types the network `0.0.0.0/0`
- **THEN** the wizard stays on the network screen and says the network must be a private network of at most 65,536 addresses

#### Scenario: Invalid name

- **WHEN** the owner types the name `pos kuenta` or `-pos.lan`
- **THEN** the wizard stays on the network screen and says the name is not valid

#### Scenario: Name left blank

- **WHEN** the owner clears the name and continues
- **THEN** the box serves on its IP only, and the final screen shows only `https://<ip>` and no gateway record

#### Scenario: Repair without the option keeps the network

- **WHEN** the installer runs on a PC that already holds a box's configuration and the owner leaves the option unticked
- **THEN** the network screen is not shown, and the box's IP, network and name do not change

#### Scenario: Repair shows the current network

- **GIVEN** a box configured with `192.168.10.10`, `192.168.10.0/24` and `pos.laguna.lan`, on a PC that holds `192.168.10.10`
- **WHEN** the owner runs the installer, ticks the option and continues
- **THEN** the network screen shows `192.168.10.10`, `192.168.10.0/24` and `pos.laguna.lan`

#### Scenario: The screen explains each field

- **WHEN** the network screen is shown
- **THEN** the IP, the allowed network and the name each have a line saying what it means for the POS, the servers' phones and the kitchen

## ADDED Requirements

### Requirement: A repair applies a changed network

When the owner changes the box's IP, allowed network or local name on a repair, or a silent repair sets `KUENTA_SETUP_LAN_IP`, `KUENTA_SETUP_LAN_CIDR` or `KUENTA_SETUP_LAN_HOST`, the repair SHALL check the new values the same way a fresh install does, write them to the box's configuration, and finish with the box serving on them. The box's data and enrollment SHALL NOT change.

#### Scenario: Owner renames the box on a repair

- **GIVEN** a box serving `pos.laguna.lan` on `192.168.10.10`
- **WHEN** the owner runs a repair, ticks the option, changes the name to `pos.kuenta.lan` and finishes
- **THEN** the box serves `https://pos.kuenta.lan` and `https://192.168.10.10` with certificates for each, and its orders are still there

#### Scenario: Silent repair with a new name

- **WHEN** a silent repair runs with `KUENTA_SETUP_LAN_HOST=caja.kuenta.lan`
- **THEN** the box's configuration names `caja.kuenta.lan`, and the box serves it

#### Scenario: A repair can't widen the network beyond the rule

- **WHEN** a silent repair runs with `KUENTA_SETUP_LAN_CIDR=0.0.0.0/0`
- **THEN** the repair ends non-zero before changing anything, and the firewall rule still allows only the box's previous network
