## Why

Every box is installed with ticket printing off (`PRINTER_TRANSPORT=none`), so the POS always prints through the browser's print window, even when a USB receipt printer is plugged in. edge-node can already print straight to a Windows printer (`PRINTER_TRANSPORT=windows`), but the owner has to find the printer's exact name and edit `env\edge-node.env` by hand. The owner hit this on the first `edge/v1.3.1` reinstall.

## What Changes

- The wizard gets a **printer screen**, always shown, on fresh installs and on repairs. It has:
  - the printer: "Ninguna — imprimir desde el navegador" (preselected), or one of the printers installed on this PC
  - the paper width: 80 mm (default) or 58 mm
  - an **"Imprimir prueba"** button, which prints a short test ticket on the chosen printer and then asks whether it came out complete
- The chosen printer is written to the box's configuration, so the POS prints straight to it. On a repair, the screen is prefilled with the current printer, and a change is applied by that repair.
- A silent install takes the printer from `KUENTA_SETUP_PRINTER` (its Windows name) and `KUENTA_SETUP_PRINTER_WIDTH` (`80` or `58`). Unset means no printer, as today.
- A new tool, `scripts\set-printer.ps1`, changes the printer on an installed box, applies it, and can print the test ticket.
- The finish screen names the printer, or says printing is through the browser.

## Non-goals

- Network (IP) printers. edge-node supports them (`tcp`), but this restaurant uses USB; they can be added later.
- Printing from the POS settings screen.
- Codepage and cut settings: they keep their defaults (CP850, partial cut).

## Capabilities

### New Capabilities
<!-- none -->

### Modified Capabilities
- `edge-installer`:
  - "The installer writes the box's configuration": printing is on when the owner chose a printer, and off otherwise.
  - Adds "The owner chooses and tests the ticket printer during install" and "The printer can be changed on an installed box".

## Impact

- No backend, frontend or API change. edge-node's `windows` transport and the POS's browser fallback already exist. Ships in an `edge/vX.Y.Z` release.
- CI covers it: a unit test for the printer script, and a silent install against a printer the test creates (a "Generic / Text Only" printer on a file port).
- Trust boundary: none. Every step runs as the elevated administrator who runs the installer. Printer names reach scripts hex-encoded, so no name can break the command line.
- Touches:
  - new `edge/scripts/printer-config.ps1`, `edge/scripts/set-printer.ps1`, `edge/scripts/test-printer-config.ps1`
  - `edge/installer/kuenta.iss`
  - `edge/installer/exit-codes.json` and `.inc` (new code 38)
  - `edge/installer/test/run-installer-tests.ps1`
  - `.github/workflows/edge-ci.yml` (the unit-test step)
  - `edge/env/edge-node.env.example`, `edge/README.md`, `edge/docs/DEPLOYMENT_RUNBOOK.md`
- Depends on:
  - `installer-busy-page` (#108), whose working page and busy guards this uses
  - `edge-lan-hostname` must be archived first, because both modify "The installer writes the box's configuration"
