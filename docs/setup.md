# 環境構築の手順書（開発用）

この手順で、ほかの人の Windows パソコンでも「しなものノート」を動かせます。
画面（React）・API（Go）・データベース（PostgreSQL）を、すべて自分のパソコンの中で動かします。
ログインは開発用の「ログインなし」（`AUTH_MODE=dev`）です。本番のサーバーへの公開は [deploy.md](deploy.md) を見てください。

コマンドは PowerShell で打ちます。`C:\dev` に置く例で書いています（場所は自由です）。

## 1. 使っている技術とバージョン

2026-12-07 に動くことを確かめ、2026-12-13 に同じ版であることを確かめたバージョンです。

| 分類 | 技術 | バージョン | どこで決まっているか |
| --- | --- | --- | --- |
| 画面 | React（画面の部品を作る仕組み） | 19.3 | `frontend/package.json` |
| 画面 | React Router（画面の切り替え） | 7.18 | `frontend/package.json` |
| 画面 | TypeScript（型のある JavaScript） | 7.0 | `frontend/package.json` |
| 画面 | Vite（開発用のサーバーと組み立て） | 8.3 | `frontend/package.json` |
| API | Go | 1.27.4 | `backend/go.mod` の `go` の行 |
| データベース | PostgreSQL | 17 | `compose.yaml` の `image: postgres:17` |
| 道具 | Node.js / npm | 24.23 / 11.21 | `node -v`・`npm -v` で確かめた値 |
| 道具 | Docker Desktop（データベースを箱に入れて動かす） | 29.10 | `docker --version` で確かめた値 |
| 道具 | Git | 2.56 | `git --version` で確かめた値 |

## 2. 先に入れておくもの

1. **Git**：https://git-scm.com/
2. **Node.js 24**（npm も一緒に入ります）：https://nodejs.org/
3. **Go 1.27.4 以上**：https://go.dev/dl/
4. **PowerShell 7**（`pwsh` のコマンド。7-2 のテストで使う）：https://learn.microsoft.com/ja-jp/powershell/scripting/install/installing-powershell-on-windows
5. **Docker Desktop**：https://www.docker.com/products/docker-desktop/ 。入れたあと起動し、左下が「Engine running」になるまで待ちます。

入ったかどうかは、次のコマンドで確かめます。どれも版の番号が出れば OK です。

```powershell
git --version
node -v
npm -v
go version
pwsh --version
docker --version
```

## 3. ソースコードを取ってくる（clone）

```powershell
cd C:\dev
git clone https://github.com/makoto1004/shinamono-note.git stock-app
cd stock-app
```

リポジトリが非公開のときは、持ち主に招待してもらってから clone します。

## 4. 環境変数（.env）を作る

環境変数は、パスワードなど「コードに書かない設定」です。見本の `.env.example` をコピーして `.env` を作ります。
`.env` は Git に入れません（`.gitignore` 済み）。

```powershell
Copy-Item .env.example .env
notepad .env
```

`.env` の項目：

| 項目 | 入れる値 | 説明 |
| --- | --- | --- |
| `POSTGRES_PASSWORD` | 自分で決めた英数字（例：`devpass1234`） | 開発用のデータベースのパスワード。本番では使いません。`@` `:` `/` などの記号は `DATABASE_URL` でそのまま使えないので、英数字だけにします |
| `POSTGRES_PORT` | `5433`（そのまま） | パソコンからデータベースにつなぐ番号。ほかの PostgreSQL と重なるときだけ変えます |
| `DATABASE_URL` | `postgres://sorosoro:（上のパスワード）@127.0.0.1:5433/sorosoro?sslmode=disable` | API がデータベースにつなぐ先。パスワードと番号を上の 2 つと同じにします |
| `AUTH_MODE` | `dev`（そのまま） | ログインなしの開発用で動かします。**これがないと API が起動しません** |
| `DEV_SHOP_ID` | `1`（そのまま） | 使うお店の番号。見本のデータのお店は 1 です |
| `DEV_USER_SUB` | 見本の値のまま | 「記録した人」として残す仮の ID（秘密ではありません） |

`COGNITO_*` の行は本番だけで使います。開発では `#` を付けたまま（書かない）にします。書いてあると API が止まります。

毎朝のメール通知の設定（`NOTIFY_*`・`SMTP_*`）も本番だけで使います（[deploy.md](deploy.md) の手順 10）。開発では書かなくても、画面と API は動きます。

AI の設定（`ANTHROPIC_API_KEY`）は任意です。書かなければ、AI のボタンを押したときに「今使えません」と出るだけで、ほかは使えます。

画面（`frontend`）の `.env` は、開発では要りません。

## 5. データベースを用意する

### 5-1. データベースを起動する

```powershell
docker compose up -d
docker compose ps
```

`docker compose ps` の `STATUS` が `healthy` になれば起動できています（初回は 10〜30 秒ほどかかります）。

初めて起動したときは、`database/migrations` の SQL（表を作る命令）が番号の順にすべて自動で流れます。
今の番号は `0001`〜`0007` です（`0004` は棚卸しの AI の答えと使用量、`0007` は発注書で使う「いつもの発注数」など）。

### 5-2. 見本のデータを入れる

架空のお店「みどりの小店」の商品と在庫を入れます。1 回だけ流します。

```powershell
docker compose cp database/seed/sample_data.sql db:/tmp/sample_data.sql
docker compose cp database/seed/sample_icons.sql db:/tmp/sample_icons.sql
docker compose exec db psql -U sorosoro -d sorosoro -v ON_ERROR_STOP=1 -f /tmp/sample_data.sql
docker compose exec db psql -U sorosoro -d sorosoro -v ON_ERROR_STOP=1 -f /tmp/sample_icons.sql
```

最後が `COMMIT` や `UPDATE 1` などで終われば入っています。
（ファイルを箱の中にコピーしてから流すのは、PowerShell の `|` でつなぐと日本語が文字化けすることがあるためです）

### うまくいかないとき

- `.env に POSTGRES_PASSWORD を書いてください` と出る：4 章の `.env` を作ったか、`stock-app` のフォルダーで打っているかを確かめます。
- 番号 5433 が使われている：`.env` の `POSTGRES_PORT` と `DATABASE_URL` の番号を両方とも別の番号（例：5434）にします。
- 最初からやり直したい：`docker compose down -v` で箱とデータを消してから、5-1 に戻ります（**データは全部消えます**）。

## 6. 起動する

PowerShell の窓を 2 つ使います。

**窓 1：API（Go）**

```powershell
cd C:\dev\stock-app\backend
go run .
```

`API サーバーを起動しました：http://127.0.0.1:8080` と出れば動いています。初回は部品のダウンロードで 1 分ほどかかります。

**窓 2：画面（React）**

```powershell
cd C:\dev\stock-app\frontend
npm ci
npm run dev
```

`Local: http://localhost:5173/` と出れば動いています。`npm ci` は初回と、部品（`package-lock.json`）が変わったときだけで構いません。
初回は部品の準備で、`ready` と出るまでと、最初に画面が出るまでに 10〜20 秒かかることがあります。白い画面のときは少し待ってから再読み込みします。

止めるときは、それぞれの窓で `Ctrl + C` を押します。データベースは `docker compose stop` で止めます（データは残ります）。

## 7. 動作確認

### 7-1. 画面で確かめる

1. ブラウザーで http://localhost:5173/ を開きます。
2. 上の［ログイン］を押します（開発用なので、パスワードなしで入れます）。
3. 「商品一覧」に、見本の商品（ブレンドコーヒー豆 200g など）が並べば OK です。
4. 続けて、次も確かめられます。
   - ［入出荷］で 1 個出荷（販売）を記録 → 一覧の在庫が 1 減り、［履歴］に残る
   - 同じ商品で破損を記録 → 在庫は減るが、［売上］の画面の販売数は増えない
   - ［売上・粗利］の画面に今月の売上・粗利が出る（売値を入れた商品だけ）
   - ［発注書］で仕入れ先を選ぶ → 残り少ない商品と、メールに貼る文が出る。［選んだ商品を発注済みにする］で、商品一覧の「入荷待ち」に移る
   - ［棚卸し］で数えた数を入れて確定 → 差がある商品の在庫が、その数になる

### 7-2. テストを動かす（任意）

開発用のデータベースは使わず、テスト専用の一時的なデータベースを作って確かめます。
PostgreSQL 17 のプログラム（`psql`・`initdb` など）を `C:\Program Files\PostgreSQL\` に入れておく必要があります（https://www.postgresql.org/download/windows/ 。サービスとして動かさなくても構いません）。

```powershell
cd C:\dev\stock-app
pwsh database/run-db-tests.ps1      # データベースのテスト
pwsh backend/run-tests.ps1          # API のテスト
cd frontend
npx tsc -b                          # 型の確かめ
npm test                            # 画面の部品のテスト
pwsh e2e/run.ps1                    # 画面を自動で操作する確かめ（先に npm install -g playwright と Google Chrome が必要）
```

どれも最後に失敗（`FAIL`・`NG`）が出なければ OK です。

## すでに前の版で動かしている人へ

データベースの箱がもうある場合、新しい SQL は自動では流れません。増えた番号の SQL を、番号の順に 1 回だけ流します（例：`0006_feedback3.sql`・`0007_purchase_order.sql`）。0007 を流したかは、`docker compose exec db psql -U sorosoro -d sorosoro -c "\d products"` で `usual_order_qty` の行が出るかで分かります（出れば流してあります。もう一度流すとエラーになります）。

```powershell
docker compose cp database/migrations/0006_feedback3.sql db:/tmp/0006.sql
docker compose exec db psql -U sorosoro -d sorosoro -v ON_ERROR_STOP=1 -f /tmp/0006.sql
docker compose cp database/migrations/0007_purchase_order.sql db:/tmp/0007.sql
docker compose exec db psql -U sorosoro -d sorosoro -v ON_ERROR_STOP=1 -f /tmp/0007.sql
```

**API を新しくする前に流します**（流さずに新しい API を動かすと、画面が 500 のエラーになります。0006 なら入出荷と売上、0007 なら商品を読むすべての画面）。
