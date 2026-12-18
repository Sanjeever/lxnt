[CmdletBinding()]
param([Parameter(Mandatory)][string]$Directory)

$ErrorActionPreference = 'Stop'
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
