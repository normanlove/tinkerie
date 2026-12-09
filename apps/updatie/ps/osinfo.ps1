# Updatie: gather the facts about this Windows (version, hardware readiness, update settings,
# and which updates Windows Update offers). Changes nothing. Part of Tinkerie, by nrmluvdev.
$ErrorActionPreference = 'SilentlyContinue'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false) } catch { }

$cv = Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
$display = [string]$cv.DisplayVersion
if (-not $display) { $display = [string]$cv.ReleaseId }

$tpm = Get-CimInstance -Namespace 'root\cimv2\Security\MicrosoftTpm' -ClassName Win32_Tpm
$tpmPresent = [bool]$tpm
$tpmSpec = ''
if ($tpm) { $tpmSpec = [string]$tpm.SpecVersion }

$uefi = $false
$secure = $null
try { $secure = [bool](Confirm-SecureBootUEFI -ErrorAction Stop); $uefi = $true } catch { $secure = $null }
if (-not $uefi) {
  # Confirm-SecureBootUEFI throws on BIOS machines; a registry key tells UEFI-without-Secure-Boot apart
  if (Test-Path 'HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\State') { $uefi = $true }
}

$cs = Get-CimInstance Win32_ComputerSystem
$cpu = Get-CimInstance Win32_Processor | Select-Object -First 1
$sysDrive = $env:SystemDrive
$disk = Get-CimInstance Win32_LogicalDisk -Filter ("DeviceID='" + $sysDrive + "'")

$policies = New-Object System.Collections.ArrayList
$keys = @(
  'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate',
  'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU',
  'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\UX\Settings'
)
$names = @('TargetReleaseVersion', 'TargetReleaseVersionInfo', 'ProductVersion', 'DeferFeatureUpdates', 'DeferFeatureUpdatesPeriodInDays',
           'DisableOSUpgrade', 'PauseFeatureUpdatesStartTime', 'PauseFeatureUpdatesEndTime', 'DoNotConnectToWindowsUpdateInternetLocations',
           'WUServer', 'WUStatusServer', 'UseWUServer', 'BranchReadinessLevel')
foreach ($k in $keys) {
  if (-not (Test-Path $k)) { continue }
  $p = Get-ItemProperty -Path $k
  foreach ($n in $names) {
    $v = $p.$n
    if ($null -ne $v -and [string]$v -ne '') {
      [void]$policies.Add([pscustomobject]@{ key = $k; name = $n; value = [string]$v })
    }
  }
}

$services = New-Object System.Collections.ArrayList
foreach ($n in 'wuauserv', 'bits', 'UsoSvc', 'cryptsvc') {
  $s = Get-CimInstance Win32_Service -Filter ("Name='" + $n + "'")
  if ($s) { [void]$services.Add([pscustomobject]@{ name = $n; start = [string]$s.StartMode; status = [string]$s.State }) }
}

$reboot = (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired') -or
          (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending')

$offered = New-Object System.Collections.ArrayList
$searchError = ''
try {
  $session = New-Object -ComObject Microsoft.Update.Session
  $session.ClientApplicationID = 'Updatie'
  $found = $session.CreateUpdateSearcher().Search("IsInstalled=0 and Type='Software' and IsHidden=0")
  foreach ($u in $found.Updates) {
    $isFeature = $false
    foreach ($c in $u.Categories) { if ($c.Name -eq 'Upgrades') { $isFeature = $true } }
    if ($u.Title -match '^Feature update|^Windows 1[01],? version') { $isFeature = $true }
    [void]$offered.Add([pscustomobject]@{
      id = [string]$u.Identity.UpdateID; title = [string]$u.Title
      sizeMB = [math]::Round([double]$u.MaxDownloadSize / 1MB, 0); feature = $isFeature })
  }
} catch { $searchError = [string]$_.Exception.Message }

$arch = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $arch = $env:PROCESSOR_ARCHITEW6432 }

$result = [pscustomobject]@{
  product = [string]$cv.ProductName; displayVersion = $display; build = [string]$cv.CurrentBuildNumber
  ubr = [int]$cv.UBR; edition = [string]$cv.EditionID; arch = [string]$arch
  tpmPresent = $tpmPresent; tpmSpec = $tpmSpec; secureBoot = $secure; uefi = $uefi
  ramGB = [math]::Round([double]$cs.TotalPhysicalMemory / 1GB, 1)
  diskFreeGB = [math]::Round([double]$disk.FreeSpace / 1GB, 1); diskTotalGB = [math]::Round([double]$disk.Size / 1GB, 0)
  cpuName = [string]$cpu.Name; cpuCores = [int]$cpu.NumberOfCores; cpuMHz = [int]$cpu.MaxClockSpeed
  cpu64 = ([int]$cpu.AddressWidth -eq 64); domainJoined = [bool]$cs.PartOfDomain; reboot = [bool]$reboot
  policies = @($policies); services = @($services); offered = @($offered); searchError = $searchError
}
[Console]::Out.Write((ConvertTo-Json -InputObject $result -Depth 5 -Compress))
