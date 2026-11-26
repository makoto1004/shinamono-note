# 提出用の schema.sql を作る（表を作る SQL と見本のデータを 1 つにまとめる）
# 使い方（stock-app で）：pwsh database/make-schema.ps1
# もとのファイルを直したら、もう一度実行する（backend のテストで、ずれていないかを確かめる）
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$header = @'
-- mise & しなものノート（在庫・商品管理アプリ）のデータベース
-- テーブルを作る SQL と、動作確認用の見本のデータ（架空のお店）をまとめたもの
-- このファイルは database/make-schema.ps1 で作る。直すときは下の 2 つのもとのファイルを直す
--   1. database/migrations/0001_init.sql（テーブル・決まり）
--   2. database/seed/sample_data.sql（見本のデータ）
-- 使い方：空のデータベースで psql -f schema.sql

'@
$parts = @(
    '-- ===== 1. database/migrations/0001_init.sql =====',
    [IO.File]::ReadAllText("$root/database/migrations/0001_init.sql").TrimEnd(),
    '',
    '-- ===== 2. database/seed/sample_data.sql =====',
    [IO.File]::ReadAllText("$root/database/seed/sample_data.sql").TrimEnd(),
    ''
)
$text = ($header + "`n" + ($parts -join "`n")) -replace "`r`n", "`n"
[IO.File]::WriteAllText("$root/schema.sql", $text, [Text.UTF8Encoding]::new($false))
Write-Output "schema.sql を作りました"
