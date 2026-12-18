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
[IO.Compression.ZipFile]::ExtractToDirectory($archivePath, $install)
try {
    foreach ($file in $files) {
        if (!(Get-Item -LiteralPath (Join-Path $install $file)).Length) { throw "Empty package entry $file" }
    }
    $start = [Diagnostics.ProcessStartInfo]::new()
    $start.FileName = Join-Path $install 'lxnt.exe'
    $start.WorkingDirectory = $layoutPath
    $start.Arguments = 'run --digest sha256:d68a82180f2cba5d3c92c67a16555defb24a863cca4e54450855f44f6c5676b1 .'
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
            throw 'Portable CLI timed out'
        }
        if ($process.ExitCode -ne 28 -or $stdout.Result -cne 'OK' -or $stderr.Result.Length) {
            throw "Portable CLI exit $($process.ExitCode), stdout '$($stdout.Result)', stderr '$($stderr.Result)'"
        }
    } finally {
        $process.Dispose()
    }
} finally {
    foreach ($file in $files) { [IO.File]::Delete((Join-Path $install $file)) }
    [IO.Directory]::Delete($install)
}
if (Test-Path -LiteralPath $install) { throw 'Portable installation remains after removal' }
Write-Host 'PASS  Portable install, OCI exit 28 with empty PATH, uninstall'
