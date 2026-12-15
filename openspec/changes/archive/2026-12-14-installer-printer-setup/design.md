# Design

## Context

See proposal.md for the motivation. Implemented on top of `installer-busy-page` (#108), so `BeginBusy`/`EndBusy` and the busy guards exist. Code is cited by function name, because #108 moves line numbers.

- **edge-node printing.** `PRINTER_TRANSPORT=windows` with `PRINTER_TARGET=<Windows printer name>` spools RAW ESC/POS bytes through `OpenPrinter`/`StartDocPrinter("RAW")`/`WritePrinter` (`backend/internal/platform/device/transport_windows.go`).
  - `PRINTER_WIDTH_MM` `58` gives 32 characters per line; anything else gives 48 (`device/receipt_printer.go`, `escpos/renderer.go:54`).
  - Defaults: codepage CP850 (ESC t 2), partial cut (GS V 1).
  - `none` skips the print route (404), and the POS falls back to the browser when the route is missing or fails (`frontend/lib/hooks/useReceiptPrint.ts`).
- **The service account.** edge-node runs as LocalSystem (`edge/services/edge-node.xml` sets no account). It sees printers installed for the whole PC, but not a single user's `\\server\printer` connections.
- **How edge-node reads its config.** It loads `artifacts\edge-node\.env` with godotenv v1.5.1 (`backend/internal/bootstrap/main.go`). Single-quoted values are literal; double-quoted values expand `$`.
- **What writes the config today.**
  - `write-box-config.ps1` writes `env\edge-node.env` from `edge-node.env.example`, with `PRINTER_TRANSPORT='none'` and `PRINTER_TARGET=''` (its `$set` table). It refuses on a box that already has `NODE_ID`.
  - `install.ps1` step 1b copies `env\edge-node.env` to `artifacts\edge-node\.env` and restricts it (`install.ps1:113-124`).
  - A repair runs `setup-box.ps1`, which runs `install.ps1`, which re-stages the file and restarts every service.

## Goals / Non-Goals

**Goals:**
- One writer of the `PRINTER_*` keys after `write-box-config.ps1`'s first `none`: `set-printer.ps1`.
- A test that proves the printer prints, before enrollment, without edge-node running.

**Non-Goals:**
- `tcp` printers, codepage or cut choices.

## Decisions

### D1. `printer-config.ps1`: list printers and print the test ticket

New file `edge/scripts/printer-config.ps1`. Copy the shape of `edge/scripts/lan-config.ps1`: a UTF-8 BOM, `ConvertTo-AsciiJson`, stdout-only JSON, and `-NoRun`.

```
param([switch]$List, [switch]$Check, [switch]$Test, [switch]$NoRun, [string]$NameHex, [int]$WidthMm = 80)
```

Nothing touches the spooler at load or dot-source time. `Get-Printer` runs only inside `Get-UsablePrinters` without `-Source`, and `Add-Type` only inside `Send-RawToPrinter`, so the unit test runs under `pwsh` on Linux.

Functions:

- **`Get-UsablePrinters([object[]]$Source)`.** Without `-Source`, it reads `Get-Printer` (fields `Name`, `DriverName`, `PortName`, `Type`). It drops:
  - `Type -eq 'Connection'` (one user's network printer, invisible to LocalSystem)
  - `PortName` in `PORTPROMPT:`, `NUL:`, `SHRFAX:`, `XPSPort:` (case-insensitive)
  - `Name -like 'OneNote*'`

  It returns `[pscustomobject]@{ name; driver; port }`, sorted by `name`.
- **`ConvertFrom-NameHex([string]$hex)`.** Reads 4-hex-digit UTF-16 code units. Empty input gives `''`, and malformed input (length not a multiple of 4, or a non-hex digit) gives `$null`. `ConvertTo-NameHex([string]$s)` is the inverse, for the unit test and the silent path.
- **`New-TestTicket([string]$Name, [int]$WidthMm, [datetime]$Now)`** returns `byte[]`. The width is `32` when `$WidthMm -eq 58`, else `48`. The text lines are encoded CP850. In pwsh 7, `[Text.Encoding]::RegisterProvider([Text.CodePagesEncodingProvider]::Instance)` runs first when that type exists. The bytes are:
  1. `1B 40` (init), `1C 2E` (cancel Kanji), `1B 52 00` (USA), `1B 74 02` (CP850), the same preamble `escpos/renderer.go:91-94` sends
  2. the lines, each followed by `0A`:
     - `KUENTA`
     - `Prueba de impresión`
     - `Impresora: <Name>`
     - `Papel: <WidthMm> mm (<width> caracteres)`
     - `-` repeated `<width>` times
     - `1234567890` repeated and cut to exactly `<width>` characters
     - `Si la línea de números se ve completa,`
     - `el ancho de papel es correcto.`
     - `<Now as yyyy-MM-dd HH:mm>`
  3. `1B 64 03` (feed 3), then `1D 56 01` (partial cut)
- **`Send-RawToPrinter([string]$Name, [byte[]]$Bytes)`** uses `Add-Type` with a C# class `KuentaRawPrinter`. It calls `winspool.drv`'s `OpenPrinterW`, `StartDocPrinterW` (a `DOC_INFO_1` with document `Kuenta prueba` and datatype `RAW`), `StartPagePrinter`, `WritePrinter`, `EndPagePrinter`, `EndDocPrinter` and `ClosePrinter`. It ends the page and the doc on the error path, and always closes the handle, mirroring `transport_windows.go`. On failure it throws `"No se pudo imprimir en <Name> (error <Win32 code>)."`.

Modes:

- **`-List`** prints one `ConvertTo-AsciiJson` line per printer from `Get-UsablePrinters`, and exits 0. With no printers it prints nothing and exits 0.
- **`-Check`** runs the first three rows of the table below and prints `{"ok":true}`, without printing anything. The silent install uses it before enrollment (D5).
- **`-Test`** decodes `$NameHex`. It fails with exit 38 and `{"ok":false,"error":…}` in these cases, checked in this order:

  | Case | `error` |
  |---|---|
  | `$null` or `''` | `Elija una impresora.` |
  | not among `Get-UsablePrinters` | `La impresora <name> no está instalada en este equipo.` |
  | `$WidthMm` not 80 or 58 | `El ancho de papel debe ser 80 o 58 mm.` |
  | `Send-RawToPrinter` throws | its message |

  Otherwise it prints `{"ok":true}` and exits 0.

*Alternative: test through edge-node.* Rejected: during the wizard, edge-node isn't installed yet.

### D2. `set-printer.ps1`: the one writer of `PRINTER_*`

New file `edge/scripts/set-printer.ps1`. It requires admin, and copies the header, `$Root` and `Set-EnvFileValue` from `edge/scripts/set-lan-ip.ps1:29-81`.

```
param([string]$NameHex, [string]$Name, [switch]$None, [int]$WidthMm = 80, [switch]$Apply, [switch]$Test)
```

- **Name.** `-Name` is for people at a prompt; `-NameHex` is for the installer, decoded with `ConvertFrom-NameHex` (dot-source `printer-config.ps1 -NoRun`). Exactly one of `-Name`, `-NameHex` and `-None` must be given, otherwise it throws `Pass -Name, -NameHex or -None.`.
- **Checks.** A name must be among `Get-UsablePrinters`, and must not contain `'`, or it throws the D1 message. `$WidthMm` must be 80 or 58.
- **Writes**, in `env\edge-node.env`, with `Set-EnvFileValue`:
  - with a printer: `PRINTER_TRANSPORT` = `windows`, `PRINTER_TARGET` = `'<name>'` (single-quoted, godotenv literal), `PRINTER_WIDTH_MM` = `<WidthMm>`
  - with `-None`: `PRINTER_TRANSPORT` = `none`, `PRINTER_TARGET` = `''`, and `PRINTER_WIDTH_MM` left as it is
- **`-Test`** prints the test ticket (`New-TestTicket` and `Send-RawToPrinter`) after writing. It is invalid with `-None`.
- **`-Apply`** re-stages and restarts:
  - It copies `env\edge-node.env` to `artifacts\edge-node\.env` and restricts it, with the same three commands as `install.ps1:119-123`.
  - Then `Restart-Service kuentapos-edge-node -Force`, and waits up to 30 s for `Running`.
  - The installer never passes `-Apply`: its own run of `setup-box.ps1` re-stages and restarts.
- **Output.** It prints `Printer: <name> (<WidthMm> mm)` or `Printer: none (browser printing)`. Errors use the script's normal `throw`, since a person or the installer's log reads them.

### D3. Exit code 38

Add `"38": {"key": "printer_failed", "message": "No se pudo configurar la impresora."}` to `edge/installer/exit-codes.json`, and regenerate `exit-codes.inc`. `printer-config.ps1 -Test` exits 38. The installer maps a failed `set-printer.ps1` to `FailCode := 38`.

### D4. The printer screen

- **`[Files]`**, after the `lan-config.ps1` line: `Source: "..\scripts\printer-config.ps1"; DestDir: "{tmp}"; Flags: dontcopy`.
- **Globals:**

  ```
  PrinterPage: TWizardPage;
  PrinterCombo, WidthCombo: TNewComboBox;
  TestButton: TNewButton;
  PrinterNames: TArrayOfString;
  PrintersListed: Boolean;
  PrinterName, PrinterWidth, OldPrinterName, OldPrinterWidth: String;
  ```

  `PrinterName = ''` means no printer. `PrinterNames[i]` is the Windows name for combo item `i`; item 0 is `''`.
- **Page.** `PrinterPage := CreateCustomPage(NetworkPage.ID, 'Impresora de tickets', 'Elija dónde imprime la caja las cuentas')`, created in `CreateNetworkPage`'s caller right after `CreateNetworkPage`. `SignInPage` is then created after `PrinterPage.ID`, not `NetworkPage.ID`. The layout rules are those of `CreateNetworkPage`: labels and inputs `Left := 0`, full `SurfaceWidth`, the same spacing. Top to bottom:
  - `Impresora:` with `PrinterCombo` (`csDropDownList`). Item 0 is `Ninguna — imprimir desde el navegador`, then one item per printer, showing its name.
  - `Ancho del papel:` with `WidthCombo` (`csDropDownList`), items `80 mm` and `58 mm`
  - `TestButton`: caption `Imprimir prueba`, `Width := ScaleX(140)`, `OnClick := @TestButtonClick`
  - a hint `TNewStaticText` (`AutoSize := False`, `WordWrap := True`, `Height := ScaleY(64)`) reading: `La impresora debe estar instalada en Windows y conectada por USB. Si elige Ninguna, la caja imprime desde el navegador. Puede cambiarla después con scripts\set-printer.ps1.`
- **`PrinterConfigScript: String`** copies `LanConfigScript`: `ExtractTemporaryFile('printer-config.ps1')`, then `Result := ExpandConstant('{tmp}\printer-config.ps1')`. `ListPrinters`, `TestButtonClick` and the silent check call it.
- **Filling it.** `ListPrinters` runs `printer-config.ps1 -List` under the welcome page's busy span. In `NextButtonClick(wpWelcome)`, inside the existing `try`, before `finally`: `if Result and not PrintersListed then begin BeginBusy('Buscando impresoras…'); ListPrinters; end;`. It runs in fresh and repair mode alike.
  - **Lines.** `ListPrinters` splits stdout like `ListAddresses` (`Pos(#10)`, `Copy`, `Trim`, skip lines without `name`).
  - **Selection.** It then selects:
    - **fresh:** item 0, and width `80 mm`
    - **repair:** read `Root + '\env\edge-node.env'` with `LoadStringsFromFile`. `OldPrinterName` is the value of `PRINTER_TARGET=` with one pair of surrounding `'` or `"` removed, but only when `PRINTER_TRANSPORT=windows`; otherwise `''`. `OldPrinterWidth` is `PRINTER_WIDTH_MM=` when it's `58`, else `80`.
      - If `OldPrinterName` is not in the list, insert it as item 1 with caption `<name> (no encontrada)`.
      - Select it, or item 0 when `OldPrinterName = ''`, and select the matching width.
  - A failed `-List` leaves only item 0 and logs `printer list failed: <stdout>`.
- **`TestButtonClick`:**
  1. If `Busy`, exit.
  2. If `PrinterCombo.ItemIndex <= 0`, `MsgBox('Elija una impresora para probar.', mbInformation, MB_OK)` and exit.
  3. `BeginBusy('Imprimiendo la prueba…')`, then `RunPS` `printer-config.ps1 -Test -NameHex "<NameToHex(name)>" -WidthMm <80|58>`, then `EndBusy` in a `finally`.
  4. Non-zero exit: `MsgBox(<the JSON error> + #13#10#13#10 + PrinterHelp, mbError, MB_OK)`.
  5. Zero exit: `MsgBox('¿Salió el ticket de prueba y se ve completa la línea de números?', mbConfirmation, MB_YESNO)`. On No, `MsgBox(PrinterHelp, mbInformation, MB_OK)`.

  `PrinterHelp` is the constant `Revise que la impresora esté encendida, tenga papel y esté conectada por USB. Si la línea de números se corta, elija 58 mm y pruebe de nuevo.`.
- **`NameToHex(const S: String): String`** concatenates `Format('%.4x', [Ord(S[I])])` for each character. Its output is safe in a quoted argument, and the Pascal side needs no allowlist.
- **Next on the printer page.** In `NextButtonClick`, `PrinterName := PrinterNames[PrinterCombo.ItemIndex]` and `PrinterWidth := '58'` when `WidthCombo.ItemIndex = 1`, else `'80'`. No check and no refusal: testing is optional.
- **`ShouldSkipPage`**: the printer page is never skipped in an interactive run.

### D5. Applying the choice

- **Silent mode.** In `PrepareToInstall`, when `WizardSilent`, set `PrinterName := GetEnv('KUENTA_SETUP_PRINTER')` and `PrinterWidth := GetEnv('KUENTA_SETUP_PRINTER_WIDTH')`, defaulting to `'80'` when it's empty.
  - **Before enrollment.** When `PrinterName <> ''`, run it in fresh mode right after the network check and before `TryEnroll`, and in repair mode before `LockRoot`. Run `RunPS(PrinterConfigScript, '-Check -NameHex "<NameToHex(PrinterName)>" -WidthMm <PrinterWidth>', '', Output, False)`. On a non-zero exit, `Log('printer check failed: ' + JsonField(Output, 'error'))` and `Result := ExitMessage(38) + ' ' + JsonField(Output, 'error')`, so setup ends before the code is used.
  - **Silent repair.** The silent path never reads `env\edge-node.env`. When `KUENTA_SETUP_PRINTER` is empty, set `OldPrinterName := PrinterName` and `OldPrinterWidth := PrinterWidth` (both `''`/`'80'`), so nothing runs. When it's set, `Old*` stays empty, so `set-printer.ps1` runs every time. That's harmless, because it writes the same values.
- **`CurStepChanged(ssPostInstall)`**, after the fresh-mode `write-box-config.ps1` block and before `setup-box.ps1`:
  - When `(Mode = 'fresh') and (PrinterName <> '')`, or when `(Mode = 'repair') and ((PrinterName <> OldPrinterName) or ((PrinterName <> '') and (PrinterWidth <> OldPrinterWidth)))`:
    1. Set `WizardForm.StatusLabel.Caption := 'Configurando la impresora...'`.
    2. Run `RunPS(Root + '\scripts\set-printer.ps1', Args, '', Output, False)`. `Args` is `-NameHex "<NameToHex(PrinterName)>" -WidthMm <PrinterWidth>`, or `-None` when `PrinterName = ''`.
    3. On a non-zero exit: `Log('set-printer failed: ' + Trim(Output))`, then `FailCode := 38; RaiseException(ExitMessage(38));`.
  - A silent printer that isn't installed has already failed the check before enrollment, which satisfies "Silent install with a printer that isn't installed".
- **Finish page.** `CurPageChanged(wpFinished)` appends, when `FailCode = 0`:
  - with a printer: `Impresora de tickets: <PrinterName> (<PrinterWidth> mm).`
  - without: `La caja imprime desde el navegador (sin impresora de tickets).`

### D6. Tests

- **Unit test `edge/scripts/test-printer-config.ps1`.** Copy `edge/scripts/test-lan-config.ps1`'s `Check`/`$fail` structure; it dot-sources `printer-config.ps1 -NoRun`. Cases:
  - `Get-UsablePrinters -Source <fakes>` drops a `Connection`, `PORTPROMPT:`, `nul:`, `SHRFAX:`, `XPSPort:` and `OneNote for Windows 10`, keeps `POS-80` on `USB001`, and sorts by name.
  - `ConvertFrom-NameHex (ConvertTo-NameHex 'Impresora Señal 80')` round-trips. `ConvertFrom-NameHex 'zz'` is `$null`, and `''` is `''`.
  - `New-TestTicket 'POS-80' 80 <fixed date>`:
    - starts with `1B 40 1C 2E 1B 52 00 1B 74 02`
    - ends with `1B 64 03 1D 56 01`
    - contains the ruler `-` × 48 followed by `0A`
    - contains `Prueba de impresi` followed by byte `A2` (CP850 `ó`)
  - With `58`, the ruler is 32.

  Add a CI step `Unit: printer-config` after `Unit: lan-config` in `.github/workflows/edge-ci.yml`, with `run: pwsh -File scripts/test-printer-config.ps1`.
- **Installer test `edge/installer/test/run-installer-tests.ps1`:**
  - **Before "Fresh install":** create a CI printer.
    - If `Get-PrinterDriver -Name 'Generic / Text Only'` errors, run `Add-PrinterDriver -Name 'Generic / Text Only'` first (an inbox driver; nothing is downloaded).
    - `$ciPort = Join-Path $Work 'ci-ticket.prn'`, then `Add-PrinterPort -Name $ciPort`, then `Add-Printer -Name 'Kuenta CI Ticket' -DriverName 'Generic / Text Only' -PortName $ciPort`.
    - Set `$env:KUENTA_SETUP_PRINTER = 'Kuenta CI Ticket'` and `$env:KUENTA_SETUP_PRINTER_WIDTH = '58'` for the fresh install only. Remove both in a `finally` around that `Install` call.
  - **A new step `Printer the PC does not have`**, right after `Network IP the PC does not hold`, copies that step's shape. It sets `$env:KUENTA_SETUP_PRINTER = 'Kuenta CI Missing'` and runs `Install $ok 'bad-printer'`, removing the variable in a `finally`. It asserts: a non-zero exit, no `C:\kuentapos`, `Kuenta CI Missing` in the log, and `Enroll-Calls $ok` unchanged.
  - **After the fresh install's existing asserts:**
    - assert `env\edge-node.env` has the lines `PRINTER_TRANSPORT=windows`, `PRINTER_TARGET='Kuenta CI Ticket'` and `PRINTER_WIDTH_MM=58`
    - assert `Invoke-WebRequest -Method Post http://127.0.0.1:8080/api/device/print -SkipHttpErrorCheck` returns `401`. The route exists only when the transport started (`backend/internal/bootstrap/routes_edge.go:13`), behind `JWTAuthMiddleware`, so 401 here proves edge-node loaded the printer.
    - run `& "$root\scripts\set-printer.ps1" -Name 'Kuenta CI Ticket' -WidthMm 58 -Test`, then wait up to 10 s for `$ciPort` to be non-empty
    - assert its bytes contain `Prueba de impresi`, and a run of exactly 32 `-` followed by `0A`
    - **Changing it with `-Apply`:** add a second printer `Kuenta CI Ticket 2` on port `Join-Path $Work 'ci-ticket-2.prn'`, the same way. Run `& "$root\scripts\set-printer.ps1" -Name 'Kuenta CI Ticket 2' -WidthMm 80 -Apply`. Assert:
      - `artifacts\edge-node\.env` has `PRINTER_TARGET='Kuenta CI Ticket 2'` and `PRINTER_WIDTH_MM=80`
      - `kuentapos-edge-node` is `Running`
      - the `401` above still holds within 60 s (retry every 2 s)
      - `NodeId` is unchanged
  - **The repair** runs without the variables. Read `PRINTER_TARGET` from `env\edge-node.env` just before it, and assert the value is the same after. The existing `box.env` hash assert is untouched.
  - **"Fresh install after removing everything"** runs without the variables. Assert `PRINTER_TRANSPORT=none`, and `Invoke-WebRequest -Method Post http://127.0.0.1:8080/api/device/print -SkipHttpErrorCheck` returns `404`.
  - **`finally`:** `Remove-Printer` for both CI printers and `Remove-PrinterPort` for both ports, all `-ErrorAction SilentlyContinue`.
  - The header's `Cases:` gains "a silent install with a printer (a file-port printer the test creates), its test ticket at 58 mm, a repair that keeps it, and a later install without one, whose print route is 404".

### D7. Docs

- **`edge/env/edge-node.env.example`:** the printing comment says the installer's printer screen and `scripts\set-printer.ps1` set these, that `PRINTER_TARGET` is single-quoted, and that `none` prints through the browser. The keys' inline `# …` comments move to the comment lines above them, because `Set-EnvFileValue` rewrites the whole key line. `PRINTER_WIDTH_MM=80` becomes a live line, not a comment.
- **`edge/README.md`:** script rows for `printer-config.ps1` (`List printers / print a test ticket (used by the installer)`) and `set-printer.ps1` (`Choose, remove or test the box's printer (-Apply restarts edge-node)`).
- **`edge/docs/DEPLOYMENT_RUNBOOK.md`:** a "Printer" paragraph after the Uninstall paragraph:
  - the installer screen and the test button
  - `scripts\set-printer.ps1 -Name '<Windows name>' -WidthMm 80 -Apply -Test` after install
  - `-None -Apply` to go back to browser printing
  - that a printer must be installed for the whole PC, not as a user's network connection

## Implementation Map

### §1 printer-config.ps1 and its unit test
- **Create `edge/scripts/test-printer-config.ps1`** (copy `edge/scripts/test-lan-config.ps1`) and **`edge/scripts/printer-config.ps1`** (copy `edge/scripts/lan-config.ps1`'s shape), both saved as UTF-8 with a BOM.
- **Edit `.github/workflows/edge-ci.yml`:** the `Unit: printer-config` step after `Unit: lan-config`.

### §2 set-printer.ps1 and exit code 38
- **Create `edge/scripts/set-printer.ps1`** (copy `edge/scripts/set-lan-ip.ps1:1-81` for the header, `$Root` and `Set-EnvFileValue`).
- **Edit `edge/installer/exit-codes.json`**, and regenerate `exit-codes.inc` with `edge/installer/gen-exit-codes.ps1`.

### §3 Installer test
- **Edit `edge/installer/test/run-installer-tests.ps1`** per D6.

### §4 Wizard
- **Edit `edge/installer/kuenta.iss`:**
  - the `[Files]` line, the D4 globals and `PrinterHelp`
  - `NameToHex`, `ListPrinters` and `TestButtonClick` (after `ListAddresses`)
  - `CreatePrinterPage` (after `CreateNetworkPage`), and its call in `InitializeWizard`, with `SignInPage` after `PrinterPage.ID`
  - in `NextButtonClick`: the welcome-span listing (D4), and a `PrinterPage.ID` branch that sets `PrinterName`/`PrinterWidth`
  - the silent values in `PrepareToInstall` (D5)
  - the `set-printer.ps1` call in `CurStepChanged` (D5)
  - the finish text in `CurPageChanged` (D5)

### §5 Docs
- **Edit** `edge/env/edge-node.env.example`, `edge/README.md` and `edge/docs/DEPLOYMENT_RUNBOOK.md` per D7.

## Security — N/A

No trust boundary: every step runs as the elevated administrator running the installer or `set-printer.ps1`, and the printer is a local device. The printer name is the one input that reaches a command line, and it travels hex-encoded (D4), so it cannot break quoting. It is checked against the installed printers before it's written (D1, D2).

## Risks / Trade-offs

- **[The spooler accepts the job, but nothing prints (no paper, printer off)]** → `WritePrinter` succeeding isn't proof, so the wizard asks the owner whether the ticket came out (D4).
- **[A vendor driver that ignores RAW, or a printer installed only as a user's network connection]** → the latter is filtered out (D1). For the former, the test ticket shows the problem before the install finishes, and edge-node uses the same RAW path, so test and POS behave alike.
- **[`Generic / Text Only` is missing on the CI runner image]** → `Add-PrinterDriver` installs the inbox driver. If that also fails, the CI step fails and names it.
- **[A repaired box whose printer was renamed in Windows]** → it shows as `<name> (no encontrada)`, selected. Keeping it changes nothing, and the owner can pick the new name.
- **[edge-lan-hostname not archived first]** → its MODIFIED requirement and this one both rewrite "The installer writes the box's configuration". Archive `edge-lan-hostname` first; this delta's text already includes its network lines.

## Migration Plan

None. Existing boxes keep `none` until a repair or `set-printer.ps1` sets a printer. Ships in an `edge/vX.Y.Z` release.
