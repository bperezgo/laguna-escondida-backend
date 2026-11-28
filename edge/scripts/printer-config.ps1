<#
  printer-config.ps1 -- the box's ticket printer: which printers it can use, and a test ticket sent
  RAW through the spooler, the same path edge-node prints on. Used by the wizard and set-printer.ps1.

    -List                              one JSON line per usable printer
    -Check -NameHex <hex> [-WidthMm]   validate the choice, print nothing
    -Test  -NameHex <hex> [-WidthMm]   validate, then print the test ticket
    -NoRun                             only define the functions (dot-source it)

  The name travels as 4-hex-digit UTF-16 units, so any printer name survives the command line.
  Exit codes: installer\exit-codes.json (0, 38). On 38, stdout holds {"ok":false,"error"}.
  Saved as UTF-8 with a BOM: Windows PowerShell 5.1 reads a BOM-less script as ANSI.
#>
param([switch]$List, [switch]$Check, [switch]$Test, [switch]$NoRun, [string]$NameHex, [int]$WidthMm = 80)

# 5.1 writes stdout in the OEM code page; the wizard's JsonField decodes \uXXXX.
function ConvertTo-AsciiJson($obj) {
  $json = $obj | ConvertTo-Json -Compress -Depth 3
  [regex]::Replace($json, '[^\x00-\x7F]', { param($m) '\u{0:x4}' -f [int][char]$m.Value })
}

function New-PrinterFailure([string]$msg) { [ordered]@{ ok = $false; error = $msg } }

# Connections are one user's network printers, invisible to edge-node's LocalSystem account.
function Get-UsablePrinters([object[]]$Source) {
  if (-not $PSBoundParameters.ContainsKey('Source')) { $Source = @(Get-Printer -ErrorAction SilentlyContinue) }
  $virtualPorts = @('PORTPROMPT:', 'NUL:', 'SHRFAX:', 'XPSPort:')
  $usable = @($Source | Where-Object {
    "$($_.Type)" -ne 'Connection' -and
      $virtualPorts -notcontains "$($_.PortName)" -and
      "$($_.Name)" -notlike 'OneNote*'
  })
  foreach ($p in ($usable | Sort-Object Name)) {
    [pscustomobject][ordered]@{ name = "$($p.Name)"; driver = "$($p.DriverName)"; port = "$($p.PortName)" }
  }
}

function ConvertTo-NameHex([string]$s) {
  -join ($s.ToCharArray() | ForEach-Object { '{0:X4}' -f [int]$_ })
}

function ConvertFrom-NameHex([string]$hex) {
  if (-not $hex) { return '' }
  if ($hex.Length % 4 -ne 0 -or $hex -notmatch '^[0-9A-Fa-f]+$') { return $null }
  $chars = for ($i = 0; $i -lt $hex.Length; $i += 4) { [char][Convert]::ToInt32($hex.Substring($i, 4), 16) }
  return -join $chars
}

function Get-Cp850 {
  $provider = 'System.Text.CodePagesEncodingProvider' -as [type]
  if ($provider) { [Text.Encoding]::RegisterProvider($provider::Instance) }
  return [Text.Encoding]::GetEncoding(850)
}

function New-TestTicket([string]$Name, [int]$WidthMm, [datetime]$Now) {
  $width = 48
  if ($WidthMm -eq 58) { $width = 32 }
  $lines = @(
    'KUENTA',
    ('Prueba de impresi' + [char]0x00F3 + 'n'),
    "Impresora: $Name",
    "Papel: $WidthMm mm ($width caracteres)",
    ('-' * $width),
    ('1234567890' * 5).Substring(0, $width),
    ('Si la l' + [char]0x00ED + 'nea de n' + [char]0x00FA + 'meros se ve completa,'),
    'el ancho de papel es correcto.',
    $Now.ToString('yyyy-MM-dd HH:mm')
  )
  $cp850 = Get-Cp850
  $bytes = New-Object System.Collections.Generic.List[byte]
  # The preamble edge-node's renderer sends: init, cancel Kanji, USA charset, CP850.
  $bytes.AddRange([byte[]](0x1B, 0x40, 0x1C, 0x2E, 0x1B, 0x52, 0x00, 0x1B, 0x74, 0x02))
  foreach ($l in $lines) { $bytes.AddRange($cp850.GetBytes($l)); $bytes.Add(0x0A) }
  $bytes.AddRange([byte[]](0x1B, 0x64, 0x03, 0x1D, 0x56, 0x01))
  return , $bytes.ToArray()
}

function Send-RawToPrinter([string]$Name, [byte[]]$Bytes) {
  if (-not ('KuentaRawPrinter' -as [type])) {
    Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class KuentaRawPrinter {
  [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
  public class DOC_INFO_1 { public string pDocName; public string pOutputFile; public string pDataType; }
  [DllImport("winspool.drv", CharSet = CharSet.Unicode, SetLastError = true)]
  static extern bool OpenPrinterW(string name, out IntPtr h, IntPtr defaults);
  [DllImport("winspool.drv", CharSet = CharSet.Unicode, SetLastError = true)]
  static extern int StartDocPrinterW(IntPtr h, int level, [In] DOC_INFO_1 di);
  [DllImport("winspool.drv", SetLastError = true)] static extern bool StartPagePrinter(IntPtr h);
  [DllImport("winspool.drv", SetLastError = true)] static extern bool WritePrinter(IntPtr h, byte[] buf, int len, out int written);
  [DllImport("winspool.drv", SetLastError = true)] static extern bool EndPagePrinter(IntPtr h);
  [DllImport("winspool.drv", SetLastError = true)] static extern bool EndDocPrinter(IntPtr h);
  [DllImport("winspool.drv", SetLastError = true)] static extern bool ClosePrinter(IntPtr h);
  // Returns 0, or the Win32 error of the first failed call.
  public static int Send(string name, byte[] bytes) {
    IntPtr h;
    if (!OpenPrinterW(name, out h, IntPtr.Zero)) return Marshal.GetLastWin32Error();
    int err = 0;
    try {
      DOC_INFO_1 di = new DOC_INFO_1();
      di.pDocName = "Kuenta prueba"; di.pDataType = "RAW";
      if (StartDocPrinterW(h, 1, di) == 0) return Marshal.GetLastWin32Error();
      try {
        if (!StartPagePrinter(h)) return Marshal.GetLastWin32Error();
        int written;
        if (!WritePrinter(h, bytes, bytes.Length, out written)) err = Marshal.GetLastWin32Error();
        else if (written != bytes.Length) err = 1784;
        EndPagePrinter(h);
      } finally { EndDocPrinter(h); }
    } finally { ClosePrinter(h); }
    return err;
  }
}
'@
  }
  $code = [KuentaRawPrinter]::Send($Name, $Bytes)
  if ($code -ne 0) { throw "No se pudo imprimir en $Name (error $code)." }
}

# The first three checks of -Test; $null means the choice is valid.
function Test-PrinterChoice([string]$NameHex, [int]$WidthMm) {
  $name = ConvertFrom-NameHex $NameHex
  if (-not $name) { return New-PrinterFailure 'Elija una impresora.' }
  if (-not (@(Get-UsablePrinters) | Where-Object { $_.name -eq $name })) {
    return New-PrinterFailure ("La impresora $name no est" + [char]0x00E1 + ' instalada en este equipo.')
  }
  if ($WidthMm -ne 80 -and $WidthMm -ne 58) { return New-PrinterFailure 'El ancho de papel debe ser 80 o 58 mm.' }
  return $null
}

if ($NoRun) { return }

if ($List) {
  foreach ($p in @(Get-UsablePrinters)) { ConvertTo-AsciiJson $p | Write-Output }
  exit 0
}

if ($Check -or $Test) {
  $r = Test-PrinterChoice $NameHex $WidthMm
  if (-not $r -and $Test) {
    $name = ConvertFrom-NameHex $NameHex
    try { Send-RawToPrinter $name (New-TestTicket $name $WidthMm (Get-Date)) }
    catch { $r = New-PrinterFailure $_.Exception.Message }
  }
  if ($r) { ConvertTo-AsciiJson $r | Write-Output; exit 38 }
  ConvertTo-AsciiJson ([ordered]@{ ok = $true }) | Write-Output
  exit 0
}

ConvertTo-AsciiJson (New-PrinterFailure 'use -List, -Check or -Test') | Write-Output
exit 38
