# Tasks

Windows PowerShell 5.1 targets. `test-printer-config.ps1` runs anywhere with `pwsh` (fake printers, no spooler). The installer test runs only on Windows CI (`edge-ci.yml`, "Installer test (silent)"). The printer screen has no automated driver, so it is checked by hand in §6. Start after `installer-busy-page` (#108) is on `main`.

## 1. printer-config.ps1: list printers and print the test ticket

- [x] 1.1 Create `edge/scripts/test-printer-config.ps1` with the cases in design.md D6 (unit test), copying the `Check`/`$fail` structure of `edge/scripts/test-lan-config.ps1` and dot-sourcing `printer-config.ps1 -NoRun`. Verify: `pwsh -File edge/scripts/test-printer-config.ps1` fails because `printer-config.ps1` does not exist.
- [x] 1.2 Create `edge/scripts/printer-config.ps1` per design.md D1 (UTF-8 with BOM; `Get-UsablePrinters`, `ConvertFrom-NameHex`, `ConvertTo-NameHex`, `New-TestTicket`, `Send-RawToPrinter`; `-List`, `-Check`, `-Test`, `-NoRun`; nothing touches the spooler at dot-source time; the D1 messages in order; exit 38 on failure). Verify: `pwsh -File edge/scripts/test-printer-config.ps1` prints only `ok` lines and exits 0.
- [x] 1.3 Add the step `Unit: printer-config` after `Unit: lan-config` in `.github/workflows/edge-ci.yml`, running `pwsh -File scripts/test-printer-config.ps1`. Verify: `grep -n "test-printer-config" .github/workflows/edge-ci.yml` shows it before "Build the installer".

## 2. set-printer.ps1 and exit code 38

- [x] 2.1 Add exit code 38 to `edge/installer/exit-codes.json` (design.md D3) and run `pwsh -File edge/installer/gen-exit-codes.ps1`. Verify: `edge/installer/exit-codes.inc` contains `38: Result := 'No se pudo configurar la impresora.';`, and a second run of the generator leaves the file unchanged.
- [x] 2.2 Create `edge/scripts/set-printer.ps1` per design.md D2. Verify: it parses (`[System.Management.Automation.Language.Parser]::ParseFile` gives 0 errors). Its behaviour is verified by §3 on edge-ci.

## 3. Installer test

- [x] 3.1 Edit `edge/installer/test/run-installer-tests.ps1` per design.md D6 (installer test): the CI printer before "Fresh install", the `Printer the PC does not have` step, the silent variables for that install only, the `edge-node.env`, `401`, test-ticket and `-Apply` asserts after it, the repair assert, the `PRINTER_TRANSPORT=none` and `404` asserts after "Fresh install after removing everything", the `finally` cleanup and the `Cases:` line. Verify: the script parses. On edge-ci, the fresh-install printer asserts fail until §4 lands.

## 4. Wizard

- [x] 4.1 Edit `edge/installer/kuenta.iss` per design.md D4: the `[Files]` line, the globals and `PrinterHelp`, `PrinterConfigScript`, `NameToHex`, `ListPrinters`, `TestButtonClick`, `CreatePrinterPage` and `SignInPage` after `PrinterPage.ID`. Verify: `Test-HiddenLaunches` and `Test-BusyGuards` report no problems on the file.
- [x] 4.2 Edit `edge/installer/kuenta.iss` per design.md D4 and D5: in `NextButtonClick`, the welcome-span listing and the printer-page branch; the silent values and the pre-enrollment printer check in `PrepareToInstall`; the `set-printer.ps1` call in `CurStepChanged`; and the finish text. Every `Exec` keeps `SW_HIDE`. Verify: the 4.1 checks still pass, and edge-ci "Installer test (silent)" passes, including every §3 assert.

## 5. Docs

- [x] 5.1 Update `edge/env/edge-node.env.example`, `edge/README.md` and `edge/docs/DEPLOYMENT_RUNBOOK.md` per design.md D7. Verify: `grep -n "set-printer" edge/README.md edge/docs/DEPLOYMENT_RUNBOOK.md edge/env/edge-node.env.example` shows all three.

## 6. Check by hand

- [ ] 6.1 On the restaurant's box, with its USB printer installed in Windows, run the new release:
  - **Screen:** the printer screen lists the USB printer, and not "Microsoft Print to PDF", XPS or fax.
  - **Test:** "Imprimir prueba" at 80 mm prints the test ticket. Its number line fits or is cut, and switching to 58 mm and testing again shows the difference.
  - **POS:** after the install, a cuenta printed from the POS comes out on the printer, with no browser print window.
  - **Repair:** re-running the installer shows the printer preselected, and Next without changes keeps it.
  - **After install:** `scripts\set-printer.ps1 -None -Apply` brings back browser printing, and `scripts\set-printer.ps1 -Name '<name>' -WidthMm 80 -Apply -Test` restores the printer and prints the test.

  Record the results in the PR description.

## Workflow follow-up

- Run the spec-readiness skill on this change and fix every blocking question before implementing.
- Archive `edge-lan-hostname` before this change (both modify "The installer writes the box's configuration").
- Release, then archive the change.
