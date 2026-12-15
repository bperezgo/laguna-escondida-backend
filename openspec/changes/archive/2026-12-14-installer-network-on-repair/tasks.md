# Tasks

Windows PowerShell 5.1 targets. The installer test runs only on Windows CI (`edge-ci.yml`, "Installer test (silent)"). The wizard screens have no automated driver, so they're checked by hand in §5. Start from `main` after `installer-busy-page` (#108) and `installer-printer-setup` are merged; D2 to D5 cite code those two add (the welcome busy span, the printer page, `set-printer.ps1`). Archive `edge-lan-hostname` before validating this change with `--strict`.

## 1. Installer test (tests first)

- [x] 1.1 Edit `edge/installer/test/run-installer-tests.ps1` per design.md D8:
  - `Get-ShortcutUrl`
  - the shortcut assert after the fresh install
  - the steps `Repair changes the local name` and `Repair refuses a network beyond the rule` after "Re-run: repair"
  - the hosts-file restore in `finally`
  - the "box without a name" asserts in "Fresh install after removing everything"
  - the `Cases:` line

  Verify: the script parses (`[System.Management.Automation.Language.Parser]::ParseFile` gives 0 errors). On edge-ci, the shortcut assert and both new steps fail until §2 and §3 land.

## 2. Scripts

- [x] 2.1 Create `edge/scripts/set-box-network.ps1` per design.md D5. Verify: it parses. Its behaviour is verified by the §1 steps on edge-ci.
- [x] 2.2 Edit `edge/scripts/create-shortcut.ps1` and `edge/scripts/set-lan-ip.ps1` per design.md D7. Verify: both parse, and `grep -n "localhost:3000" edge/scripts/create-shortcut.ps1` shows it only as the no-`box.env` fallback.

## 3. Wizard

- [x] 3.1 Edit `edge/installer/kuenta.iss` per design.md D1 and D6:
  - `WizardSizePercent=120`
  - the repair caption set before `NetworkBox` is placed
  - `NetworkBox` visible in both modes, with its two captions
  - the three field hints in `CreateNetworkPage`
  - `ShouldSkipPage`

  Verify: `Test-HiddenLaunches` and `Test-BusyGuards` report no problems on the file.
- [x] 3.2 Edit `edge/installer/kuenta.iss` per design.md D2 to D5:
  - the globals and `ReadBoxEnv`
  - the repair prefill in the welcome span
  - `NetChanged`/`HostToWrite` on the network page
  - the backing-out rule and the silent repair check in `PrepareToInstall`, before services stop, failing when `box.env` lacks a value
  - the `set-box-network.ps1` call in `CurStepChanged`

  Every `Exec` keeps `SW_HIDE`. Verify: the 3.1 checks still pass, and edge-ci "Installer test (silent)" passes, including every §1 step.

## 4. Docs

- [x] 4.1 Update `edge/README.md` and `edge/docs/DEPLOYMENT_RUNBOOK.md` per design.md §4. Verify: `grep -n "set-box-network" edge/README.md` and `grep -n "KUENTA_SETUP_LAN" edge/docs/DEPLOYMENT_RUNBOOK.md` both print a line.

## 5. Check by hand

- [ ] 5.1 On the restaurant's box (installed with `pos.laguna.lan`, or any name), run the new release:
  - **Welcome:** the repair welcome text mentions the printer and the network, and the box reads "Cambiar la red de la caja (avanzado)".
  - **Prefilled:** ticking it shows the box's current IP, network and name.
  - **Hints:** each field has its explanation, and the text fits at 100% and 150% display scaling.
  - **Rename:** changing the name to `pos.kuenta.lan` and finishing gives a box serving `https://pos.kuenta.lan` with no certificate warning on a provisioned tablet.
  - **Unticked:** a repair without the option changes nothing.
  - **Shortcut:** the box's "Kuenta" shortcut opens `https://pos.kuenta.lan` once the gateway resolves it, otherwise `https://<ip>`.

  Record the results in the PR description.

## 6. Security review

- [x] 6.1 Run the security-audit skill in guidance mode (a focused review, not the full audit) over this change's diff against design.md "Security". Check that every path that writes `EDGE_LAN_CIDR` on a repair goes through `Resolve-LanIdentity`, and that the silent check runs before `Stop-Service`. Fix the confirmed findings and record them in design.md Security. Verify: the review notes are in the PR, and `openspec validate installer-network-on-repair` passes.

## Workflow follow-up

- Run the spec-readiness skill on this change and fix every blocking question before implementing.
- Archive `edge-lan-hostname` before this change; then this change's MODIFIED requirement and its `edge-lan-identity` delta validate.
- Release, then archive the change.
