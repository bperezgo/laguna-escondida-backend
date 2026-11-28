#requires -RunAsAdministrator
<#
  set-box-network.ps1 -- write a checked IP, allowed network and local name to env\box.env. A
  repair runs it when the owner changed the network; the repair's install.ps1 run then moves the
  machine variables, the firewall rule and Caddy onto the new values.

      .\scripts\set-box-network.ps1 -LanIp 192.168.10.10 -LanCidr 192.168.10.0/24 -LanHost pos.kuenta.lan

  -LanHost none (or blank) serves on the IP only. Only the first of a comma-separated list of
  names is checked and replaced; the rest are kept. Exit codes: installer\exit-codes.json (0, 37);
  stdout holds one JSON line.
#>
[CmdletBinding()]
param(
  [Parameter(Mandatory)] [string] $LanIp,
  [Parameter(Mandatory)] [string] $LanCidr,
  [Parameter(Mandatory)] [AllowEmptyString()] [string] $LanHost
)

$ErrorActionPreference = 'Stop'
$Root   = Split-Path -Parent $PSScriptRoot
$BoxEnv = Join-Path $Root 'env\box.env'
# Dot-sourcing binds lan-config.ps1's own -LanIp/-LanCidr/-LanHost here, so pass ours through.
. (Join-Path $PSScriptRoot 'lan-config.ps1') -NoRun -LanIp $LanIp -LanCidr $LanCidr -LanHost $LanHost

if (-not (Test-Path $BoxEnv)) { throw "Missing $BoxEnv. Install the box first." }

function Set-EnvFileValue([string]$path, [string]$key, [string]$value) {
  # -Encoding UTF8 on the read too: 5.1 defaults to ANSI and would double-encode the comments.
  $lines = @(Get-Content $path -Encoding UTF8)
  $found = $false
  $out = foreach ($line in $lines) {
    if ($line -match "^\s*$([regex]::Escape($key))\s*=") { $found = $true; "$key=$value" }
    else { $line }
  }
  if (-not $found) { $out = @($out) + "$key=$value" }
  # No BOM: install.ps1's parser would read it as part of the first key.
  $utf8NoBom = New-Object System.Text.UTF8Encoding($false)
  [System.IO.File]::WriteAllLines($path, [string[]]$out, $utf8NoBom)
}

$names = @("$LanHost".Split(',') | ForEach-Object { $_.Trim() })
$first = $names[0]
if (-not $first) { $first = 'none' }
$r = Resolve-LanIdentity $LanIp $LanCidr $first
if (-not $r.ok) {
  ConvertTo-AsciiJson ([ordered]@{ ok = $false; error = $r.error }) | Write-Output
  exit 37
}

$hostValue = ''
if ($first -ne 'none') {
  $names[0] = $r.lan_host
  $hostValue = (@($names | Where-Object { $_ }) -join ', ')
}
Set-EnvFileValue $BoxEnv 'EDGE_LAN_IP' $r.lan_ip
Set-EnvFileValue $BoxEnv 'EDGE_LAN_CIDR' $r.lan_cidr
Set-EnvFileValue $BoxEnv 'EDGE_LAN_HOST' $hostValue

ConvertTo-AsciiJson ([ordered]@{ ok = $true; lan_ip = $r.lan_ip; lan_cidr = $r.lan_cidr; lan_host = $hostValue }) | Write-Output
exit 0
