## Why

On a repair, the installer hides the network option and keeps `box.env` as it is. So a box installed with the wrong IP, network or name can only be fixed by editing files by hand. The owner's own box kept `pos.laguna.lan` after a reinstall. The network screen also doesn't say what each value means for the restaurant: that the servers' (meseros') phones and the kitchen screen must be on that network to reach the POS. And the "Kuenta" shortcut on the box opens `http://localhost:3000`, not the address the rest of the restaurant uses.

## What Changes

- On a repair, the welcome screen offers **"Cambiar la red de la caja (avanzado)"**. When ticked, the network screen opens prefilled with the box's current IP, network and name. A change is checked as on a fresh install and applied by that repair; leaving the values as they are changes nothing. The repair's welcome text says the data is kept and the network can be reviewed.
- A silent repair applies `KUENTA_SETUP_LAN_IP`, `KUENTA_SETUP_LAN_CIDR` and `KUENTA_SETUP_LAN_HOST` when they're set. Unset means no change, as today.
- Each field on the network screen gets a short explanation of what it means for the POS, the servers' phones and the kitchen. These replace today's single hint.
- The "Kuenta" shortcut on the box opens:
  - `https://<name>` when the box has a local name and the PC resolves it to the box's IP
  - otherwise `https://<ip>`

  `set-lan-ip.ps1` rebuilds the shortcut after an IP change.

## Non-goals

- Changing the network from the POS.
- Editing more than the first local name on the screen. A hand-made list of several names keeps the rest when the first is unchanged.

## Capabilities

### New Capabilities
<!-- none -->

### Modified Capabilities
- `edge-installer`:
  - "The owner can set the box's network before enrolling": the network screen is also offered on a repair, with the current values, and explains each field.
  - Adds "A repair applies a changed network".
- `edge-lan-identity`: adds "The box's shortcut opens the address the restaurant uses".

## Impact

- No backend, frontend or API change. Ships in an `edge/vX.Y.Z` release.
- Trust boundary: the LAN exposure, as in `edge-lan-hostname`. A repair can now change the allowed network. The new writer, `set-box-network.ps1`, goes through the same `Resolve-LanIdentity` check (private, `/16` or narrower), so no repair can widen it beyond that.
- Touches:
  - `edge/installer/kuenta.iss`
  - new `edge/scripts/set-box-network.ps1`
  - `edge/scripts/create-shortcut.ps1`, `edge/scripts/set-lan-ip.ps1`
  - `edge/installer/test/run-installer-tests.ps1`
  - `edge/README.md`, `edge/docs/DEPLOYMENT_RUNBOOK.md`
- Depends on:
  - `edge-lan-hostname` archived first: this modifies its "The owner can set the box's network before enrolling", and adds to its new `edge-lan-identity` capability
  - `installer-printer-setup` merged first: both edit the welcome flow, `NextButtonClick` and `CurStepChanged`
