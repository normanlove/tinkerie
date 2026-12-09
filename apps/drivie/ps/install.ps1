# Drivie: download and install chosen drivers from Windows Update, one at a time.
# Needs administrator rights. NEVER restarts the computer: it only reports whether a
# driver wants a restart. Part of Tinkerie, by nrmluvdev.
param([string]$IdsFile, [string]$CancelFile)
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)

function Emit($id, $stage, $msg, $reboot) {
  $o = [pscustomobject]@{ id = [string]$id; stage = [string]$stage; message = [string]$msg; reboot = [bool]$reboot }
  [Console]::Out.WriteLine('EVT|' + (ConvertTo-Json -InputObject $o -Compress))
  [Console]::Out.Flush()
}

$ids = @(Get-Content -Raw -LiteralPath $IdsFile | ConvertFrom-Json)
$session = New-Object -ComObject Microsoft.Update.Session
$session.ClientApplicationID = 'Drivie'
$found = $session.CreateUpdateSearcher().Search("IsInstalled=0 and Type='Driver' and IsHidden=0")
$map = @{}
foreach ($u in $found.Updates) { $map[[string]$u.Identity.UpdateID] = $u }

foreach ($id in $ids) {
  if (Test-Path -LiteralPath $CancelFile) { Emit $id 'skipped' 'Stopped before this one.' $false; continue }
  $u = $map[[string]$id]
  if (-not $u) { Emit $id 'skipped' 'Windows Update no longer offers this driver.' $false; continue }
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
        Emit $id 'failed' ('The download failed (Windows Update code ' + $dr.ResultCode + ', 0x' + ('{0:X}' -f $dr.HResult) + ').') $false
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
      Emit $id 'failed' ('Windows could not install this driver (code ' + $one.ResultCode + ', 0x' + ('{0:X}' -f $one.HResult) + ').') $false
    }
  } catch {
    Emit $id 'failed' $_.Exception.Message $false
  }
}
