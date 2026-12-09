# Updatie: download and install chosen Windows updates (including a new Windows version) from
# Windows Update, one at a time. Needs administrator rights. NEVER restarts the computer: it only
# reports whether an update wants a restart. IdsFile holds one update ID per line.
# Part of Tinkerie, by nrmluvdev.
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
Note ('Installer started for ' + $ids.Count + ' update(s).')

foreach ($svc in 'wuauserv', 'bits', 'cryptsvc') {
  try {
    $s = Get-Service -Name $svc -ErrorAction Stop
    if ($s.StartType -eq 'Disabled') { Set-Service -Name $svc -StartupType Manual; Note ("Service $svc was disabled: set to manual.") }
    if ($s.Status -ne 'Running') { Start-Service -Name $svc; Note ("Started service $svc.") }
  } catch { Note ("Service ${svc}: " + $_.Exception.Message) }
}

$session = New-Object -ComObject Microsoft.Update.Session
$session.ClientApplicationID = 'Updatie'
$found = $session.CreateUpdateSearcher().Search("IsInstalled=0 and Type='Software' and IsHidden=0")
$map = @{}
foreach ($u in $found.Updates) { $map[[string]$u.Identity.UpdateID] = $u }
Note ('Windows Update offers ' + $map.Count + ' update(s) right now.')

foreach ($id in $ids) {
  if (Test-Path -LiteralPath $CancelFile) { Emit $id 'skipped' 'Stopped before this one.' $false; continue }
  $u = $map[[string]$id]
  if (-not $u) { Emit $id 'skipped' 'Windows Update no longer offers this (it may already be installed).' $false; continue }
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
      Emit $id 'failed' ('Windows could not install this update (result ' + $one.ResultCode + ', ' + (Hex $one.HResult) + ').') $false
    }
  } catch {
    $hr = ''
    try { $hr = ' (' + (Hex $_.Exception.HResult) + ')' } catch { }
    Emit $id 'failed' ($_.Exception.Message + $hr) $false
  }
}
Note 'Installer finished.'
