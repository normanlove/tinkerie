# Updatie: is this downloaded file really signed by Microsoft? Prints OK or a reason.
param([string]$Path)
$ErrorActionPreference = 'Stop'
try {
  $sig = Get-AuthenticodeSignature -LiteralPath $Path
  if ($sig.Status -ne 'Valid') { Write-Output ('BAD|signature is ' + $sig.Status); exit 0 }
  $subj = [string]$sig.SignerCertificate.Subject
  if ($subj -notmatch 'O=Microsoft Corporation') { Write-Output ('BAD|signed by ' + $subj); exit 0 }
  Write-Output 'OK'
} catch { Write-Output ('BAD|' + $_.Exception.Message) }
