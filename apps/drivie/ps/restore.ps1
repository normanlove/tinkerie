# Drivie: make a System Restore point before installing drivers. Part of Tinkerie, by nrmluvdev.
$ErrorActionPreference = 'Stop'
try {
  Checkpoint-Computer -Description 'Drivie: before driver updates' -RestorePointType MODIFY_SETTINGS -WarningAction SilentlyContinue
  'OK'
} catch {
  'ERR|' + $_.Exception.Message
}
