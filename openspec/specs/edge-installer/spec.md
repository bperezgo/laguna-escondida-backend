# edge-installer Specification

## Purpose
Lets a restaurant owner put the edge box on their own Windows PC by running one file and signing in, with no terminal, no file editing and no help from the operator.

## Requirements

### Requirement: One file installs the whole appliance

The installer SHALL be a single executable, `KuentaSetup-<version>.exe`, that installs every part of the appliance (database, edge node, POS web app, LAN proxy, their Windows services and the updater task) on a 64-bit Windows 10 or Windows 11 PC. The owner SHALL need only to run it, approve the Windows elevation prompt, and sign in. Its screens and messages SHALL be in Spanish. It SHALL install to `C:\laguna-edge` and SHALL NOT ask for a folder. It SHALL NOT require the owner to open a terminal or edit a file.

#### Scenario: Fresh PC

- **WHEN** an admin of an organization with no box runs the installer on a supported PC and signs in
- **THEN** the wizard finishes without the owner typing anything but their email and password
- **AND** every appliance service is running and the POS answers on the PC

#### Scenario: Installed version

- **WHEN** `KuentaSetup-v1.4.0.exe` finishes
- **THEN** the box reports version `v1.4.0` for the edge node and the POS web app

### Requirement: The installer checks the PC before changing it

Before writing anything outside its own temporary files, the installer SHALL check that: Windows is 64-bit Windows 10 or 11; it is running elevated; at least 3 GB are free on drive `C:`; none of the ports 80, 443, 3000, 5432 and 8080 is held by a program that is not part of an existing appliance install; and the cloud answers. When a check fails it SHALL stop, change nothing, and show one message that names the failed check in plain Spanish. For a busy port the message SHALL name the port and the program holding it.

#### Scenario: Port in use

- **WHEN** another program is listening on port 5432 and the owner runs the installer
- **THEN** the wizard stops before installing, naming port 5432 and that program
- **AND** `C:\laguna-edge` does not exist afterwards

#### Scenario: No connection to the cloud

- **WHEN** the PC cannot reach the cloud
- **THEN** the wizard stops before asking for credentials and says there is no connection

#### Scenario: Unsupported Windows

- **WHEN** the installer runs on 32-bit Windows or on a version older than Windows 10
- **THEN** it stops with a message saying which Windows is required

### Requirement: The owner signs in and the box is enrolled

The installer SHALL ask for the owner's cloud email and password, sign in to the cloud with them, and enroll the box under the name of the PC. It SHALL tell apart, each with its own message: wrong email or password; a user who is not an admin of their organization; and a connection failure. After any of them the owner SHALL be able to try again without restarting the wizard. The password SHALL be held only in memory: it SHALL NOT be written to any file or log, and SHALL NOT appear in the arguments of any process. The user token SHALL be discarded when enrollment ends.

#### Scenario: Wrong password

- **WHEN** the owner types a wrong password
- **THEN** the wizard says the email or password is wrong and stays on the sign-in screen
- **AND** nothing is installed

#### Scenario: Not an admin

- **WHEN** a manager signs in
- **THEN** the wizard says only an administrator of the restaurant can install the box

#### Scenario: Password leaves no trace

- **WHEN** an install finishes
- **THEN** no file under `C:\laguna-edge` or the installer's log contains the password or the user token

### Requirement: Replacing an existing box needs the owner's confirmation

When the cloud answers that the organization already has an active box, the installer SHALL show that box's name and when it last synced (or that it never has), SHALL warn that anything that box has not synced will be lost, and SHALL enroll with replacement only after the owner confirms. Declining SHALL end the wizard with nothing installed and the existing box untouched.

#### Scenario: Owner confirms

- **WHEN** the organization has an active box "Caja principal" last seen yesterday, and the owner confirms the replacement
- **THEN** the new PC is enrolled and the wizard continues

#### Scenario: Owner declines

- **WHEN** the owner declines the replacement
- **THEN** the wizard ends, nothing is installed, and "Caja principal" keeps syncing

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

### Requirement: An install downloads nothing from third parties

The installer SHALL contain the database server, the LAN proxy, the JavaScript runtime, the telemetry sidecar and the service wrapper at the versions pinned for that release, together with the edge node and POS web app of that release. During an install the PC SHALL contact only the cloud. Each third-party component SHALL have been checked against a pinned sha256 when the installer was built, and a mismatch SHALL fail the build. The installer SHALL include the licence text of every third-party component it carries.

#### Scenario: Third-party sites unreachable

- **WHEN** the PC can reach the cloud but not GitHub, nodejs.org or the database vendor's site
- **THEN** the install completes

#### Scenario: Tampered component at build time

- **WHEN** the installer is built and a downloaded third-party archive does not match its pinned sha256
- **THEN** the build fails and no installer is produced

### Requirement: The wizard finishes when the box is usable

After registering the services the installer SHALL wait until the box serves the POS and has completed a sync with the cloud, so that the restaurant's users can sign in on the box. It SHALL show progress while it waits. When the box serves but has not synced within 5 minutes, the wizard SHALL finish with a warning that sign-in will work once the box reaches the cloud; it SHALL NOT report the install as failed. On finishing, it SHALL show the organization's name and offer to open the POS.

#### Scenario: Synced before finishing

- **WHEN** the wizard shows its final screen without a warning
- **THEN** a user of the organization can sign in on the box

#### Scenario: Cloud drops during the wait

- **WHEN** the box is serving but the cloud becomes unreachable right after enrollment
- **THEN** after 5 minutes the wizard finishes with the warning, and the box syncs by itself when the connection returns

### Requirement: The POS opens from a Kuenta shortcut

The installer SHALL create a shortcut named "Kuenta" on the desktop and in the Start menu, with the product's icon, that opens the box's POS in a window of its own, without a browser address bar or tabs. On a PC where Microsoft Edge is not available the shortcut SHALL open the POS in the default browser. The POS window SHALL show the product's name and icon as its title and taskbar icon.

#### Scenario: Opening the POS

- **WHEN** the owner double-clicks "Kuenta" on the desktop
- **THEN** the POS sign-in appears in its own window with no address bar

### Requirement: Running the installer on an existing box repairs it

When the PC already holds a box's configuration, the installer SHALL offer only a repair: it SHALL NOT ask for credentials, SHALL NOT enroll, and SHALL NOT change the box's identity, database or configuration; it SHALL register the services and the updater task again, restore the programs of the installer's version when they are older, and recreate the shortcut. When the PC holds a box's database but no configuration, the installer SHALL stop, change nothing, and tell the owner to contact support. The installer SHALL never delete or reinitialize an existing database.

#### Scenario: Repair keeps everything

- **WHEN** the installer runs on a working box and the owner chooses repair
- **THEN** the box has the same node id, the same data and the same sessions as before, and its services are running

#### Scenario: Install interrupted after enrollment

- **WHEN** a first install was interrupted after the configuration was written, and the owner runs the installer again
- **THEN** the install completes as a repair, without enrolling a second time

#### Scenario: Database without configuration

- **WHEN** `C:\laguna-edge` holds a database but no box configuration
- **THEN** the wizard stops and the database is untouched

#### Scenario: Older installer on a newer box

- **WHEN** `KuentaSetup-v1.4.0.exe` runs on a box the updater has already taken to `v1.5.0`
- **THEN** the box stays on `v1.5.0`

### Requirement: Uninstalling keeps the restaurant's data

Removing "Kuenta" from Windows SHALL stop and remove the appliance's services, its updater task, its firewall rule, its programs and its shortcuts. Unless the owner chooses to remove the box's data, it SHALL keep the database, the box's configuration, the backups and the LAN certificate data, and running the installer afterwards SHALL repair the box with its data intact. It SHALL NOT change the box's enrollment in the cloud.

#### Scenario: Uninstall then reinstall

- **WHEN** the owner uninstalls Kuenta, keeps the data, and later runs the installer again
- **THEN** the orders and users that were on the box are still there, and no new enrollment happens

#### Scenario: Keeping the data is the default

- **WHEN** the owner uninstalls Kuenta and accepts the question's default answer
- **THEN** the box's database and configuration are still on the PC

### Requirement: The installer can run unattended

The installer SHALL support a silent mode for automated tests and assisted installs, taking the email and password from environment variables, an explicit choice for replacement, and an optional cloud address that overrides the built-in one. In silent mode every failure SHALL end the process with a non-zero exit code and a line in the installer log naming the cause, and SHALL never wait for input.

#### Scenario: Silent install succeeds

- **WHEN** the installer runs silently with valid credentials against a cloud that enrolls it
- **THEN** it exits with code 0 and the box is serving

#### Scenario: Silent install needs a decision it was not given

- **WHEN** the installer runs silently, the organization already has a box, and replacement was not requested
- **THEN** it exits non-zero, logs that a box is already enrolled, and installs nothing

### Requirement: Each edge release publishes its installer

Every `edge/v*` release SHALL carry `KuentaSetup-<version>.exe` and its `.sha256`, built from the same commit and the same edge node and POS artifacts as the rest of that release, and `manifest.json` SHALL list it with its version, download address and sha256. The installer SHALL have the cloud's public address built in at release time. When a code-signing certificate is configured for the release, the installer and its uninstaller SHALL be signed and the release SHALL fail if signing fails; when none is configured, the installer SHALL be published unsigned and the release notes SHALL say so. A release whose installer fails to build or fails its install test SHALL NOT be published.

#### Scenario: Release assets

- **WHEN** `edge/v1.4.0` is released
- **THEN** the release has `KuentaSetup-v1.4.0.exe` and `KuentaSetup-v1.4.0.exe.sha256`
- **AND** `manifest.json` names the installer with the same sha256

#### Scenario: Installer matches the release

- **WHEN** `KuentaSetup-v1.4.0.exe` is installed
- **THEN** the edge node and POS it installs are byte-identical to the `edge-node` and `next` archives of `edge/v1.4.0`

#### Scenario: No certificate configured

- **WHEN** a release runs without a signing certificate
- **THEN** the installer is published unsigned and the release notes state it

#### Scenario: Installer test fails

- **WHEN** the built installer fails its silent install test
- **THEN** no `edge/v*` release is published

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

### Requirement: A silent install takes the box's network

In silent mode the installer SHALL take the box's IP, allowed network and local name from the optional environment variables `KUENTA_SETUP_LAN_IP`, `KUENTA_SETUP_LAN_CIDR` and `KUENTA_SETUP_LAN_HOST` (`none` for no name). Each one left unset SHALL get its default. The values SHALL pass the same checks as on the network screen before the code is sent, and a failure SHALL end the install non-zero with the cause in the log.

#### Scenario: Silent install with a name

- **WHEN** the installer runs silently with `KUENTA_SETUP_LAN_HOST=caja.kuenta.lan` and the IP and network unset
- **THEN** the box serves on the detected IP and on `caja.kuenta.lan`

#### Scenario: Silent install with an IP the PC does not hold

- **WHEN** the installer runs silently with `KUENTA_SETUP_LAN_IP=192.168.77.77` on a PC that does not hold it
- **THEN** it exits non-zero, logs that the PC does not hold `192.168.77.77`, the cloud receives no enrollment call, and nothing is installed

### Requirement: The final screen names the box's addresses

When an install or repair finishes without failing, the final screen SHALL show the addresses devices use to open the POS (`https://<name>` and `https://<ip>`, or only `https://<ip>` for a box without a name). It SHALL also name what the gateway must hold: the DNS record `<name> -> <ip>` when the box has a name, and a fixed IP for the PC.

#### Scenario: Final screen names the gateway record

- **WHEN** a fresh install on `192.168.1.50` with name `pos.kuenta.lan` finishes
- **THEN** the final screen shows `https://pos.kuenta.lan`, `https://192.168.1.50` and the record `pos.kuenta.lan -> 192.168.1.50`

### Requirement: The wizard shows that it is working while it waits

When the owner presses Next on a wizard screen that then waits on a check of the PC, a check of the network, or a call to the cloud, the wizard SHALL show a working screen, with a moving bar and a message naming what it is doing, until the wait ends. It SHALL then continue to the next screen, or return to the screen the owner was on with the same message it shows today. A silent install SHALL show no working screen.

#### Scenario: Waiting for the cloud after the code

- **WHEN** the owner types the code and presses Next on the sign-in screen
- **THEN** a working screen reading `Conectando con Kuenta…` is shown until the cloud answers
- **AND** then the wizard continues to the installation

#### Scenario: Checking the PC from the welcome screen

- **WHEN** the owner presses Next on the welcome screen
- **THEN** a working screen reading `Revisando el equipo…`, then `Revisando la red…`, is shown until the checks end

#### Scenario: A failed check returns to the same screen

- **WHEN** the code is not valid and the cloud refuses it
- **THEN** the working screen closes, the sign-in screen is shown again, and the same error message as today is shown

#### Scenario: Replacing a box still asks first

- **WHEN** the organization already has a box
- **THEN** the working screen closes before the replace question is shown
- **AND** after the owner answers yes, the working screen is shown again for the second call

#### Scenario: Silent install is unchanged

- **WHEN** the installer runs with `/VERYSILENT`
- **THEN** no working screen is shown, and the install behaves as before

### Requirement: A press during a wait does nothing

While the working screen is shown, the wizard's Next, Back and Cancel buttons SHALL NOT act, so a second press SHALL NOT start a second check or a second enrollment.

#### Scenario: A second press during the wait does nothing

- **GIVEN** the working screen is shown after the owner pressed Next on the sign-in screen
- **WHEN** the owner presses Next, Enter, or anywhere on the window again before the cloud answers
- **THEN** the cloud receives exactly one enrollment call for that press
- **AND** the wizard shows the same next screen as with a single press

### Requirement: The uninstall asks before removing the box's data

Before it removes anything, the uninstall SHALL ask the owner whether to also remove the box's data, warning that what the box has not synced to the cloud is lost. Keeping the data SHALL be the default answer. A silent uninstall SHALL keep the data unless it is started with `/PURGE`.

#### Scenario: Silent uninstall keeps the data

- **WHEN** the uninstaller runs with `/VERYSILENT /SUPPRESSMSGBOXES` and without `/PURGE`
- **THEN** the box's database and configuration are still on the PC

#### Scenario: Silent uninstall with /PURGE

- **WHEN** the uninstaller runs with `/VERYSILENT /SUPPRESSMSGBOXES /PURGE`
- **THEN** everything is removed as when the owner answers yes

### Requirement: Removing the box's data leaves a clean PC

When the owner chooses to remove the data, the uninstall SHALL also remove the install folder, the box's own root certificate from the PC's trusted certificates and the machine settings the appliance created, so the next install is a fresh one. It SHALL NOT remove any other trusted certificate.

#### Scenario: Owner removes everything

- **WHEN** the owner uninstalls Kuenta and answers yes to removing the data
- **THEN** the install folder no longer exists, the box's root certificate is no longer trusted on the PC, and none of the appliance's services, task, firewall rule, shortcuts or machine settings remain
- **AND** Kuenta no longer appears in the PC's installed apps

#### Scenario: Reinstall after removing everything

- **GIVEN** the owner removed everything on uninstall
- **WHEN** the owner runs the installer again with a valid code for an organization that still has this box enrolled
- **THEN** the installer runs as a fresh install, asks whether to replace the existing box, and on yes enrolls a new box

#### Scenario: Other trusted certificates are untouched

- **GIVEN** the PC trusts another root certificate whose name also contains `Caddy Local Authority`
- **WHEN** the owner uninstalls Kuenta and removes everything
- **THEN** that other certificate is still trusted

### Requirement: The uninstall's last screen says what it did

The uninstall's last screen SHALL say whether the box's data was kept, removed, or could not be removed completely.

#### Scenario: Last screen after keeping the data

- **WHEN** the owner uninstalls Kuenta and keeps the data
- **THEN** the last screen says the data was kept in `C:\kuentapos`

#### Scenario: Last screen after removing everything

- **WHEN** the owner uninstalls Kuenta, removes everything, and every file could be deleted
- **THEN** the last screen says the data was removed and the next install starts from scratch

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
