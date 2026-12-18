[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Archive,
    [Parameter(Mandatory)][string]$Layout,
    [string]$Docker
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem
$install = Join-Path (Get-Location).Path ".tmp/LXNT portable $([guid]::NewGuid())"
$archivePath = (Resolve-Path -LiteralPath $Archive).Path
$layoutPath = (Resolve-Path -LiteralPath $Layout).Path
$files = 'lxnt.exe', 'LICENSE', 'THIRD-PARTY.txt'
$digest = 'sha256:d68a82180f2cba5d3c92c67a16555defb24a863cca4e54450855f44f6c5676b1'
$state = "$install state"
$cli = Join-Path $install 'lxnt.exe'

function Start-PortableProcess([string]$Executable, [string]$Arguments) {
    $start = [Diagnostics.ProcessStartInfo]::new()
    $start.FileName = $Executable
    $start.WorkingDirectory = $layoutPath
    $start.Arguments = $Arguments
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.EnvironmentVariables['PATH'] = ''
    foreach ($key in 'LXNT_DIAGNOSTICS', 'DOCKER_HOST', 'DOCKER_CONTEXT', 'DOCKER_API_VERSION', 'DOCKER_TLS_VERIFY', 'DOCKER_TLS', 'DOCKER_CERT_PATH') {
        $start.EnvironmentVariables.Remove($key)
    }
    $start.EnvironmentVariables['DOCKER_CONFIG'] = $install
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    return [Diagnostics.Process]::Start($start)
}

function Invoke-PortableCli([string]$Arguments, [int]$ExpectedExit = 0, [string]$Executable = $cli) {
    $process = Start-PortableProcess $Executable $Arguments
    try {
        $stdout = $process.StandardOutput.ReadToEndAsync()
        $stderr = $process.StandardError.ReadToEndAsync()
        if (!$process.WaitForExit(10000)) {
            $process.Kill()
            $process.WaitForExit()
            throw "Portable CLI timed out running $Arguments"
        }
        if ($process.ExitCode -ne $ExpectedExit -or $stderr.Result.Length) {
            throw "Portable CLI $Arguments exit $($process.ExitCode), stdout '$($stdout.Result)', stderr '$($stderr.Result)'"
        }
        return $stdout.Result
    } finally {
        $process.Dispose()
    }
}

function Test-PortablePipe($Info, [string]$Logs) {
    if ($Info.id -cnotmatch '^[a-f0-9]{64}$' -or $Info.image_id -cnotmatch '^sha256:[a-f0-9]{64}$') {
        throw 'Missing portable service identity'
    }
    $server = Start-PortableProcess $cli "api --pipe --state `"$state`""
    try {
        $errors = $server.StandardError.ReadToEndAsync()
        $line = $server.StandardOutput.ReadLineAsync()
        if (!$line.Wait(10000)) { throw 'Portable pipe startup timed out' }
        $endpoint = $line.Result
        if ($endpoint -cnotmatch '^npipe:////\./pipe/lxnt-[a-f0-9]{32}$') {
            throw "Unexpected portable endpoint '$endpoint'"
        }
        $format = '{{.Id}} {{.Image}} {{.State.ExitCode}}'
        $inspect = Invoke-PortableCli "--host $endpoint container inspect --format `"$format`" $($Info.id)" -Executable $Docker
        if ($inspect.TrimEnd() -cne "$($Info.id) $($Info.image_id) 28") { throw "Unexpected Docker inspect '$inspect'" }
        $output = Invoke-PortableCli "--host $endpoint logs $($Info.id)" -Executable $Docker
        if ($output -cne $Logs) { throw "Unexpected Docker logs '$output'" }
        if ($server.HasExited) { throw "Portable API exited with $($server.ExitCode)" }
    } finally {
        if (!$server.HasExited) { $server.Kill() }
        $server.WaitForExit()
        $server.Dispose()
        if ($errors.Result.Length) { throw "Portable API diagnostics '$($errors.Result)'" }
    }
    Write-Host 'PASS  Portable private pipe, Docker container identity, exit 28 and logs'
}

[IO.Compression.ZipFile]::ExtractToDirectory($archivePath, $install)
try {
    foreach ($file in $files) {
        if (!(Get-Item -LiteralPath (Join-Path $install $file)).Length) { throw "Empty package entry $file" }
    }
    $output = Invoke-PortableCli "run --digest $digest ." 28
    if ($output -cne 'OK') { throw "Unexpected portable output '$output'" }
    try {
        $saved = Invoke-PortableCli "run --state `"$state`" --digest $digest ." 28
        if ($saved -cne $output) { throw "Unexpected service output '$saved'" }
        $raw = Invoke-PortableCli "inspect `"$state`""
        $info = $raw | ConvertFrom-Json
        if ($info.status -cne 'exited' -or $info.exit_code -ne 28 -or $info.digest -cne $digest -or $info.error) {
            throw "Unexpected portable service state $raw"
        }
        $logs = Invoke-PortableCli "logs `"$state`""
        if ($logs -cne $saved) { throw "Unexpected service logs '$logs'" }
        if ($Docker) { Test-PortablePipe $info $logs }
    } finally {
        if (Test-Path -LiteralPath $state) {
            $removed = Invoke-PortableCli "rm `"$state`""
            if ($removed.Length) { throw "Unexpected removal output '$removed'" }
        }
    }
    if (Test-Path -LiteralPath $state) { throw 'Portable service state remains after removal' }
} finally {
    foreach ($file in $files) { [IO.File]::Delete((Join-Path $install $file)) }
    [IO.Directory]::Delete($install)
}
if (Test-Path -LiteralPath $install) { throw 'Portable installation remains after removal' }
Write-Host 'PASS  Portable install, OCI exit 28, inspect, logs, rm with empty PATH, uninstall'
