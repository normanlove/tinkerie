# Updatie: list every device Windows knows about, with its driver. Part of Tinkerie, by nrmluvdev.
$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)

$drv = @{}
foreach ($d in (Get-CimInstance Win32_PnPSignedDriver)) {
  if ($d.DeviceID) { $drv[$d.DeviceID] = $d }
}

$list = New-Object System.Collections.ArrayList
foreach ($e in (Get-CimInstance Win32_PnPEntity)) {
  if ($e.Present -eq $false) { continue }
  $d = $drv[$e.PNPDeviceID]
  $date = ''
  if ($d -and $d.DriverDate) { $date = $d.DriverDate.ToString('yyyy-MM-dd') }
  $hw = @()
  if ($e.HardwareID) { $hw = @($e.HardwareID) }
  $maker = $e.Manufacturer
  if (-not $maker -and $d) { $maker = $d.Manufacturer }
  [void]$list.Add([pscustomobject]@{
    id    = [string]$e.PNPDeviceID
    name  = [string]$e.Name
    class = [string]$e.PNPClass
    maker = [string]$maker
    code  = [int]$e.ConfigManagerErrorCode
    ver   = [string]$d.DriverVersion
    date  = [string]$date
    prov  = [string]$d.DriverProviderName
    hwids = $hw
  })
}

$reboot = (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired') -or
          (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending')

$result = [pscustomobject]@{ reboot = [bool]$reboot; devices = @($list) }
[Console]::Out.Write((ConvertTo-Json -InputObject $result -Depth 4 -Compress))
