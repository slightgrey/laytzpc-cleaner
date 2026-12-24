# Signs files with the certificate whose thumbprint is in LAYTZPC_SIGN_THUMBPRINT,
# and checks the result. It fails if there is no certificate.
param([Parameter(Mandatory, ValueFromRemainingArguments)][string[]]$Files)
$ErrorActionPreference = 'Stop'
# By full path, because PowerShell 7 can make the older version look in the wrong place.
Import-Module "$PSHOME\Modules\Microsoft.PowerShell.Security"
$thumbprint = $env:LAYTZPC_SIGN_THUMBPRINT
if ($thumbprint -notmatch '^[0-9A-Fa-f]{40}$') { throw 'Set LAYTZPC_SIGN_THUMBPRINT to the thumbprint of your code signing certificate.' }
$signtool = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\signtool.exe" | Sort-Object { [version]$_.Directory.Parent.Name } | Select-Object -Last 1
if (-not $signtool) { throw 'signtool.exe is missing. Install the Windows SDK.' }
$time = if ($env:LAYTZPC_SIGN_TEST) { @() } else { '/tr', 'http://timestamp.digicert.com', '/td', 'SHA256' }
& $signtool sign /q /sha1 $thumbprint /fd SHA256 @time /d 'LaytzPC Cleaner' @Files
if ($LASTEXITCODE) { throw 'Signing failed.' }
foreach ($file in $Files) {
    $signature = Get-AuthenticodeSignature -LiteralPath $file
    if ($signature.SignerCertificate.Thumbprint -ne $thumbprint) { throw "$file isn't signed with the right certificate." }
    if (-not $env:LAYTZPC_SIGN_TEST -and ($signature.Status -ne 'Valid' -or -not $signature.TimeStamperCertificate)) { throw "Windows doesn't accept the signature of ${file}: $($signature.StatusMessage)" }
}
