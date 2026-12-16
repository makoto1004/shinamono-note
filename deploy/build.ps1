# 公開用の tar.gz を作る（PC で動かす）。サーバーではビルドしない。
# 使い方：deploy/.env.build に VITE_* の 3 つを書いてから `pwsh deploy/build.ps1`
$ErrorActionPreference = 'Stop'

$deploy = $PSScriptRoot
$root = Split-Path $deploy -Parent
$frontend = Join-Path $root 'frontend'
$backend = Join-Path $root 'backend'
$out = Join-Path $deploy 'out'

# --- .env.build の VITE_* を、このプロセスの環境変数に入れる（値は表示しない）---
# ビルドの守り（check-build-env.mjs）は process.env を見る。Vite も環境変数を .env より優先するので、両方がそろう
$envFile = Join-Path $deploy '.env.build'
if (-not (Test-Path $envFile)) {
    throw "deploy/.env.build がありません。.env.build.example をコピーして値を入れてください"
}
foreach ($line in Get-Content $envFile -Encoding UTF8) {
    $t = $line.Trim()
    if ($t -eq '' -or $t.StartsWith('#')) { continue }
    $i = $t.IndexOf('=')
    if ($i -lt 1) { continue }
    $key = $t.Substring(0, $i).Trim()
    $val = $t.Substring($i + 1).Trim().Trim('"').Trim("'")
    if ($key -like 'VITE_*') { Set-Item -Path "Env:$key" -Value $val }
}

# --- 画面 ---
Push-Location $frontend
try {
    npm run build
    if ($LASTEXITCODE -ne 0) { throw "npm run build に失敗しました" }
} finally { Pop-Location }

# --- 作業用フォルダー ---
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$stage = Join-Path $out "stage-$stamp"
New-Item -ItemType Directory -Force -Path (Join-Path $stage 'migrations') | Out-Null

# --- API（linux/amd64）---
$oldGoos = $env:GOOS; $oldGoarch = $env:GOARCH; $oldCgo = $env:CGO_ENABLED
$env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
Push-Location $backend
try {
    go build -o (Join-Path $stage 'api') .
    if ($LASTEXITCODE -ne 0) { throw "go build に失敗しました" }
} finally {
    Pop-Location
    $env:GOOS = $oldGoos; $env:GOARCH = $oldGoarch; $env:CGO_ENABLED = $oldCgo
}

# --- 画面・設定ファイルを並べる ---
Copy-Item (Join-Path $frontend 'dist') (Join-Path $stage 'web') -Recurse

# サーバー（Linux）で動くファイルは、改行を LF にそろえてコピーする（CRLF の backup.sh は bash で動かない）
function Copy-Lf($from, $to) {
    $text = [System.IO.File]::ReadAllText($from) -replace "`r`n", "`n"
    [System.IO.File]::WriteAllText($to, $text, (New-Object System.Text.UTF8Encoding($false)))
}
Copy-Lf (Join-Path $deploy 'backup.sh') (Join-Path $stage 'backup.sh')
Copy-Lf (Join-Path $deploy 'notify.sh') (Join-Path $stage 'notify.sh')
Copy-Lf (Join-Path $deploy '.dockerignore') (Join-Path $stage '.dockerignore')
Copy-Lf (Join-Path $deploy 'Caddyfile') (Join-Path $stage 'Caddyfile')
Copy-Lf (Join-Path $deploy 'compose.prod.yaml') (Join-Path $stage 'compose.prod.yaml')
Copy-Lf (Join-Path $backend 'Dockerfile') (Join-Path $stage 'backend.Dockerfile')
foreach ($m in '0001_init.sql', '0002_feedback.sql', '0003_stocktake.sql', '0004_stocktake_advice.sql', '0005_product_icon.sql', '0006_feedback3.sql', '0007_purchase_order.sql') {
    Copy-Lf (Join-Path $root "database/migrations/$m") (Join-Path $stage "migrations/$m")
}

# --- tar.gz にまとめる ---
$archive = Join-Path $out "shinamono-$stamp.tar.gz"
& "$env:SystemRoot\System32\tar.exe" -czf $archive -C $stage api web compose.prod.yaml Caddyfile backend.Dockerfile migrations backup.sh notify.sh .dockerignore
if ($LASTEXITCODE -ne 0) { throw "tar に失敗しました" }
Remove-Item $stage -Recurse -Force

$size = [math]::Round((Get-Item $archive).Length / 1MB, 2)
Write-Host "できました：$(Split-Path $archive -Leaf)（$size MB）"
Write-Host $archive
