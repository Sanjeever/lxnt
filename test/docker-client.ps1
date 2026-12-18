[CmdletBinding()]
param([Parameter(Mandatory)][string]$Directory, [switch]$Compose)

$ErrorActionPreference = 'Stop'
if ($Compose) {
    $plugin = Join-Path $Directory 'compose-2.40.1/docker-compose.exe'
    $url = 'https://github.com/docker/compose/releases/download/v2.40.1/docker-compose-windows-x86_64.exe'
    $hash = 'bb701f3e71d27fd445581149a0d7f063df88e07b4038c80ba9c56d528e7c840e'
    if (!(Test-Path -LiteralPath $plugin)) {
        New-Item -ItemType Directory -Force -Path (Split-Path $plugin) | Out-Null
        Write-Host "Downloading $url"
        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile "$plugin.part" -TimeoutSec 120
        if ((Get-FileHash "$plugin.part").Hash -ne $hash) { throw 'Unexpected Compose digest' }
        Move-Item -LiteralPath "$plugin.part" -Destination $plugin
    } elseif ((Get-FileHash $plugin).Hash -ne $hash) {
        throw 'Unexpected cached Compose digest'
    }
    return (Resolve-Path -LiteralPath $plugin).Path
}
$archive = Join-Path $Directory 'docker-27.5.1.zip'
$url = 'https://download.docker.com/win/static/stable/x86_64/docker-27.5.1.zip'
$hash = 'a573be076030c8babe34ffcd89c7ad6e720cfb4f876a0f8412dba7ecdd368926'
if (!(Test-Path -LiteralPath $archive)) {
    New-Item -ItemType Directory -Force -Path $Directory | Out-Null
    Write-Host "Downloading $url"
    Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile "$archive.part" -TimeoutSec 120
    if ((Get-FileHash "$archive.part").Hash -ne $hash) { throw 'Unexpected Docker client archive digest' }
    Move-Item -LiteralPath "$archive.part" -Destination $archive
} elseif ((Get-FileHash $archive).Hash -ne $hash) {
    throw 'Unexpected cached Docker client archive digest'
}
tar.exe -xf $archive -C $Directory docker/docker.exe
if ($LASTEXITCODE) { throw 'Docker client extraction failed' }
$client = Join-Path $Directory 'docker/docker.exe'
if ((Get-FileHash $client).Hash -ne 'cfd233e3365869970c6941bdc19c5c71f451abe23fe476dca860fa5887337473') {
    throw 'Unexpected Docker client digest'
}
return (Resolve-Path -LiteralPath $client).Path
