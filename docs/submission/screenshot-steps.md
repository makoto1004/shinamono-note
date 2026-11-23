# 提出用の画面写真の撮り方（課題 2）

- 作成日：2026-11-23
- 撮るのは 3 枚。2・3 枚目はログイン（Cognito）を付ける前に撮る
- 写す前に：パスワード・.env の中身が画面に出ていないか確かめる。見本のデータは架空のお店（みどりの小店）

## 準備（毎回）

1. Docker Desktop を開き、左下が「Engine running」（緑）になるまで待つ
2. VS Code で「ターミナル」→「新しいターミナル」を開き、データベースを起動する

```powershell
cd C:\dev\stock-app
docker compose up -d
```

## 1 枚目：外部キーの設定（psql の \d）

このアプリのデータベースは Docker の中で動いている（ポート 5433）。そのため、psql は Docker の中のものを使う。

```powershell
cd C:\dev\stock-app
docker compose exec db psql -U sorosoro -d sorosoro
```

つながったら、次を打つ。

```
\dt
\d stock_movements
```

- `\d stock_movements` の下のほうの「Foreign-key constraints:」に、`REFERENCES products(id, shop_id)` と `REFERENCES movement_kinds(code)` が出ている画面を撮る
- 長くて入りきらないときは Space で続き、q で終わる。終わったら `\q` で出る

## 2 枚目：GET で JSON が返ってきた画面

**ターミナル 1（サーバー用）**：起動したままにする

```powershell
cd C:\dev\stock-app\backend
go run .
```

「API サーバーを起動しました：http://127.0.0.1:8080」と出たら起動できている。Windows のファイアウォールの確認が出たら「プライベート ネットワーク」だけを許可する。

**ターミナル 2（確かめる用）**：右上の「＋」でもう 1 つ開く

```powershell
curl.exe "http://localhost:8080/api/products?q=CF"
```

- 商品コードに CF が入る商品（コーヒー豆 2 件）の JSON が返ってきた画面を撮る（`?q=CF` は、写真を見やすくするための絞り込み）
- 全部を見るときは `curl.exe http://localhost:8080/api/products`

## 3 枚目：追加したデータが一覧に出た画面

**ターミナル 2** で、商品を 1 つ追加する。PowerShell の版で書き方が違うので、先に `$PSVersionTable.PSVersion` を打って版を確かめる。

**7 以上（このパソコンの pwsh は 7.6）**：`\` を付けない（付けると `\` がそのまま送られ、「送られた内容を読めませんでした」になる）

```powershell
curl.exe -X POST http://localhost:8080/api/products -H "Content-Type: application/json" -d '{"code":"CF-003","name":"深煎りコーヒー豆 200g","initial_stock":12,"reorder_point":5,"supplier":"みどり珈琲焙煎所","cost_price":820}'
```

**5.1（Windows PowerShell）**：教材のとおり、`"` の前に `\` を付ける

```powershell
curl.exe -X POST http://localhost:8080/api/products -H "Content-Type: application/json" -d '{\"code\":\"CF-003\",\"name\":\"深煎りコーヒー豆 200g\",\"initial_stock\":12,\"reorder_point\":5,\"supplier\":\"みどり珈琲焙煎所\",\"cost_price\":820}'
```

- 追加した商品の JSON が返ってくる（"id" が付いている）
- もう一度一覧を取り、CF-003 が入っている画面を撮る

```powershell
curl.exe "http://localhost:8080/api/products?q=CF"
```

- 同じ商品コードでもう一度送ると、`"code":"DUPLICATE_CODE"` のエラーになる（安全にする工夫の説明に使える）
- 履歴の API では、記録に商品名をつないで（JOIN）返す：`curl.exe "http://localhost:8080/api/stock-movements?limit=3"`

## 終わったら

- ターミナル 1 で Ctrl + C を押す。「API サーバーを止めました」と出れば、ポート 8080 は空いている
- 写真は 1 枚 10MB まで
