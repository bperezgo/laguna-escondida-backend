## MODIFIED Requirements

### Requirement: The installer writes the box's configuration

The installer SHALL write the box's configuration itself: the network and local name confirmed on the network screen, or the detected network and `pos.kuenta.lan`; the identity exactly as enrollment returned it; a database password of at least 128 random bits generated on the PC; and the printer chosen on the printer screen, or none. With no printer, ticket printing SHALL be off and the POS prints through the browser. No file SHALL keep a placeholder, and the files with secrets SHALL be readable only by Administrators and the system account.

#### Scenario: Printing is off

- **WHEN** a box installed with no printer chosen receives `POST /api/device/print` from a signed-in manager
- **THEN** the response is `404 Not Found` and no ticket file is written on the PC

#### Scenario: Values come from enrollment

- **WHEN** enrollment returns node id N, a node key and `cloud_sync_url` `https://api.example.com`
- **THEN** the box runs as node N and syncs against `https://api.example.com`

#### Scenario: Detected network

- **WHEN** the PC holds `192.168.1.40` with mask `255.255.255.0` on its internet-facing network and the owner did not open the network screen
- **THEN** the box serves the LAN on `192.168.1.40` and on `pos.kuenta.lan`, and accepts connections from `192.168.1.0/24`

#### Scenario: Confirmed network

- **WHEN** the owner confirmed IP `192.168.1.50`, network `192.168.1.0/24` and name `caja.kuenta.lan` on the network screen
- **THEN** the box serves the LAN on `192.168.1.50` and on `caja.kuenta.lan`, and accepts connections from `192.168.1.0/24`

#### Scenario: Secrets are not world-readable

- **WHEN** a standard (non-administrator) Windows user tries to read the box's configuration files
- **THEN** access is denied

## ADDED Requirements

### Requirement: The owner chooses the ticket printer during install

On a fresh install and on a repair, the wizard SHALL show a printer screen offering no printer (printing through the browser, preselected on a fresh install) or one of the printers installed for the whole PC, and a paper width of 80 mm (default) or 58 mm. Printers that don't print on paper (PDF, XPS, fax, OneNote) or exist only for one Windows user SHALL NOT be offered.

#### Scenario: Only paper printers installed for the PC are offered

- **GIVEN** the PC has `POS-80` on USB, `Microsoft Print to PDF`, and a user's network connection `\\oficina\laser`
- **WHEN** the printer screen is shown
- **THEN** it offers "Ninguna" and `POS-80` only

### Requirement: The owner can test the printer before finishing

A test button on the printer screen SHALL print a test ticket on the chosen printer at the chosen width, then ask the owner whether it came out complete. Testing SHALL be optional.

#### Scenario: Owner picks the USB printer and tests it

- **GIVEN** the PC has a USB receipt printer installed in Windows as `POS-80`
- **WHEN** the owner picks `POS-80`, 80 mm, and presses the test button
- **THEN** `POS-80` prints a ticket reading `Prueba de impresión`, with a line of 48 characters
- **AND** the wizard asks whether the ticket came out complete

#### Scenario: The POS prints to the chosen printer

- **WHEN** the owner finished the install with `POS-80` chosen
- **THEN** a cuenta printed from the POS comes out on `POS-80`, not in a browser print window

#### Scenario: No printer keeps browser printing

- **WHEN** the owner leaves "Ninguna" selected
- **THEN** the POS prints through the browser, as before

#### Scenario: A failed test says what to check

- **WHEN** the test ticket can't be sent to the printer, or the owner answers that it didn't come out complete
- **THEN** the wizard stays on the printer screen and tells the owner to check that the printer is on, has paper and is connected, and to try 58 mm if the line was cut

#### Scenario: Repair keeps or changes the printer

- **GIVEN** a box configured with `POS-80` at 80 mm
- **WHEN** the installer runs as a repair
- **THEN** the printer screen shows `POS-80` and 80 mm
- **AND** leaving them unchanged keeps the configuration as it was, while picking another printer applies it in that repair

#### Scenario: Silent install with a printer

- **WHEN** the installer runs silently with `KUENTA_SETUP_PRINTER=POS-80` and `KUENTA_SETUP_PRINTER_WIDTH=58`
- **THEN** the box prints to `POS-80` at 58 mm

#### Scenario: Silent install with a printer that isn't installed

- **WHEN** the installer runs silently with `KUENTA_SETUP_PRINTER` naming a printer the PC doesn't have
- **THEN** the install ends non-zero and the log names the printer

### Requirement: The printer can be changed on an installed box

An administrator SHALL be able to change, remove or test the box's printer after install with one script, which applies the change to the running box without a reinstall.

#### Scenario: Changing the printer after install

- **WHEN** an administrator runs the printer script with another installed printer and asks it to apply
- **THEN** the POS prints to that printer from then on, and the box's data is unchanged
