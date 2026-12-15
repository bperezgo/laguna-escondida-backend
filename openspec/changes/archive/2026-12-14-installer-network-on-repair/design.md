# Design

## Context

See proposal.md for the motivation. Built on top of `installer-busy-page` (#108) and `installer-printer-setup`, so `BeginBusy`/`EndBusy`, the printer page and the welcome page's busy span exist. Code is cited by function name.

- **The network option.** `NetworkBox` is created in `InitializeWizard`, placed under `WizardForm.WelcomeLabel2`, and `Visible := Mode = 'fresh'`. The repair caption of `WelcomeLabel2` is set at the end of `InitializeWizard`, after the box was placed. `ShouldSkipPage` skips `NetworkPage` when `(Mode <> 'fresh') or not NetworkBox.Checked`.
- **The network page.** `CreateNetworkPage` builds the IP combo, `CidrEdit`, `HostEdit` and one `HintText`. `ListAddresses` fills `AddrIp`/`AddrCidr` and the combo. `CheckNetwork(Ip, Cidr, Host, Msg)` runs `lan-config.ps1 -Check` and sets `NetIp`/`NetCidr`/`NetHost`.
- **The repair path.** `PrepareToInstall` stops `kuentapos-*` in repair mode, then runs `LockRoot`. `CurStepChanged(ssPostInstall)` runs `setup-box.ps1`, which runs `install.ps1`. `install.ps1` reads `env\box.env`, re-checks it with `Resolve-LanIdentity`, and sets `EDGE_LAN_IP`/`EDGE_LAN_CIDR`/`EDGE_SITE_ADDR`. It refreshes the firewall rule and restarts Caddy, whose `tls internal` issues certificates for the new site address.
- **Editing the file.** `set-lan-ip.ps1` has `Set-EnvFileValue`, which rewrites one `KEY=value` line and keeps comments. It does not rebuild the shortcut.
- **The shortcut.** `create-shortcut.ps1` defaults `-Url` to `http://localhost:3000`. `setup-box.ps1`'s `shortcut` step calls it with `-Root` only.
- **Calling it from the box itself is allowed.** A request from the box to its own LAN IP comes from that IP, which is inside `EDGE_LAN_CIDR` (`lan-config.ps1` guarantees it), so Caddy's `@notlan` guard lets it through. `install.ps1` step 5 already trusts the root CA on the box.

## Goals / Non-Goals

**Goals:**
- A repair changes the network only through `Resolve-LanIdentity`, and a bad value stops the repair while the box is still running.

**Non-Goals:**
- Changing how a fresh install picks its defaults.

## Decisions

### D1. The option on a repair

In `InitializeWizard`:

- Set the repair caption of `WizardForm.WelcomeLabel2` **before** `NetworkBox` is placed, so its `Top` uses the repair text's height:

  ```
  Este equipo ya tiene una caja de Kuenta. Se repetirá la instalación de los programas y servicios; sus datos se conservan.

  En la siguiente pantalla puede revisar la impresora. Si marca la opción de abajo, también podrá revisar y cambiar la red de la caja.

  Haga clic en Siguiente para continuar.
  ```

  (`#13#10#13#10` between paragraphs.) The old `if Mode = 'repair' then WizardForm.WelcomeLabel2.Caption := …` block at the end of `InitializeWizard` is deleted, since the caption moves up.
- `NetworkBox.Visible := True`. The caption is `Configurar la red manualmente (avanzado)` on a fresh install, and `Cambiar la red de la caja (avanzado)` on a repair.
- `ShouldSkipPage`: `if PageID = NetworkPage.ID then Result := not NetworkBox.Checked;`. The `SignInPage` line is unchanged.

### D2. Prefilling from `box.env`

- **New globals:** `OldIp, OldCidr, OldHostFull, OldHostFirst: String; NetChanged: Boolean;`.
- **`procedure ReadBoxEnv;`** runs `LoadStringsFromFile(Root + '\env\box.env', Lines)`. It sets `OldIp` from `EDGE_LAN_IP=`, `OldCidr` from `EDGE_LAN_CIDR=` and `OldHostFull` from `EDGE_LAN_HOST=`, all trimmed. `OldHostFirst` is the text of `OldHostFull` before the first `,`, trimmed.
- **In the welcome span.** In `NextButtonClick(wpWelcome)`, inside the busy span, the block `if Result and NetworkBox.Checked and not NetListed then …` also runs in repair mode:
  1. On a repair, call `ReadBoxEnv`, then `ListAddresses`.
  2. Find `OldIp` in `AddrIp`.
     - **Found:** select it, and set `CidrEdit.Text := OldCidr` and `HostEdit.Text := OldHostFirst`.
     - **Not found:** select index 0, `CidrEdit.Text := AddrCidr[0]`, `HostEdit.Text := OldHostFirst`, and set `ListError := ''`. After `EndBusy`, show `MsgBox('Este equipo ya no tiene la IP ' + OldIp + '. Se eligió ' + AddrIp[0] + '; revísela antes de continuar.', mbInformation, MB_OK)`.

  On a fresh install the block is unchanged. No other code sets `HostEdit.Text`: `installer-busy-page` moved the old `CurPageChanged(NetworkPage.ID)` prefill into this block, so nothing overwrites the repair prefill.
- The `Mode = 'fresh'` guard on the default `CheckNetwork('', '', '', …)` stays: a repair never runs the default check.

### D3. Next on the network page

- The existing check runs unchanged: allowlist, then `CheckNetwork` under the busy page.
- On success in repair mode, set `NetChanged := (NetIp <> OldIp) or (NetCidr <> OldCidr) or (NetHost <> OldHostFirst)`. `NetCidr` is normalized, so an un-normalized `OldCidr` counts as changed and is written back normalized, which is harmless.
- The host to write is `HostToWrite`:
  - `OldHostFull`, when `NetHost = OldHostFirst`, so a hand-made list keeps its other names
  - `none`, when `NetHost = ''`
  - otherwise `NetHost`
- **Backing out.** At the start of `PrepareToInstall`, in an interactive run, set `NetChanged := NetChanged and NetworkBox.Checked`. A change made on the page and then un-ticked on the welcome screen is not applied. Ticking the option and changing nothing leaves `NetChanged` false.

### D4. Silent repair

In `PrepareToInstall`, when `WizardSilent` and `Mode = 'repair'`, **before** the `Stop-Service` exec:

- When any of `KUENTA_SETUP_LAN_IP`, `KUENTA_SETUP_LAN_CIDR` or `KUENTA_SETUP_LAN_HOST` is non-empty:
  1. Call `ReadBoxEnv`.
  2. Take each value from its variable, or the `Old*` value when the variable is empty (`OldHostFirst` for the name). `KUENTA_SETUP_LAN_HOST=none` means no name.
     - When a value is still empty for the IP or the network (`box.env` lacks the key), fail without defaulting: `Result := ExitMessage(37) + ' env\box.env no tiene ' + <key> + '; pase ' + <variable> + '.'`, with `<key>`/`<variable>` being `EDGE_LAN_IP`/`KUENTA_SETUP_LAN_IP` or `EDGE_LAN_CIDR`/`KUENTA_SETUP_LAN_CIDR`. `NetArg` would otherwise drop the blank, and `lan-config.ps1` would re-detect the network.
  3. Run `NetCharsMessage`, then `CheckNetwork(Ip, Cidr, HostOrNone(Host), Msg)`.
  4. On failure: `Log('network check failed: ' + Msg)` and `Result := ExitMessage(37) + ' ' + Msg`, then `Exit`. The services are still running and nothing has been written.
  5. On success, set `NetChanged` and `HostToWrite` as in D3.
- Otherwise `NetChanged := False`.

### D5. `set-box-network.ps1` writes the change

New file `edge/scripts/set-box-network.ps1`. Copy the header, `$Root`, `#requires -RunAsAdministrator` and `Set-EnvFileValue` from `edge/scripts/set-lan-ip.ps1:1-81`.

```
param([Parameter(Mandatory)][string]$LanIp, [Parameter(Mandatory)][string]$LanCidr, [Parameter(Mandatory)][string]$LanHost)
```

- **Load the check.** `. (Join-Path $PSScriptRoot 'lan-config.ps1') -NoRun -LanIp $LanIp -LanCidr $LanCidr -LanHost $LanHost`, passing the values through for the reason `write-box-config.ps1` does.
- **Check.** `$first` is the text of `$LanHost` before the first `,`, trimmed, or `none` when that's blank. Run `$r = Resolve-LanIdentity $LanIp $LanCidr $first`. When `-not $r.ok`, print `ConvertTo-AsciiJson ([ordered]@{ ok = $false; error = $r.error })` and `exit 37`.
- **Write** `env\box.env` with `Set-EnvFileValue`:
  - `EDGE_LAN_IP` = `$r.lan_ip`
  - `EDGE_LAN_CIDR` = `$r.lan_cidr`
  - `EDGE_LAN_HOST` = `''` when `$first` was `none`; otherwise the trimmed `$LanHost`, with its first entry replaced by `$r.lan_host` (lowercased)
- **Output:** print `ConvertTo-AsciiJson ([ordered]@{ ok = $true; lan_ip = …; lan_cidr = …; lan_host = … })` and `exit 0`.
- It doesn't touch the machine variables, the firewall or Caddy. The repair's `install.ps1` run does that.

In `CurStepChanged(ssPostInstall)`, when `Mode = 'repair'` and `NetChanged`, before `set-printer.ps1` and `setup-box.ps1`:
1. Set `WizardForm.StatusLabel.Caption := 'Cambiando la red de la caja...'`.
2. Run `RunPS(Root + '\scripts\set-box-network.ps1', '-LanIp "' + NetIp + '" -LanCidr "' + NetCidr + '" -LanHost "' + HostToWrite + '"', '', Output, False)`.
3. On a non-zero exit: `Log('set-box-network failed: ' + Trim(Output))`, then `FailCode := 37; RaiseException(ExitMessage(37));`.

`HostToWrite` comes from `box.env` or a checked value, so its characters are `a-z 0-9 . - , ` and space, all safe inside the quotes.

### D6. An explanation under each field

`CreateNetworkPage` replaces the single `HintText` with one hint under each input. The hints are `TNewStaticText` with `AutoSize := False`, `WordWrap := True`, `Left := 0`, `Width := NetworkPage.SurfaceWidth`, `Height := ScaleY(30)` and `Top := <input>.Top + <input>.Height + ScaleY(2)`. Each next label's `Top` is the previous hint's `Top + Height + ScaleY(6)`.

| Under | Text |
|---|---|
| IP | `La dirección de la caja en el local. Meseros y cocina abren el POS en https://<esta IP>; el router debe dejarla fija.` |
| Red permitida | `Quién puede entrar al POS: los celulares de los meseros y la pantalla de cocina deben estar en esta red (el mismo Wi-Fi o cable).` |
| Nombre local | `Un nombre fácil en lugar de la IP, por ejemplo pos.kuenta.lan. El router debe tenerlo apuntando a la IP. Vacío: solo la IP.` |

`[Setup]` gains `WizardSizePercent=120`, so three labels, three inputs and three two-line hints fit on the page.

### D7. The shortcut opens the restaurant's address

In `edge/scripts/create-shortcut.ps1`, `-Url` loses its default (`[string] $Url`). When it's empty:

```
$boxEnv = Join-Path $Root 'env\box.env'
$Url = 'http://localhost:3000'
if (Test-Path $boxEnv) {
  $vals = @{}
  foreach ($l in Get-Content $boxEnv) { if ($l -match '^\s*([A-Z_]+)\s*=(.*)$') { $vals[$Matches[1]] = $Matches[2].Trim() } }
  $ip = $vals['EDGE_LAN_IP']; $name = "$($vals['EDGE_LAN_HOST'])".Split(',')[0].Trim()
  if ($ip) { $Url = "https://$ip" }
  if ($ip -and $name) {
    try { if (@([Net.Dns]::GetHostAddresses($name) | ForEach-Object { $_.IPAddressToString }) -contains $ip) { $Url = "https://$name" } } catch {}
  }
}
```

- `GetHostAddresses` reads the hosts file and DNS alike, which the CI test relies on.
- The header comment says it opens the name when it resolves to the box, else the IP, and falls back to localhost only without a `box.env`.
- The last line prints `shortcut: <Edge app mode … | default browser (.url)> -> <Url>`.

In `edge/scripts/set-lan-ip.ps1`, after the certificate check (the `if ($sanOk) … else …` block) and before the closing `Write-Host ""` lines, add `& (Join-Path $PSScriptRoot 'create-shortcut.ps1') -Root $Root`. Change `Done. Tablets now use:  https://$IP` to also name `https://<first name>` when there is one. The name is `"$($box['EDGE_LAN_HOST'])".Split(',')[0].Trim()`, from the `$box` table the script builds when it reads `box.env`.

### D8. Tests

In `edge/installer/test/run-installer-tests.ps1`:

- **`function Get-ShortcutUrl`**, next to `BoxEnv`. When `$env:PUBLIC\Desktop\Kuenta.lnk` exists, it reads `(New-Object -ComObject WScript.Shell).CreateShortcut(<path>).Arguments` and returns the text after `--app=`. Otherwise it returns the `URL=` line of `Kuenta.url`.
- **After the fresh install's asserts:** assert `Get-ShortcutUrl` equals `https://<EDGE_LAN_IP>`. The runner can't resolve `pos.kuenta.lan`.
- **Two new steps after "Re-run: repair"** (after its asserts, before "Uninstall keeps the data"):
  - **`Repair changes the local name`:**
    - Back up `C:\Windows\System32\drivers\etc\hosts` to `$Work\hosts.bak`, and append `<EDGE_LAN_IP> caja.kuenta.lan`.
    - Set `$env:KUENTA_SETUP_LAN_HOST = 'caja.kuenta.lan'`, run `Install $ok 'repair-host'`, and remove the variable in a `finally`.
    - Assert:
      - exit 0
      - `Enroll-Calls $ok` unchanged
      - `BoxEnv 'EDGE_LAN_HOST'` is `caja.kuenta.lan`, and `BoxEnv 'EDGE_LAN_IP'` is unchanged
      - the machine `EDGE_SITE_ADDR` is `caja.kuenta.lan, <ip>`
      - `Get-ServedSan $lanIp 'caja.kuenta.lan'` contains `caja.kuenta.lan`
      - `Get-ShortcutUrl` is `https://caja.kuenta.lan`
      - `NodeId` unchanged
  - **`Repair refuses a network beyond the rule`:**
    - Take the `box.env` hash with `Get-FileHash`, and the rule's remote address with `@(Get-NetFirewallRule -DisplayName 'Kuenta - Caddy (LAN tablets)' | Get-NetFirewallAddressFilter | ForEach-Object { $_.RemoteAddress })` (the rule `install.ps1` creates).
    - Set `$env:KUENTA_SETUP_LAN_CIDR = '0.0.0.0/0'`, run `Install $ok 'repair-wide'`, and remove the variable in a `finally`.
    - Assert:
      - non-zero exit
      - the log contains `debe ser una red privada`
      - the `box.env` hash and the rule's remote address are unchanged
      - `(Get-Service kuentapos-caddy).Status` is `Running`
- **The script's `finally`** restores the hosts file from `$Work\hosts.bak` when it exists (`Copy-Item -Force`), so the appended line is gone even if the step failed half-way.
- **Box without a name:** the existing step "Fresh install after removing everything" (from `installer-clean-uninstall`) sets `$env:KUENTA_SETUP_LAN_HOST = 'none'` for its `Install` call, removed in a `finally`. After its asserts, assert `BoxEnv 'EDGE_LAN_HOST'` is empty and `Get-ShortcutUrl` is `https://<its EDGE_LAN_IP>`.
- **Reuse:** the new steps reuse `$lanIp` (set after the fresh install) and `BoxEnv`/`Get-ServedSan`/`NodeId`, and take their own `box.env` hash rather than the repair step's `$boxEnvHash`.
- **The header's `Cases:`** gains "a silent repair that renames the box (certificate and shortcut follow), and one that refuses a network wider than the rule while the box keeps running".
- **The existing repair asserts** (the `box.env` hash) are unchanged: that repair sets no variables.

## Implementation Map

### §1 Installer test (tests first)
- **Edit `edge/installer/test/run-installer-tests.ps1`** per D8.

### §2 Scripts
- **Create `edge/scripts/set-box-network.ps1`** (copy `edge/scripts/set-lan-ip.ps1:1-81`) per D5.
- **Edit `edge/scripts/create-shortcut.ps1`** and **`edge/scripts/set-lan-ip.ps1`** per D7.

### §3 Wizard
- **Edit `edge/installer/kuenta.iss`:**
  - `[Setup]`: `WizardSizePercent=120` (D6)
  - globals and `ReadBoxEnv` (D2)
  - `InitializeWizard`: caption order, `Visible`, caption (D1)
  - `CreateNetworkPage`: the three hints (D6)
  - `ShouldSkipPage` (D1)
  - `NextButtonClick`: the repair prefill (D2), `NetChanged`/`HostToWrite` (D3)
  - `PrepareToInstall`: the silent repair check (D4)
  - `CurStepChanged`: the `set-box-network.ps1` call (D5)

### §4 Docs
- **`edge/README.md`:** a script row for `set-box-network.ps1` (`Write a checked IP, network and name to box.env (used by a repair)`). The installer paragraph says the network option is also offered on a repair.
- **`edge/docs/DEPLOYMENT_RUNBOOK.md`:** in the repair paragraph, a repair can change the network with the advanced option, or silently with `KUENTA_SETUP_LAN_*`, and the shortcut opens the box's name or IP.

## Security

The trust boundary is the box's LAN exposure, the same as `edge-lan-hostname` design.md Security.

- **Lower-trust principal:** devices on the restaurant network, and anything inside a network wider than intended.
- **Input that sets the boundary:** the allowed network, now also typed on a repair's network screen, or passed as `KUENTA_SETUP_LAN_CIDR` to a silent repair.
- **Control:** `Resolve-LanIdentity`/`Test-LanIdentity` in `edge/scripts/lan-config.ps1` accepts only a private network of `/16` or narrower that contains the IP.
  - The repair's values pass it three times: in the wizard (`CheckNetwork`) or the silent check (D4), in `set-box-network.ps1` (D5), and in `install.ps1`.
  - The silent check runs before services stop, so a refused value changes nothing.
  - The D5 allowlist still guards typed values before they reach a command line.
- **Protected resource:** the POS on ports 443/80.
- **If the control fails:** a `0.0.0.0/0` rule exposes the POS to any network the PC joins.

**Attack classes considered:** exposure through a mis-scoped allowlist (the D8 negative test), command-line injection through typed values (the allowlist, plus `HostToWrite`'s character set), and a stale certificate name after a rename (`install.ps1` restarts Caddy with the new site address; D8 checks the served certificate).

**Needs validation:** none beyond `edge-lan-hostname`'s (the UniFi record and fixed IP, and tablet DNS).

**Review (task 6.1, focused, on this change's diff).**
- Every writer of `EDGE_LAN_CIDR` takes the value from `Resolve-LanIdentity`'s `lan_cidr`: `set-box-network.ps1` (box.env), `set-lan-ip.ps1` (box.env and the machine variable) and `install.ps1` (the machine variable and the firewall rule).
- The silent repair check (`CheckSilentRepairNetwork`) returns from `PrepareToInstall` before the `Stop-Service` exec; the CI step "Repair refuses a network beyond the rule" asserts Caddy still runs and the rule is unchanged.
- `HostToWrite` is either a checked name or `box.env`'s own `EDGE_LAN_HOST`. `env\` is writable only by Administrators and SYSTEM (`lock-root.ps1`), the same principals that run the installer, so it crosses no boundary.
- No finding.

## Risks / Trade-offs

- **[The repaired IP is no longer held by the PC]** → D2 preselects a held address and says so. The check refuses an IP the PC doesn't hold.
- **[A larger wizard window on small screens]** → 120% of Inno's modern size still fits a 1366×768 screen.
- **[The name resolves only after the gateway learns it]** → the shortcut uses the IP until then. A later repair, or `set-lan-ip.ps1`, rebuilds it.
- **[Editing the hosts file on the CI runner]** → it's backed up and restored in `finally`, and the runner is discarded after the job.

## Migration Plan

None. The owner's box can rename `pos.laguna.lan` to `pos.kuenta.lan` with a repair once this ships.
