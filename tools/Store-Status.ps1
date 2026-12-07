<#
.SYNOPSIS
    Reports what the Microsoft Store is serving for Ultimate Guild Roster Helper right now.

.DESCRIPTION
    Read-only. Asks the Store's public display catalog (no key, no sign-in) for
    product 9P66Q2WN643C and prints, per SKU: the package version (taken from
    PackageFullName, e.g. Pmptasty.UltimateGuildRosterHelper_0.1.6.0_x64__...),
    the architectures, the last update time and the "What's new" release notes.

    Use it before telling anyone what version is live: a local build or a git
    commit is not proof of what the Store serves. Copied from CalendarHelper's
    tools/Store-Status.ps1 (2026-12-07), with this app's product id.

.PARAMETER ProductId
    Store product id. Defaults to this app's (appversion.go, storeProductID).

.PARAMETER Market
    Two-letter Store market. Defaults to US.
#>
param(
    [string]$ProductId = '9P66Q2WN643C',
    [string]$Market = 'US'
)

$ErrorActionPreference = 'Stop'

$url = "https://displaycatalog.mp.microsoft.com/v7.0/products?bigIds=$ProductId&market=$Market&languages=en-US&fieldsTemplate=details"
$response = Invoke-RestMethod -Uri $url -UseBasicParsing

if (-not $response.Products -or $response.Products.Count -eq 0) {
    Write-Error "The Store returned no product for $ProductId in market $Market."
    exit 1
}

$product = $response.Products[0]
$title = $product.LocalizedProperties[0].ProductTitle
Write-Output "Product:        $title ($ProductId, market $Market)"
Write-Output "First released: $($product.MarketProperties[0].OriginalReleaseDate)"
Write-Output "Last modified:  $($product.LastModifiedDate)"

foreach ($avail in $product.DisplaySkuAvailabilities) {
    $sku = $avail.Sku
    Write-Output ''
    Write-Output "SKU $($sku.SkuId) ($($sku.SkuType))"
    Write-Output "  Last update:   $($sku.Properties.LastUpdateDate)"
    foreach ($pkg in $sku.Properties.Packages) {
        # PackageFullName is Name_Version_Arch_ResourceId_PublisherHash.
        $parts = $pkg.PackageFullName -split '_'
        $version = if ($parts.Count -ge 2) { $parts[1] } else { '(not in PackageFullName)' }
        Write-Output "  Version:       $version"
        Write-Output "  Package:       $($pkg.PackageFullName) ($($pkg.PackageFormat), $($pkg.Architectures -join ', '))"
    }
    $notes = $sku.LocalizedProperties[0].ReleaseNotes
    if ([string]::IsNullOrWhiteSpace($notes)) { $notes = '(none)' }
    Write-Output "  What's new:    $notes"
}
