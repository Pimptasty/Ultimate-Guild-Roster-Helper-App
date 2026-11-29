<#
.SYNOPSIS
  Builds the MSIX and installs it on THIS PC for testing, before anything goes to the Store.

.DESCRIPTION
  Windows only installs a signed MSIX, and the Store signs the real one on submission. For a local
  test this script:
    1. reads Name, Publisher and Version from app_manifest.xml;
    2. writes bin\test-manifest.xml, a copy whose Version is one revision above what is installed,
       and builds the package from it. Windows refuses to reinstall the same version with new
       contents, and the only other way in is to uninstall first -- which DELETES the app's saved
       settings, exactly what a Store update never does. So every test install is an update in
       place, like the Store's, and the settings survive. app_manifest.xml itself is untouched
       (the Store requires its revision to stay 0);
    3. finds or creates a self-signed code-signing certificate whose subject is the Publisher
       (they must match exactly), in CurrentUser\My;
    4. trusts it in LocalMachine\TrustedPeople -- the only step that needs an elevated session, and
       only the first time for each Publisher;
    5. signs the package with signtool, by thumbprint, so no .pfx or password is ever written;
    6. installs it with Add-AppxPackage as an update.
  Steps follow https://learn.microsoft.com/windows/msix/package/create-certificate-package-signing
  and https://learn.microsoft.com/windows/msix/package/sign-msix-package-guide.
  The run is logged to bin\install-test.log.

.PARAMETER Uninstall
  Removes the test install (and with it the app's saved settings) and the test certificates.
  Needs an elevated session.
#>
param([switch]$Uninstall)

$ErrorActionPreference = 'Stop'
$root     = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..')).Path
$manifest = Join-Path $PSScriptRoot 'app_manifest.xml'
$testMani = Join-Path $root 'bin\test-manifest.xml'
# Its own file, so a test-signed, test-revision build is never mistaken for the
# Store upload (bin\ugrhelperapp-amd64.msix).
$package  = Join-Path $root 'bin\ugrhelperapp-amd64-test.msix'

# An elevated window closes on exit, so the run is kept here for whoever launched it.
Start-Transcript -Path (Join-Path $root 'bin\install-test.log') -Force | Out-Null
trap { Write-Host "FAILED: $_"; Stop-Transcript | Out-Null; break }

[xml]$m    = Get-Content -LiteralPath $manifest -Raw
$publisher = $m.Package.Identity.Publisher
$name      = $m.Package.Identity.Name

$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
    [Security.Principal.WindowsBuiltInRole]::Administrator)
$friendly = 'UGRHelperApp MSIX test signing'

if ($Uninstall) {
    if (-not $isAdmin) { throw 'Run -Uninstall from an elevated PowerShell: removing the trusted test certificate needs administrator rights.' }
    Get-AppxPackage -Name $name | Remove-AppxPackage
    Get-ChildItem Cert:\CurrentUser\My, Cert:\LocalMachine\TrustedPeople |
        Where-Object FriendlyName -eq $friendly | Remove-Item
    Write-Host "Removed the $name test install, its saved settings and its test certificates."
    Stop-Transcript | Out-Null
    return
}

# 2. A version above the installed one, so the install is an update that keeps the app's data.
$version   = [version]$m.Package.Identity.Version
$installed = Get-AppxPackage -Name $name
if ($installed -and [version]$installed.Version -ge $version) {
    $v = [version]$installed.Version
    $version = [version]::new($v.Major, $v.Minor, $v.Build, $v.Revision + 1)
}
$m.Package.Identity.Version = $version.ToString()
$m.Save($testMani)
Write-Host "Building test package version $version"

Push-Location $root
try {
    wails3 task package GOOS=windows FORMAT=msix "MANIFEST=$testMani" "MSIX_OUT=$package"
    if ($LASTEXITCODE -ne 0) { throw "wails3 package failed with exit code $LASTEXITCODE" }
} finally { Pop-Location }

# 3. The signing certificate.
$cert = Get-ChildItem Cert:\CurrentUser\My |
    Where-Object { $_.Subject -eq $publisher -and $_.FriendlyName -eq $friendly -and $_.NotAfter -gt (Get-Date) } |
    Select-Object -First 1
if (-not $cert) {
    $cert = New-SelfSignedCertificate -Type Custom -KeyUsage DigitalSignature -Subject $publisher `
        -FriendlyName $friendly -CertStoreLocation Cert:\CurrentUser\My `
        -TextExtension @('2.5.29.37={text}1.3.6.1.5.5.7.3.3', '2.5.29.19={text}')
    Write-Host "Created test certificate $($cert.Thumbprint) for $publisher"
}

# 4. Trust it, once.
if (-not (Test-Path "Cert:\LocalMachine\TrustedPeople\$($cert.Thumbprint)")) {
    if (-not $isAdmin) { throw "The test certificate for $publisher is not trusted yet. Run this once from an elevated PowerShell to trust it." }
    $store = New-Object Security.Cryptography.X509Certificates.X509Store 'TrustedPeople', 'LocalMachine'
    $store.Open('ReadWrite')
    $store.Add([Security.Cryptography.X509Certificates.X509Certificate2]::new($cert.RawData))
    $store.Close()
    Write-Host 'Trusted the test certificate in LocalMachine\TrustedPeople'
    # Test certificates for an earlier Publisher (the placeholder used before the
    # Partner Center identity) are no longer used: stop trusting them.
    Get-ChildItem Cert:\CurrentUser\My, Cert:\LocalMachine\TrustedPeople |
        Where-Object { $_.FriendlyName -eq $friendly -and $_.Subject -ne $publisher } |
        ForEach-Object { Write-Host "Removed old test certificate for $($_.Subject)"; $_ | Remove-Item }
}

# 5. Sign.
$signtool = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\10.*\x64\signtool.exe" |
    Sort-Object FullName -Descending | Select-Object -First 1
if (-not $signtool) { throw 'signtool.exe not found: install the Windows SDK.' }
& $signtool.FullName sign /fd SHA256 /sha1 $cert.Thumbprint /s My $package
if ($LASTEXITCODE -ne 0) { throw "signtool failed with exit code $LASTEXITCODE" }

# 6. Install as an update: never remove first, which would delete the app's settings.
Add-AppxPackage -Path $package -ForceApplicationShutdown
$installed = Get-AppxPackage -Name $name
if (-not $installed -or [version]$installed.Version -ne $version) {
    throw "Add-AppxPackage returned but $name $version is not what is installed ($($installed.Version))."
}
Write-Host "Installed $($installed.PackageFullName). Start it from the Start menu: Ultimate Guild Roster Helper."
Stop-Transcript | Out-Null
