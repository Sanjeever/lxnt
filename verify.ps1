[CmdletBinding(DefaultParameterSetName = 'Verify')]
param(
    [Parameter(ParameterSetName = 'Quick')][switch]$Quick,
    [Parameter(ParameterSetName = 'Verify')][switch]$Full,
    [Parameter(ParameterSetName = 'Verify')][switch]$Benchmark,
    [Parameter(ParameterSetName = 'Verify')][ValidateNotNullOrEmpty()][string]$CompareReference,
    [Parameter(ParameterSetName = 'Refresh', Mandatory)][string]$RefreshReference
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem

function Get-ReferenceInputs($suite) {
    $paths = @("test/reference/$suite.sh")
    if ($suite -eq 'elf') {
        $paths += Get-ChildItem test/fixtures/*.s | ForEach-Object { "test/fixtures/$($_.Name)" }
    } else {
        $paths += 'test/reference/guests.json'
    }
    foreach ($path in $paths) {
        $content = [IO.File]::ReadAllText((Resolve-Path $path).Path).Replace("`r`n", "`n")
        $stream = [IO.MemoryStream]::new([Text.Encoding]::UTF8.GetBytes($content))
        try {
            $hash = (Get-FileHash -InputStream $stream -Algorithm SHA256).Hash.ToLowerInvariant()
            "$hash  $path"
        } finally { $stream.Dispose() }
    }
}

function Test-ReferenceInputs($suite, $directory) {
    $expected = Get-Content -LiteralPath "$directory/inputs.sha256" -Encoding UTF8
    $diff = Compare-Object @(Get-ReferenceInputs $suite) $expected -CaseSensitive
    if ($diff) {
        $diff | ForEach-Object { Write-Host $_.InputObject }
        throw "Stale $suite reference. See docs/testing.md to refresh it from Linux."
    }
}

function Get-ReferenceFiles($directory) {
    Get-ChildItem -LiteralPath $directory -File -Recurse | ForEach-Object {
        $relative = $_.FullName.Substring($directory.Length + 1)
        if ($relative -ne 'build.txt') {
            "$((Get-FileHash -LiteralPath $_.FullName).Hash)  $relative"
        }
    }
}

function Install-TestGuests($directory, $reference) {
    $pins = Get-Content test/reference/guests.json -Raw -Encoding UTF8 | ConvertFrom-Json
    New-Item -ItemType Directory -Force -Path "$directory/alpine" | Out-Null
    $archives = @{ busybox = 'busybox'; alpine = 'root.tar.gz'; redis = 'redis.apk' }
    foreach ($name in 'busybox', 'alpine', 'redis') {
        $pin = $pins.$name
        $path = Join-Path $directory $archives[$name]
        if (!(Test-Path -LiteralPath $path)) {
            Write-Host "Downloading $($pin.url)"
            Invoke-WebRequest -UseBasicParsing -Uri $pin.url -OutFile "$path.part" -TimeoutSec 60
            if ((Get-FileHash "$path.part").Hash -ne $pin.sha256) { throw "Unexpected $name download digest" }
            Move-Item -LiteralPath "$path.part" -Destination $path
        } elseif ((Get-FileHash $path).Hash -ne $pin.sha256) {
            throw "Unexpected cached digest. Remove $path and run again."
        }
    }
    tar.exe -xzf "$directory/root.tar.gz" -C "$directory/alpine" ./bin/busybox ./lib/ld-musl-x86_64.so.1 ./usr/lib/libcrypto.so.3 ./usr/lib/libssl.so.3
    if ($LASTEXITCODE) { throw 'Alpine extraction failed' }
    tar.exe -xzf "$directory/redis.apk" -C "$directory/alpine" usr/bin/redis-server
    if ($LASTEXITCODE) { throw 'Redis extraction failed' }
    $hashes = foreach ($file in 'bin/busybox', 'lib/ld-musl-x86_64.so.1') {
        "$((Get-FileHash "$directory/alpine/$file").Hash.ToLowerInvariant())  $file"
    }
    if (Compare-Object $hashes (Get-Content "$reference/alpine/guests.sha256")) {
        throw 'Alpine guests differ from Linux'
    }
    $redisHashes = foreach ($file in 'usr/bin/redis-server', 'usr/lib/libcrypto.so.3', 'usr/lib/libssl.so.3') {
        "$((Get-FileHash "$directory/alpine/$file").Hash.ToLowerInvariant())  $file"
    }
    if (Compare-Object $redisHashes (Get-Content "$reference/alpine/redis.sha256")) {
        throw 'Redis or OpenSSL differs from Linux'
    }
}

function Invoke-LxntTests {
    $required = @('TestLinuxReference', 'TestReferenceStops', 'TestLinuxFixtures', 'TestCLI',
                  'TestCLI/state', 'TestCLI/bind', 'TestCLI/log-limit', 'TestCLI/port-limit')
    $options = @()
    if ($Full) { $required += 'TestApplications', 'TestApplications/alpine/service', 'TestApplications/alpine/image', 'TestApplications/alpine/lifecycle', 'TestApplications/alpine/volume' } else { $options += '-skip=^TestApplications$' }
    $passed = [Collections.Generic.HashSet[string]]::new()
    go test -json -count=1 @options ./... | ForEach-Object {
        $event = $_ | ConvertFrom-Json
        if ($event.Action -eq 'pass' -and $event.Test) { [void]$passed.Add($event.Test) }
        if ($event.Action -eq 'skip' -and $event.Test) { throw "Skipped $($event.Test)" }
        if ($event.Output -and ($VerbosePreference -eq 'Continue' -or $event.Output -notmatch '^\s*(===|--- PASS)')) {
            Write-Host -NoNewline $event.Output
        }
    }
    if ($LASTEXITCODE) { throw 'Go tests failed' }
    foreach ($file in Get-ChildItem test/fixtures/*.s) {
        if ($file.BaseName -ne 'interpreter') {
            $required += "TestLinuxFixtures/$($file.BaseName)", "TestCLI/$($file.BaseName)"
        }
    }
    if ($Full) {
        foreach ($suite in 'busybox', 'alpine') {
            foreach ($file in Get-ChildItem "$env:LXNT_APPS/$suite/*.status") {
                $required += "TestApplications/$suite/$($file.BaseName)"
            }
        }
    }
    foreach ($test in $required) {
        if (!$passed.Contains($test)) { throw "Missing result for $test" }
    }
    Write-Host "PASS  $(@($passed -like 'TestLinuxFixtures/*').Count) ELF fixtures and CLI"
    if ($Full) {
        Write-Host "PASS  $(@($passed -like 'TestApplications/busybox/*').Count) BusyBox and $(@($passed -like 'TestApplications/alpine/*').Count) Alpine comparisons"
    }
}

Push-Location $PSScriptRoot
$saved = @{}
foreach ($key in 'CGO_ENABLED','LXNT_CLI','LXNT_REFERENCE','LXNT_APPS','LXNT_GUESTS') {
    $saved[$key] = [Environment]::GetEnvironmentVariable($key)
    [Environment]::SetEnvironmentVariable($key, $null)
}
$work = Join-Path $PSScriptRoot ".tmp/verify-$([guid]::NewGuid())"
try {
    $env:CGO_ENABLED = '0'
    if ($Quick) {
        go test '-skip=^(TestLinuxReference|TestReferenceStops|TestLinuxFixtures|TestCLI|TestApplications)$' ./...
        if ($LASTEXITCODE) { throw 'Unit tests failed' }
        return
    }
    $fresh = $CompareReference
    if ($RefreshReference) { $fresh = $RefreshReference }
    if ($fresh) { $fresh = (Resolve-Path -LiteralPath $fresh).Path }
    if ($RefreshReference) {
        $Full = (Test-Path "$fresh/busybox") -or (Test-Path "$fresh/alpine")
    }
    $suites = @('elf')
    if ($Full) { $suites += 'busybox', 'alpine' }
    New-Item -ItemType Directory -Path $work | Out-Null
    $references = if ($fresh) { $fresh } else { $work }
    foreach ($suite in $suites) {
        if (!$RefreshReference -or (Test-Path -LiteralPath "test/reference/$suite.zip")) {
            [IO.Compression.ZipFile]::ExtractToDirectory("$PSScriptRoot/test/reference/$suite.zip", "$work/$suite")
        }
        Test-ReferenceInputs $suite "$references/$suite"
    }
    $env:LXNT_REFERENCE = "$references/elf"
    $env:LXNT_CLI = "$PSScriptRoot/.tmp/lxnt.exe"
    if ($Full) {
        $env:LXNT_GUESTS = "$PSScriptRoot/.tmp/guests"
        $env:LXNT_APPS = $references
        Install-TestGuests $env:LXNT_GUESTS $references
    }
    go build -o $env:LXNT_CLI ./cmd/lxnt
    if ($LASTEXITCODE) { throw 'CLI build failed' }
    Invoke-LxntTests
    if ($Benchmark) {
        go test -run '^$' -bench '^BenchmarkHello$' -benchmem -benchtime 100x -count 1 -timeout 60s ./internal/runner
        if ($LASTEXITCODE) { throw 'Benchmark failed' }
    }
    foreach ($suite in $suites) {
        if (!$fresh) { continue }
        if (Test-Path -LiteralPath "$work/$suite") {
            $diff = Compare-Object @(Get-ReferenceFiles "$work/$suite") @(Get-ReferenceFiles "$fresh/$suite") -CaseSensitive
            if (!$diff) { continue }
            if ($CompareReference) {
                $diff | ForEach-Object { Write-Host $_.InputObject }
                throw "Bundled $suite differs from Linux. See docs/testing.md."
            }
        }
        if ($RefreshReference) {
            [IO.Compression.ZipFile]::CreateFromDirectory("$fresh/$suite", "$work/$suite.zip")
            Move-Item -LiteralPath "$work/$suite.zip" -Destination "test/reference/$suite.zip" -Force
            Write-Host "Updated test/reference/$suite.zip"
        }
    }
} finally {
    foreach ($key in $saved.Keys) { [Environment]::SetEnvironmentVariable($key, $saved[$key]) }
    if (Test-Path -LiteralPath $work) {
        $target = (Resolve-Path -LiteralPath $work).Path
        if ((Split-Path $target) -eq (Join-Path $PSScriptRoot '.tmp')) {
            Remove-Item -LiteralPath $target -Recurse -Force
        }
    }
    Pop-Location
}
