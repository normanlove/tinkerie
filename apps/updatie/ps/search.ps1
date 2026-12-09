# Updatie: ask Windows Update which driver updates it offers this computer. Installs nothing.
# Part of Tinkerie, by nrmluvdev.
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
try {
  $session = New-Object -ComObject Microsoft.Update.Session
  $session.ClientApplicationID = 'Updatie'
  $found = $session.CreateUpdateSearcher().Search("IsInstalled=0 and Type='Driver' and IsHidden=0")
  $list = New-Object System.Collections.ArrayList
  foreach ($u in $found.Updates) {
    $date = ''
    if ($u.DriverVerDate) { $date = ([datetime]$u.DriverVerDate).ToString('yyyy-MM-dd') }
    [void]$list.Add([pscustomobject]@{
      id    = [string]$u.Identity.UpdateID
      title = [string]$u.Title
      maker = [string]$u.DriverManufacturer
      model = [string]$u.DriverModel
      class = [string]$u.DriverClass
      date  = $date
      size  = [math]::Round([double]$u.MaxDownloadSize / 1MB, 1)
      hwid  = [string]$u.DriverHardwareID
    })
  }
  $result = [pscustomobject]@{ ok = $true; updates = @($list) }
} catch {
  $result = [pscustomobject]@{ ok = $false; error = [string]$_.Exception.Message; updates = @() }
}
[Console]::Out.Write((ConvertTo-Json -InputObject $result -Depth 4 -Compress))
