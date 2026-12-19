# 在一次性 Windows runner 上准备普通账户。来宾程序和客户端共用该账户。
param([Parameter(Mandatory)][string[]]$Command, [switch]$RedisClient)

$ErrorActionPreference = 'Stop'
if ($env:RUNNER_ENVIRONMENT -ne 'github-hosted') { throw 'Requires a disposable GitHub runner' }
$env:CGO_ENABLED = '0'
go build -tags lxntcheck -o .tmp/lxnt.exe ./cmd/lxnt
if ($LASTEXITCODE) { throw 'LXNT build failed' }

$work = (Resolve-Path .tmp).Path
$gitRoot = Split-Path (Split-Path (Get-Command git.exe).Source)
$start = [Diagnostics.ProcessStartInfo]::new("$gitRoot\usr\bin\bash.exe")
$start.WorkingDirectory = $PWD.Path
$start.UseShellExecute = $false
$start.RedirectStandardOutput = $true
$start.RedirectStandardError = $true
foreach ($arg in $Command) { $start.ArgumentList.Add($arg) }
# 不把 runner 的凭据和用户目录传给测试账户。
$start.Environment.Clear()
foreach ($key in 'SystemRoot', 'WINDIR', 'ComSpec', 'PATHEXT', 'COMPUTERNAME') {
    $start.Environment[$key] = [Environment]::GetEnvironmentVariable($key)
}
$start.Environment['PATH'] = "$gitRoot\usr\bin;$gitRoot\mingw64\bin;$env:PATH"
foreach ($key in 'HOME', 'USERPROFILE', 'TEMP', 'TMP') { $start.Environment[$key] = $work }
$start.Environment['LXNT_CLI'] = '.tmp/lxnt.exe'
if ($RedisClient) {
    go build -o .tmp/redis-client.exe ./test/reference/redis-client.go
    if ($LASTEXITCODE) { throw 'Redis client build failed' }
    $start.Environment['LXNT_REDIS_CLIENT'] = '.tmp/redis-client.exe'
}
$start.Domain = $env:COMPUTERNAME
$start.UserName = 'lxnt-' + [Guid]::NewGuid().ToString('N').Substring(0, 12)
$start.Password = ConvertTo-SecureString ("Aa1!" + [Convert]::ToBase64String([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))) -AsPlainText -Force
$account = New-LocalUser -Name $start.UserName -Password $start.Password
try {
    Add-LocalGroupMember -SID 'S-1-5-32-545' -Member $account
    $start.Environment['LXNT_CHECK_SID'] = $account.SID.Value
    icacls.exe $work /grant "*$($account.SID.Value):(OI)(CI)M"
    if ($LASTEXITCODE) { throw 'Cannot grant access to test directory' }
    $process = [Diagnostics.Process]::Start($start)
    $stdout = $process.StandardOutput.ReadToEndAsync()
    $stderr = $process.StandardError.ReadToEndAsync()
    $process.WaitForExit()
    Write-Host $stdout.Result
    Write-Host $stderr.Result
    if (Test-Path .tmp/token.log) { Get-Content .tmp/token.log }
    if ($process.ExitCode) { throw "Comparison exited $($process.ExitCode)" }
    if (!(Test-Path .tmp/token.log)) { throw 'Missing LXNT token evidence' }
} finally {
    Remove-LocalUser -SID $account.SID
}
