# データベースの決まり（制約・トリガー）のテストを、一時的な DB で動かす
# 使い方（stock-app で）：pwsh database/run-db-tests.ps1
# このパソコンの PostgreSQL のプログラムで、一時的な DB を別のポート（55434）に作り、終わったら消す
# （Docker・動いている PostgreSQL のサービス・開発用の DB は使わない。パスワードも使わない）
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$pgPort = 55434

$bin = Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\initdb.exe' -ErrorAction SilentlyContinue |
    Sort-Object { [int](Split-Path (Split-Path (Split-Path $_.FullName -Parent) -Parent) -Leaf) } | Select-Object -Last 1
if (-not $bin) { throw 'PostgreSQL のプログラム（initdb.exe）が見つかりません' }
$bin = Split-Path $bin.FullName -Parent
if (Get-NetTCPConnection -State Listen -LocalPort $pgPort -ErrorAction SilentlyContinue) { throw "ポート $pgPort が使われています" }

$work = Join-Path ([IO.Path]::GetTempPath()) ('zaiko-dbtest-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
$data = Join-Path $work 'data'
New-Item -ItemType Directory -Force $work | Out-Null
$env:PGCLIENTENCODING = 'UTF8'

# NOTICE（合格の行）も見えるように、出力をそのまま出す
function Invoke-Psql([string]$database, [string[]]$psqlArgs) {
    & "$bin\psql.exe" -h 127.0.0.1 -p $pgPort -U t -d $database -w -v ON_ERROR_STOP=1 -q @psqlArgs 2>&1 | ForEach-Object { "$_" }
    if ($LASTEXITCODE -ne 0) { throw "psql が失敗しました（$($psqlArgs -join ' ')）" }
}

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

    # 0001 のテストは 0001 だけの DB、0002 のテストは 0001＋0002 の DB で動かす。0001 のテストは 0002 のあとでも動かす
    Invoke-Psql 'postgres' @('-c', 'CREATE DATABASE t1', '-c', 'CREATE DATABASE t2')
    Invoke-Psql 't1' @('-f', "$root/database/migrations/0001_init.sql")
    "== 0001 のテスト（0001 だけ）"; Invoke-Psql 't1' @('-f', "$root/database/tests/0001_constraints_test.sql")
    Invoke-Psql 't2' @('-f', "$root/database/migrations/0001_init.sql", '-f', "$root/database/migrations/0002_feedback.sql")
    "== 0001 のテスト（0002 のあと）"; Invoke-Psql 't2' @('-f', "$root/database/tests/0001_constraints_test.sql")
    "== 0002 のテスト"; Invoke-Psql 't2' @('-f', "$root/database/tests/0002_feedback_test.sql")
    # 0003（棚卸し）を足した DB でも、0001・0002 のテストが通ることを確かめる（2026-12-03）
    Invoke-Psql 'postgres' @('-c', 'CREATE DATABASE t3')
    Invoke-Psql 't3' @('-f', "$root/database/migrations/0001_init.sql", '-f', "$root/database/migrations/0002_feedback.sql", '-f', "$root/database/migrations/0003_stocktake.sql")
    "== 0001 のテスト（0003 のあと）"; Invoke-Psql 't3' @('-f', "$root/database/tests/0001_constraints_test.sql")
    "== 0002 のテスト（0003 のあと）"; Invoke-Psql 't3' @('-f', "$root/database/tests/0002_feedback_test.sql")
    "== 0003 のテスト"; Invoke-Psql 't3' @('-f', "$root/database/tests/0003_stocktake_test.sql")
    # 0004（AI の答えと使用量）を足した DB でも、0001〜0003 のテストが通ることを確かめる（2026-12-04）
    Invoke-Psql 'postgres' @('-c', 'CREATE DATABASE t4')
    Invoke-Psql 't4' @('-f', "$root/database/migrations/0001_init.sql", '-f', "$root/database/migrations/0002_feedback.sql", '-f', "$root/database/migrations/0003_stocktake.sql", '-f', "$root/database/migrations/0004_stocktake_advice.sql")
    foreach ($t in '0001_constraints_test', '0002_feedback_test', '0003_stocktake_test', '0004_stocktake_advice_test') { "== $t（0004 のあと）"; Invoke-Psql 't4' @('-f', "$root/database/tests/$t.sql") }
    # 0005（商品の絵の欄）を足した DB でも、前のテストが通ることを確かめる（2026-12-05。0004 は AI の作業のブランチで使う番号）
    Invoke-Psql 'postgres' @('-c', 'CREATE DATABASE t5')
    Invoke-Psql 't5' @('-f', "$root/database/migrations/0001_init.sql", '-f', "$root/database/migrations/0002_feedback.sql", '-f', "$root/database/migrations/0003_stocktake.sql", '-f', "$root/database/migrations/0004_stocktake_advice.sql", '-f', "$root/database/migrations/0005_product_icon.sql")
    "== 0001 のテスト（0005 のあと）"; Invoke-Psql 't5' @('-f', "$root/database/tests/0001_constraints_test.sql")
    "== 0003 のテスト（0005 のあと）"; Invoke-Psql 't5' @('-f', "$root/database/tests/0003_stocktake_test.sql")
    "== 0005 のテスト"; Invoke-Psql 't5' @('-f', "$root/database/tests/0005_product_icon_test.sql")
    # 0006（破損の種類・記録の値段）を足した DB でも、前のテストが通ることを確かめる（2026-12-07）
    Invoke-Psql 'postgres' @('-c', 'CREATE DATABASE t6')
    Invoke-Psql 't6' @('-f', "$root/database/migrations/0001_init.sql", '-f', "$root/database/migrations/0002_feedback.sql", '-f', "$root/database/migrations/0003_stocktake.sql", '-f', "$root/database/migrations/0004_stocktake_advice.sql", '-f', "$root/database/migrations/0005_product_icon.sql", '-f', "$root/database/migrations/0006_feedback3.sql")
    "== 0001 のテスト（0006 のあと）"; Invoke-Psql 't6' @('-f', "$root/database/tests/0001_constraints_test.sql")
    "== 0003 のテスト（0006 のあと）"; Invoke-Psql 't6' @('-f', "$root/database/tests/0003_stocktake_test.sql")
    "== 0006 のテスト"; Invoke-Psql 't6' @('-f', "$root/database/tests/0006_feedback3_test.sql")
    # 0006 の移行：前の形の記録を入れてから 0006 を流し、値段が入るかを確かめる
    Invoke-Psql 'postgres' @('-c', 'CREATE DATABASE t6m')
    Invoke-Psql 't6m' @('-f', "$root/database/migrations/0001_init.sql", '-f', "$root/database/migrations/0002_feedback.sql", '-f', "$root/database/migrations/0003_stocktake.sql", '-f', "$root/database/migrations/0004_stocktake_advice.sql", '-f', "$root/database/migrations/0005_product_icon.sql", '-f', "$root/database/tests/0006_migration_seed.sql", '-f', "$root/database/migrations/0006_feedback3.sql")
    "== 0006 の移行のテスト"; Invoke-Psql 't6m' @('-f', "$root/database/tests/0006_migration_check.sql")
    # 0007（いつもの発注数・たのんだ数）を足した DB でも、前のテストが通ることを確かめる（2026-12-13）
    Invoke-Psql 'postgres' @('-c', 'CREATE DATABASE t7')
    Invoke-Psql 't7' @('-f', "$root/database/migrations/0001_init.sql", '-f', "$root/database/migrations/0002_feedback.sql", '-f', "$root/database/migrations/0003_stocktake.sql", '-f', "$root/database/migrations/0004_stocktake_advice.sql", '-f', "$root/database/migrations/0005_product_icon.sql", '-f', "$root/database/migrations/0006_feedback3.sql", '-f', "$root/database/migrations/0007_purchase_order.sql")
    "== 0001 のテスト（0007 のあと）"; Invoke-Psql 't7' @('-f', "$root/database/tests/0001_constraints_test.sql")
    "== 0006 のテスト（0007 のあと）"; Invoke-Psql 't7' @('-f', "$root/database/tests/0006_feedback3_test.sql")
    "== 0007 のテスト"; Invoke-Psql 't7' @('-f', "$root/database/tests/0007_purchase_order_test.sql")
    "== 0004 のテスト（0007 のあと）"; Invoke-Psql 't7' @('-f', "$root/database/tests/0004_stocktake_advice_test.sql")
    $code = 0
} finally {
    if ($started) { & "$bin\pg_ctl.exe" stop -D $data -m immediate -w | Out-Null }
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
exit $code
