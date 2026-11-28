# API（Go）のテストを、一時的な PostgreSQL で動かす
# 使い方（stock-app で）：pwsh backend/run-tests.ps1 [go test に渡す引数（例：-run TestCorrect）]
# Docker・開発用の DB は使わない。このパソコンの PostgreSQL のプログラムで、別のポート（55435）に一時的な DB を作り、終わったら消す
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$pgPort = 55435

$bin = Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\initdb.exe' -ErrorAction SilentlyContinue |
    Sort-Object { [int](Split-Path (Split-Path (Split-Path $_.FullName -Parent) -Parent) -Leaf) } | Select-Object -Last 1
if (-not $bin) { throw 'PostgreSQL のプログラム（initdb.exe）が見つかりません' }
$bin = Split-Path $bin.FullName -Parent
if (Get-NetTCPConnection -State Listen -LocalPort $pgPort -ErrorAction SilentlyContinue) { throw "ポート $pgPort が使われています" }

$work = Join-Path ([IO.Path]::GetTempPath()) ('zaiko-gotest-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
$data = Join-Path $work 'data'
New-Item -ItemType Directory -Force $work | Out-Null
$started = $false; $code = 1
try {
    & "$bin\initdb.exe" -D $data -U t -A trust -E UTF8 --no-locale --no-sync | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'initdb が失敗しました' }
    $psi = [Diagnostics.ProcessStartInfo]::new("$bin\pg_ctl.exe")
    foreach ($a in 'start', '-D', $data, '-w', '-t', '60', '-l', "$work\pg.log", '-o', "-p $pgPort -c listen_addresses=127.0.0.1 -c fsync=off") { $psi.ArgumentList.Add($a) }
    $psi.UseShellExecute = $false
    $ctl = [Diagnostics.Process]::Start($psi)
    if (-not $ctl.WaitForExit(90000)) { $ctl.Kill(); throw '一時的な DB の起動が終わりません' }
    if ($ctl.ExitCode -ne 0) { throw '一時的な DB を起動できません' }
    $started = $true

    # .env より先に環境変数を決める（godotenv は、すでにある環境変数を上書きしない）
    $env:DATABASE_URL = "postgres://t@127.0.0.1:$pgPort/postgres?sslmode=disable"
    # テストのプログラムは、ノートンの除外に入れた場所で作る
    $env:GOTMPDIR = Join-Path $env:USERPROFILE 'go-tmp'
    New-Item -ItemType Directory -Force $env:GOTMPDIR | Out-Null
    Push-Location "$root/backend"
    try { go test -count=1 @args ./...; $code = $LASTEXITCODE } finally { Pop-Location }
} finally {
    Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
    if ($started) { & "$bin\pg_ctl.exe" stop -D $data -m immediate -w | Out-Null }
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
exit $code
