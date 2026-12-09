# Updatie: remove one setting that holds Windows version updates back. It first saves the
# key to a .reg file so the change can be undone by double-clicking that file.
# Usage: osfix.ps1 -Action reg -Key <HKLM:\...> -Names <a,b,c> -BackupDir <dir>
#        osfix.ps1 -Action svc -Name <service>
# Part of Tinkerie, by nrmluvdev.
param([string]$Action, [string]$Key, [string]$Names, [string]$Name, [string]$BackupDir)
$ErrorActionPreference = 'Stop'

if ($Action -eq 'reg') {
  if (-not (Test-Path -LiteralPath $Key)) { Write-Output 'Already gone.'; exit 0 }
  New-Item -ItemType Directory -Force -Path $BackupDir | Out-Null
  $stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
  $leaf = ($Key -replace '[:\\]', '_')
  $file = Join-Path $BackupDir ("backup-$stamp-$leaf.reg")
  $native = $Key -replace '^HKLM:', 'HKEY_LOCAL_MACHINE'
  & reg.exe export $native $file /y | Out-Null
  foreach ($n in ($Names -split ',')) {
    $n = $n.Trim()
    if ($n -eq '') { continue }
    if ($null -ne (Get-ItemProperty -LiteralPath $Key -Name $n -ErrorAction SilentlyContinue).$n) {
      Remove-ItemProperty -LiteralPath $Key -Name $n -ErrorAction Stop
      Write-Output ("Removed $n")
    }
  }
  Write-Output ("Backup saved: $file")
  exit 0
}
if ($Action -eq 'svc') {
  Set-Service -Name $Name -StartupType Manual
  if ($Name -ne 'UsoSvc') { Start-Service -Name $Name -ErrorAction SilentlyContinue }
  Write-Output ("Service $Name set to manual.")
  exit 0
}
throw "Unknown action $Action"
