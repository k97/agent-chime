# `wails3 tool msix --manifest` copies the file unchanged, so fill in what Wails would have templated.
param(
    [Parameter(Mandatory)][string]$Arch,
    [Parameter(Mandatory)][string]$Out,
    [string]$Publisher = ""
)
$ErrorActionPreference = "Stop"

[xml]$manifest = Get-Content -Raw -Encoding UTF8 (Join-Path $PSScriptRoot "app_manifest.xml")
$manifest.Package.Identity.ProcessorArchitecture = switch ($Arch) { "amd64" { "x64" } "386" { "x86" } default { $Arch } }
if ($Publisher) { $manifest.Package.Identity.Publisher = $Publisher }
$manifest.Save($Out)
