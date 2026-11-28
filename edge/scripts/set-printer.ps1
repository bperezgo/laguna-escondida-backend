#requires -RunAsAdministrator
<#
  set-printer.ps1 -- choose, remove or test the box's ticket printer. The one writer of the
  PRINTER_* keys in env\edge-node.env after the first install.

  Run from an ELEVATED PowerShell:
      .\scripts\set-printer.ps1 -Name 'POS-80' -WidthMm 80 -Apply -Test   # use this printer, print a test
      .\scripts\set-printer.ps1 -None -Apply                              # back to browser printing

  -Apply copies the config to edge-node and restarts it. Without it the change waits for the next
  install.ps1 run (the installer runs that itself). Get-Printer lists the Windows printer names;
  the printer must be installed for the whole PC, not as one user's network connection.
#>
[CmdletBinding()]
param(
  [string] $Name,
  # The installer's form of the name: 4-hex-digit UTF-16 units (printer-config.ps1).
  [string] $NameHex,
  [switch] $None,
  [int] $WidthMm = 80,
  [switch] $Apply,
  [switch] $Test
)

$ErrorActionPreference = 'Stop'
$Root    = Split-Path -Parent $PSScriptRoot
$NodeEnv = Join-Path $Root 'env\edge-node.env'
if (-not (Test-Path $NodeEnv)) { throw "Missing $NodeEnv. Install the box first." }

# Read before the dot-source below, which replaces $PSBoundParameters.
$given = @($PSBoundParameters.Keys | Where-Object { $_ -in 'Name', 'NameHex', 'None' })
if ($given.Count -ne 1) { throw 'Pass -Name, -NameHex or -None.' }
if ($None -and $Test) { throw '-Test needs a printer; it cannot be used with -None.' }
$byHex = $PSBoundParameters.ContainsKey('NameHex')

# Dot-sourcing binds printer-config.ps1's own -NameHex/-WidthMm/-Test here, so pass ours through.
. (Join-Path $PSScriptRoot 'printer-config.ps1') -NoRun -NameHex $NameHex -WidthMm $WidthMm -Test:$Test

function Set-EnvFileValue([string]$path, [string]$key, [string]$value) {
  # -Encoding UTF8 on the read too: 5.1 defaults to ANSI and would double-encode the comments.
  $lines = @(Get-Content $path -Encoding UTF8)
  $found = $false
  $out = foreach ($line in $lines) {
    if ($line -match "^\s*$([regex]::Escape($key))\s*=") { $found = $true; "$key=$value" }
    else { $line }
  }
  if (-not $found) { $out = @($out) + "$key=$value" }
  # No BOM: it would glue itself to the first key edge-node's loader reads.
  $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
  [System.IO.File]::WriteAllLines($path, [string[]]$out, $utf8NoBom)
}

if ($None) {
  Set-EnvFileValue $NodeEnv 'PRINTER_TRANSPORT' 'none'
  Set-EnvFileValue $NodeEnv 'PRINTER_TARGET' "''"
  $summary = 'Printer: none (browser printing)'
} else {
  if ($byHex) {
    $Name = ConvertFrom-NameHex $NameHex
    if ($null -eq $Name) { throw "-NameHex '$NameHex' is not valid." }
  }
  $bad = Test-PrinterChoice (ConvertTo-NameHex "$Name") $WidthMm
  if ($bad) { throw $bad.error }
  # Single-quoted is literal for godotenv, so a name can't carry a quote of its own.
  if ($Name.Contains("'")) { throw "The printer name $Name contains ', which the box cannot store. Rename it in Windows." }
  Set-EnvFileValue $NodeEnv 'PRINTER_TRANSPORT' 'windows'
  Set-EnvFileValue $NodeEnv 'PRINTER_TARGET' "'$Name'"
  Set-EnvFileValue $NodeEnv 'PRINTER_WIDTH_MM' "$WidthMm"
  $summary = "Printer: $Name ($WidthMm mm)"
}

if ($Test) {
  Send-RawToPrinter $Name (New-TestTicket $Name $WidthMm (Get-Date))
  Write-Host "Test ticket sent to $Name."
}

if ($Apply) {
  $envDst = Join-Path $Root 'artifacts\edge-node\.env'
  New-Item -ItemType Directory -Force -Path (Split-Path $envDst) | Out-Null
  Copy-Item $NodeEnv $envDst -Force
  & icacls $envDst /inheritance:r /grant:r '*S-1-5-18:F' '*S-1-5-32-544:F' /C /Q | Out-Null
  if ($LASTEXITCODE -ne 0) { throw "Could not restrict $envDst (icacls exit $LASTEXITCODE)" }
  Restart-Service kuentapos-edge-node -Force
  (Get-Service kuentapos-edge-node).WaitForStatus('Running', (New-TimeSpan -Seconds 30))
  Write-Host 'edge-node restarted with the new printer.'
}

Write-Host $summary
