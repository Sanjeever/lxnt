[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Archive,
    [Parameter(Mandatory)][string]$Layout
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem
$install = Join-Path (Get-Location).Path ".tmp/LXNT portable $([guid]::NewGuid())"
$archivePath = (Resolve-Path -LiteralPath $Archive).Path
$layoutPath = (Resolve-Path -LiteralPath $Layout).Path
$files = 'lxnt.exe', 'LICENSE', 'THIRD-PARTY.txt'
$digest = 'sha256:d68a82180f2cba5d3c92c67a16555defb24a863cca4e54450855f44f6c5676b1'
$state = "$install state"

function Invoke-PortableCli([string]$Arguments, [int]$ExpectedExit = 0) {
    $start = [Diagnostics.ProcessStartInfo]::new()
    $start.FileName = Join-Path $install 'lxnt.exe'
    $start.WorkingDirectory = $layoutPath
    $start.Arguments = $Arguments
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.EnvironmentVariables['PATH'] = ''
    $start.EnvironmentVariables.Remove('LXNT_DIAGNOSTICS')
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $process = [Diagnostics.Process]::Start($start)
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
