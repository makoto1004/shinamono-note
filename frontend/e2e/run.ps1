# 画面の自動の確かめ（e2e）を、本物の API と確かめ専用の DB で動かす
# 使い方（stock-app で）：pwsh frontend/e2e/run.ps1
# 1. このパソコンの PostgreSQL のプログラムで、一時的な DB を別の場所・別のポート（55433）に作る
#    （Docker と、動いている PostgreSQL のサービス・開発用の DB は使わない。パスワードも使わない）
# 2. Go の API を 127.0.0.1:8091 で、Vite を 127.0.0.1:5181 で起動する（ふだんの 8080・5180 と重ならない）
# 3. e2e/check.mjs を動かし、終わったら全部止めて、一時的な DB を消す
# 別のスクリプトを動かすときは、名前を渡す（例：pwsh frontend/e2e/run.ps1 screens.mjs ＝ 資料用の画面の写真。2026-12-05）
# -Built を付けると、ビルドした画面を、Caddyfile の守りのヘッダー（CSP）付きで確かめる。ポートが違うので、付けないほうと同時に動かせる（2026-12-20）
param([string]$Script = 'check.mjs', [switch]$Built)
$ErrorActionPreference = 'Stop'
$root = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$pgPort = if ($Built) { 55434 } else { 55433 }
$apiPort = if ($Built) { 8092 } else { 8091 }
$webPort = if ($Built) { 5182 } else { 5181 }
$db = 'zaiko_e2e'

$bin = Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\initdb.exe' -ErrorAction SilentlyContinue |
    Sort-Object { [int](Split-Path (Split-Path (Split-Path $_.FullName -Parent) -Parent) -Leaf) } | Select-Object -Last 1
if (-not $bin) { throw 'PostgreSQL のプログラム（initdb.exe）が見つかりません' }
$bin = Split-Path $bin.FullName -Parent

foreach ($p in $pgPort, $apiPort, $webPort) {
    if (Get-NetTCPConnection -State Listen -LocalPort $p -ErrorAction SilentlyContinue) { throw "ポート $p が使われています" }
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('zaiko-e2e-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
$data = Join-Path $work 'data'
New-Item -ItemType Directory -Force $work | Out-Null
$exe = Join-Path $env:USERPROFILE "go-tmp\zaiko-e2e-$PID.exe"   # ノートンの除外に入れた場所
$env:PGCLIENTENCODING = 'UTF8'

function Invoke-Psql([string]$database, [string[]]$psqlArgs) {
    & "$bin\psql.exe" -h 127.0.0.1 -p $pgPort -U e2e -d $database -w -v ON_ERROR_STOP=1 -q @psqlArgs | Out-Null
    if ($LASTEXITCODE -ne 0) { throw "psql が失敗しました（$database）" }
}

$api = $null; $vite = $null; $pgStarted = $false; $code = 1
try {
    # このパソコンの中（127.0.0.1）からだけ、架空のデータで使う一時的な DB
    & "$bin\initdb.exe" -D $data -U e2e -A trust -E UTF8 --no-locale --no-sync | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'initdb が失敗しました' }
    # pg_ctl だけが終わるのを待つ（Start-Process -Wait だと、起動した DB が終わるまで戻ってこない）
    $cpsi = [Diagnostics.ProcessStartInfo]::new("$bin\pg_ctl.exe")
    foreach ($a in 'start', '-D', $data, '-w', '-t', '60', '-l', "$work\pg.log", '-o', "-p $pgPort -c listen_addresses=127.0.0.1 -c fsync=off") { $cpsi.ArgumentList.Add($a) }
    $cpsi.UseShellExecute = $false
    $ctl = [Diagnostics.Process]::Start($cpsi)
    if (-not $ctl.WaitForExit(90000)) { $ctl.Kill(); throw '一時的な DB の起動が終わりません' }
    if ($ctl.ExitCode -ne 0) { throw "一時的な DB を起動できません：$(Get-Content "$work\pg.log" -Tail 5 -ErrorAction SilentlyContinue)" }
    $pgStarted = $true
    Invoke-Psql 'postgres' @('-c', "CREATE DATABASE $db")
    Invoke-Psql $db @('-f', "$root/database/migrations/0001_init.sql")
    Invoke-Psql $db @('-f', "$root/database/migrations/0002_feedback.sql")
    Invoke-Psql $db @('-f', "$root/database/migrations/0003_stocktake.sql")
    Invoke-Psql $db @('-f', "$root/database/migrations/0004_stocktake_advice.sql")
    Invoke-Psql $db @('-f', "$root/database/migrations/0005_product_icon.sql")
    Invoke-Psql $db @('-f', "$root/database/migrations/0006_feedback3.sql")
    Invoke-Psql $db @('-f', "$root/database/migrations/0007_purchase_order.sql")
    Invoke-Psql $db @('-f', "$root/database/seed/e2e_data.sql")

    Push-Location "$root/backend"
    try { go build -o $exe .; if ($LASTEXITCODE -ne 0) { throw 'go build が失敗しました' } } finally { Pop-Location }

    $psi = [Diagnostics.ProcessStartInfo]::new($exe)
    $psi.WorkingDirectory = "$root/backend"
    $psi.UseShellExecute = $false
    # 「$db?」と書くと「db?」という名前の変数になるので、${db} と書く
    $psi.Environment['DATABASE_URL'] = "postgres://e2e@127.0.0.1:$pgPort/${db}?sslmode=disable"
    $psi.Environment['API_ADDR'] = "127.0.0.1:$apiPort"
    $psi.Environment['AUTH_MODE'] = 'dev'
    $psi.Environment['DEV_SHOP_ID'] = '1'
    $psi.Environment['DEV_USER_SUB'] = '00000000-0000-4000-8000-000000000001'
    # AI はにせもの（本物の Claude は呼ばない・お金がかからない。2026-12-04）
    $psi.Environment['AI_FAKE'] = '1'
    $api = [Diagnostics.Process]::Start($psi)

    # Vite は node から直接起動する（Start-Process では npx を起動できないため）
    $vpsi = [Diagnostics.ProcessStartInfo]::new('node')
    if ($Built) {
        # 確かめ専用なので、ログインなし（dev）でビルドし、一時フォルダーに出す。公開用のビルド（npm run build）とは別
        Push-Location "$root/frontend"
        $env:VITE_AUTH_MODE = 'dev'
        try { node node_modules/vite/bin/vite.js build --outDir "$work/dist" --logLevel warn; if ($LASTEXITCODE -ne 0) { throw 'vite build が失敗しました' } }
        finally { Remove-Item Env:VITE_AUTH_MODE -ErrorAction SilentlyContinue; Pop-Location }
        $webArgs = "$root/frontend/e2e/built-server.mjs", (Join-Path $work 'dist'), "$webPort", "http://127.0.0.1:$apiPort", "$work\csp.txt"
    } else {
        $webArgs = "$root/frontend/node_modules/vite/bin/vite.js", '--host', '127.0.0.1', '--port', "$webPort", '--strictPort'
    }
    foreach ($a in $webArgs) { $vpsi.ArgumentList.Add($a) }
    $vpsi.WorkingDirectory = "$root/frontend"
    $vpsi.UseShellExecute = $false
    $vpsi.Environment['API_TARGET'] = "http://127.0.0.1:$apiPort"
    $vpsi.Environment['VITE_AUTH_MODE'] = 'dev'
    $vite = [Diagnostics.Process]::Start($vpsi)

    # 両方が返事をするまで待つ
    foreach ($u in "http://127.0.0.1:$apiPort/api/products", "http://127.0.0.1:$webPort/") {
        $ok = $false
        for ($i = 0; $i -lt 60; $i++) {
            try { Invoke-WebRequest $u -TimeoutSec 5 | Out-Null; $ok = $true; break } catch { Start-Sleep 1 }
        }
        if (-not $ok) { throw "$u が起動しませんでした" }
    }

    $env:E2E_BASE = "http://127.0.0.1:$webPort"
    node "$root/frontend/e2e/$Script"
    $code = $LASTEXITCODE
    if (Test-Path "$work\csp.txt") {
        Write-Host 'NG  守り（CSP）に引っかかったもの：'
        Get-Content "$work\csp.txt" | Sort-Object -Unique | Write-Host
        $code = 1
    }
} finally {
    if ($vite) { & taskkill /PID $vite.Id /T /F 2>&1 | Out-Null }
    if ($api -and -not $api.HasExited) { $api.Kill(); $api.WaitForExit() }
    if ($pgStarted) { & "$bin\pg_ctl.exe" stop -D $data -m immediate -w | Out-Null }
    Remove-Item $exe -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
    Remove-Item Env:E2E_BASE -ErrorAction SilentlyContinue
}
exit $code