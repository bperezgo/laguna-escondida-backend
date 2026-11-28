<#
  test-printer-config.ps1 -- scripted check of the printer helpers (printer-config.ps1) against fake
  printers, so it needs no spooler. Run anywhere with PowerShell:  pwsh edge/scripts/test-printer-config.ps1
#>
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'printer-config.ps1') -NoRun

$fail = 0
function Check($name, $got, $want) {
  if ("$got" -eq "$want") { Write-Host "ok    $name" } else { Write-Host "FAIL  $name : got '$got', want '$want'"; $script:fail++ }
}
function Hex([byte[]]$b) { ($b | ForEach-Object { '{0:X2}' -f $_ }) -join ' ' }
function Contains([byte[]]$hay, [byte[]]$needle) { (Hex $hay).Contains((Hex $needle)) }

# Printer list
function P($name, $port, $type = 'Local') { [pscustomobject]@{ Name = $name; DriverName = 'drv'; PortName = $port; Type = $type } }
$fake = @(
  (P 'Zebra' 'USB002'),
  (P '\\oficina\laser' 'IP_10.0.0.9' 'Connection'),
  (P 'Microsoft Print to PDF' 'PORTPROMPT:'),
  (P 'Null printer' 'nul:'),
  (P 'Fax' 'SHRFAX:'),
  (P 'Microsoft XPS Document Writer' 'XPSPort:'),
  (P 'OneNote for Windows 10' 'nul:'),
  (P 'OneNote (Desktop)' 'USB009'),
  (P 'POS-80' 'USB001')
)
$printers = @(Get-UsablePrinters -Source $fake)
Check 'only paper printers for the PC' (($printers | ForEach-Object { $_.name }) -join ',') 'POS-80,Zebra'
Check 'port kept' $printers[0].port 'USB001'
Check 'driver kept' $printers[0].driver 'drv'
Check 'no printers' @(Get-UsablePrinters -Source @()).Count 0

# Name hex
$n = 'Impresora Se' + [char]0x00F1 + 'al 80'
Check 'hex round-trip' (ConvertFrom-NameHex (ConvertTo-NameHex $n)) $n
Check 'hex of A' (ConvertTo-NameHex 'A') '0041'
Check 'malformed hex' ($null -eq (ConvertFrom-NameHex 'zz')) $true
Check 'odd-length hex' ($null -eq (ConvertFrom-NameHex '004')) $true
Check 'non-hex digit' ($null -eq (ConvertFrom-NameHex '00G1')) $true
Check 'empty hex' (ConvertFrom-NameHex '') ''

# Test ticket
$when = [datetime]::new(2026, 11, 28, 9, 5, 0)
$t80 = New-TestTicket 'POS-80' 80 $when
Check 'ticket starts with the preamble' (Hex $t80[0..9]) '1B 40 1C 2E 1B 52 00 1B 74 02'
Check 'ticket ends with feed and cut' (Hex $t80[($t80.Length - 6)..($t80.Length - 1)]) '1B 64 03 1D 56 01'
Check 'ruler of 48 at 80 mm' (Contains $t80 ([byte[]](@(0x0A) + @(0x2D) * 48 + @(0x0A)))) $true
Check 'no ruler of 49' (Contains $t80 ([byte[]](@(0x2D) * 49))) $false
$title = [byte[]]([Text.Encoding]::ASCII.GetBytes('Prueba de impresi') + @(0xA2))
Check 'title in CP850' (Contains $t80 $title) $true
Check 'number line of 48' (Contains $t80 ([Text.Encoding]::ASCII.GetBytes(('1234567890' * 5).Substring(0, 48) + "`n"))) $true
Check 'printer named' (Contains $t80 ([Text.Encoding]::ASCII.GetBytes('Impresora: POS-80'))) $true
Check 'date printed' (Contains $t80 ([Text.Encoding]::ASCII.GetBytes('2026-11-28 09:05'))) $true
$t58 = New-TestTicket 'POS-58' 58 $when
Check 'ruler of 32 at 58 mm' (Contains $t58 ([byte[]](@(0x0A) + @(0x2D) * 32 + @(0x0A)))) $true
Check 'no ruler of 33 at 58 mm' (Contains $t58 ([byte[]](@(0x2D) * 33))) $false
Check 'width line at 58 mm' (Contains $t58 ([Text.Encoding]::ASCII.GetBytes('Papel: 58 mm (32 caracteres)'))) $true

# ASCII JSON
Check 'non-ASCII escaped' (ConvertTo-AsciiJson @{ error = 'est' + [char]0x00E1 }) ('{"error":"est' + '\' + 'u00e1"}')

if ($fail -gt 0) { Write-Host "$fail check(s) failed"; exit 1 }
Write-Host 'all checks passed'
