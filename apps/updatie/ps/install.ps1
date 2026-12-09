# Updatie: download and install chosen drivers from Windows Update, one at a time.
# Needs administrator rights. NEVER restarts the computer: it only reports whether a
# driver wants a restart. Part of Tinkerie, by nrmluvdev.
#
# IdsFile holds one update ID per line. (It used to be JSON, but Windows PowerShell 5.1's
# ConvertFrom-Json hands a JSON list back as ONE object, so every ID got glued together,
# none matched, and nothing was installed.)
param([string]$IdsFile, [string]$CancelFile)
$ErrorActionPreference = 'Stop'
try { [Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false) } catch { }

function Emit($id, $stage, $msg, $reboot) {
  $o = [pscustomobject]@{ id = [string]$id; stage = [string]$stage; message = [string]$msg; reboot = [bool]$reboot }
  [Console]::Out.WriteLine('EVT|' + (ConvertTo-Json -InputObject $o -Compress))
  [Console]::Out.Flush()
}
function Note($text) { Emit '' 'log' $text $false }
function Hex($n) { '0x{0:X8}' -f ([int]$n) }

$ids = @(Get-Content -LiteralPath $IdsFile | ForEach-Object { $_.Trim() } | Where-Object { $_ -ne '' })
Note ('Installer started for ' + $ids.Count + ' driver(s).')

# Windows Update can't install while it is busy or a restart is waiting: say so up front.
foreach ($svc in 'wuauserv', 'bits', 'cryptsvc') {
  try {
    $s = Get-Service -Name $svc -ErrorAction Stop
    if ($s.StartType -eq 'Disabled') { Set-Service -Name $svc -StartupType Manual; Note ("Service $svc was disabled: set to manual.") }
    if ($s.Status -ne 'Running') { Start-Service -Name $svc; Note ("Started service $svc.") }
  } catch { Note ("Service ${svc}: " + $_.Exception.Message) }
}
if ((Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired') -or
    (Test-Path 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending')) {
  Note 'Windows already has a restart waiting. Installs can fail with 0x80240016 until you restart; Updatie will try anyway.'
}

$session = New-Object -ComObject Microsoft.Update.Session
$session.ClientApplicationID = 'Updatie'
$found = $session.CreateUpdateSearcher().Search("IsInstalled=0 and Type='Driver' and IsHidden=0")
$map = @{}
foreach ($u in $found.Updates) { $map[[string]$u.Identity.UpdateID] = $u }
Note ('Windows Update still offers ' + $map.Count + ' driver(s).')

foreach ($id in $ids) {
  if (Test-Path -LiteralPath $CancelFile) { Emit $id 'skipped' 'Stopped before this one.' $false; continue }
  $u = $map[[string]$id]
  if (-not $u) { Emit $id 'skipped' 'Windows Update no longer offers this driver (it may already be installed).' $false; continue }
  try {
    if (-not $u.EulaAccepted) { $u.AcceptEula() }
    $coll = New-Object -ComObject Microsoft.Update.UpdateColl
    [void]$coll.Add($u)
    if (-not $u.IsDownloaded) {
      Emit $id 'downloading' '' $false
      $dl = $session.CreateUpdateDownloader()
      $dl.Updates = $coll
      $dr = $dl.Download()
      if ($dr.ResultCode -ne 2 -and $dr.ResultCode -ne 3) {
        Emit $id 'failed' ('The download failed (Windows Update code ' + $dr.ResultCode + ', ' + (Hex $dr.HResult) + ').') $false
        continue
      }
    }
    Emit $id 'installing' '' $false
    $inst = $session.CreateUpdateInstaller()
    $inst.Updates = $coll
    $inst.AllowSourcePrompts = $false
    try { $inst.ForceQuiet = $true } catch { }
    $ir = $inst.Install()
    $one = $ir.GetUpdateResult(0)
    if ($one.ResultCode -eq 2 -or $one.ResultCode -eq 3) {
      Emit $id 'done' '' ([bool]($one.RebootRequired -or $ir.RebootRequired))
    } else {
      Emit $id 'failed' ('Windows could not install this driver (result ' + $one.ResultCode + ', ' + (Hex $one.HResult) + ').') $false
    }
  } catch {
    $hr = ''
    try { $hr = ' (' + (Hex $_.Exception.HResult) + ')' } catch { }
    Emit $id 'failed' ($_.Exception.Message + $hr) $false
  }
}
Note 'Installer finished.'
