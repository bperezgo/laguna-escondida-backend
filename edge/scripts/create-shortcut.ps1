<#
  create-shortcut.ps1 -- "Kuenta" on the all-users desktop and Start menu, opening the POS in
  its own window (Edge app mode), at the address the rest of the restaurant uses: https://<name>
  when the box's local name resolves to its IP, otherwise https://<ip>. Only without env\box.env
  does it fall back to http://localhost:3000. Without Edge it is a .url to the same address.
  Run elevated (all-users locations); set-lan-ip.ps1 and every install rebuild it.
#>
[CmdletBinding()]
param(
  [string] $Root,
  [string] $Url,
  # Tests point this at a missing key to exercise the fallback.
  [string] $EdgeRegistryKey = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\msedge.exe',
  [string] $DesktopDir  = [Environment]::GetFolderPath('CommonDesktopDirectory'),
  [string] $StartMenuDir = [Environment]::GetFolderPath('CommonPrograms')
)
$ErrorActionPreference = 'Stop'
# Windows PowerShell 5.1 leaves $PSScriptRoot empty in param() defaults.
if (-not $Root) { $Root = Split-Path -Parent $PSScriptRoot }
$icon = Join-Path $Root 'installer\kuenta.ico'
if (-not $Url) {
  $boxEnv = Join-Path $Root 'env\box.env'
  $Url = 'http://localhost:3000'
  if (Test-Path $boxEnv) {
    $vals = @{}
    foreach ($l in Get-Content $boxEnv) { if ($l -match '^\s*([A-Z_]+)\s*=(.*)$') { $vals[$Matches[1]] = $Matches[2].Trim() } }
    $ip = $vals['EDGE_LAN_IP']; $name = "$($vals['EDGE_LAN_HOST'])".Split(',')[0].Trim()
    if ($ip) { $Url = "https://$ip" }
    # Reads the hosts file and DNS alike; until the gateway knows the name, the IP is used.
    if ($ip -and $name) {
      try { if (@([Net.Dns]::GetHostAddresses($name) | ForEach-Object { $_.IPAddressToString }) -contains $ip) { $Url = "https://$name" } } catch {}
    }
  }
}
$edge = $null
try { $edge = (Get-ItemProperty -Path $EdgeRegistryKey -ErrorAction Stop).'(default)' } catch {}
if ($edge -and -not (Test-Path $edge)) { $edge = $null }

foreach ($dir in $DesktopDir, $StartMenuDir) {
  New-Item -ItemType Directory -Force -Path $dir | Out-Null
  foreach ($stale in 'Kuenta.lnk', 'Kuenta.url') { Remove-Item (Join-Path $dir $stale) -Force -ErrorAction SilentlyContinue }
  if ($edge) {
    $sh = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path $dir 'Kuenta.lnk'))
    $sh.TargetPath = $edge
    $sh.Arguments = "--app=$Url"
    $sh.IconLocation = "$icon,0"
    $sh.Description = 'Kuenta'
    $sh.Save()
  } else {
    Set-Content (Join-Path $dir 'Kuenta.url') -Encoding ascii -Value @('[InternetShortcut]', "URL=$Url", "IconFile=$icon", 'IconIndex=0')
  }
}
Write-Host "shortcut: $(if ($edge) { "Edge app mode ($edge)" } else { 'default browser (.url)' }) -> $Url"
