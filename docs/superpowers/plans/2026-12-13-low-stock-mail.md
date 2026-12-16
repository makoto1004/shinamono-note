# 残り少ない商品の毎朝のメール通知　実装計画

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** API のプログラムに `notify` の命令を足し、cron から毎朝 7:00（日本時間）に、まだ発注していない残り少ない商品を仕入れ先ごとにまとめたメールを 1 通送る。

**Architecture:** `/api notify [--dry-run]` は HTTP サーバーを起動せず、DB を読む（loadLowStockMail）→ 文を作る（buildLowStockMail）→ SES の SMTP に STARTTLS で送る（sendMail）、の 3 つに分ける。main() は最初の引数が `notify` のときだけ runNotify に進む。本番は notify.sh を cron から呼ぶ。

**Tech Stack:** Go 標準の net/smtp・mime・crypto/tls、lib/pq、PostgreSQL。テストは `pwsh backend/run-tests.ps1`（一時的な DB）。

**Spec:** docs/superpowers/specs/2026-12-13-low-stock-mail-design.md

## Global Constraints

- 新しい Go の部品（go.mod の require）を足さない。
- 送るのは STARTTLS で暗号化できたときだけ。できなければ送らずにエラー。
- ログ・標準出力に送り先のアドレス・SMTP のパスワードを出さない（件数だけ）。
- 載せる商品：`status = 'active'` かつ在庫 ≤ 発注点 かつ `order_state = 'unordered'`。入荷待ち（`order_state = 'waiting'`）は件数だけ。載せる商品が 0 件なら送らない。
- 仕入れ先のまとめ方：前後の空白を取る・空なら「仕入れ先が未登録」で最後・仕入れ先どうしは Go の文字の順・中は商品コードの順。
- 日付は日本時間（`movement_correct.go` の `jst`）。
- 本物のアドレス・パスワード・ID は、リポジトリ・チャットに書かない。設定は `.env.prod` だけ。
- 改行は、メールの中は CRLF。サーバーで動くファイル（notify.sh）は LF（build.ps1 の Copy-Lf）。

## Review Focus

1. 商品名・仕入れ先に改行（\r・\n）が入っている → メールの 1 行が崩れない（空白に置き換える）。Task 1 のテスト。
2. cron は 22:00 UTC に動く → 件名の日付は日本時間の翌日（12/13 22:00 UTC → 12/14）。Task 1 のテスト。
3. `NOTIFY_SHOP_ID` のお店がない → 送らずにエラー（0 以外で終わる）。Task 2 のテスト。
4. 発注を取り消した商品（order_canceled_at あり）→ 未発注として載る。Task 2 のテスト。
5. SMTP サーバーが STARTTLS を出さない → 送らずにエラー（DATA まで進まない）。Task 3 のテスト。

---

### Task 1: メールの文を作る関数

**Files:**
- Create: `backend/notify_mail.go`
- Test: `backend/notify_mail_test.go`

**Interfaces:**
- Produces:
  - `type lowStockItem struct { Code, Name, Supplier string; Stock, ReorderPoint int }`
  - `type lowStockMail struct { ShopName string; Items []lowStockItem; WaitingCount int; AppURL string; Now time.Time }`
  - `func buildLowStockMail(m lowStockMail) (subject, body string)`（body の改行は "\n"。CRLF にするのは Task 3 の sendMail）
  - `const unregisteredSupplier = "仕入れ先が未登録"`

文の形（設計書の見本どおり。「　」は全角の空白）：

```
件名：【しなものノート】残り少ない商品が {len(Items)} 件あります（{月}/{日}）

{ShopName} さま
（空行）
まだ発注していない、残り少ない商品です。
（空行）
■ {仕入れ先}
・{Name}（{Code}）　在庫 {Stock} ／ 発注点 {ReorderPoint}
…（仕入れ先の間に空行は入れない）
（空行）
入荷待ち（発注済み）：{WaitingCount} 件     ← 0 件でも出す
（空行）
発注書を作る：{AppURL の末尾の / を取ったもの}/orders
```

- [ ] **Step 1: 失敗するテストを書く**（`TestBuildLowStockMail*`）
  - 見本と同じ入力（山なみ茶園 2 件・「山なみ茶園 」の空白・未登録 1 件・入荷待ち 2・AppURL `https://shinamono.mise-register.com/`）で、件名と本文が設計書の見本と 1 字ずつ同じ。
  - `Now = 2026-12-13T22:00:00Z` → 件名に `（12/14）`。
  - 仕入れ先が `"  "` → 未登録の見出しにまとまり、最後に来る。
  - 仕入れ先が `"B社"`・`"A社"` → `■ A社` が先。同じ仕入れ先の中は Code の順（入力の順と逆にして確かめる）。
  - Name が `"豆\r\n深煎り"` → 本文に `・豆 深煎り（` が入り、`\r` を含まない。

- [ ] **Step 2: 失敗を確かめる**
  Run: `pwsh backend/run-tests.ps1 -run TestBuildLowStockMail`
  Expected: FAIL（buildLowStockMail が未定義でビルドエラー）

- [ ] **Step 3: `buildLowStockMail` を書く**（改行は `strings.NewReplacer("\r\n"," ","\r"," ","\n"," ")` で空白に）

- [ ] **Step 4: 通ることを確かめる**
  Run: `pwsh backend/run-tests.ps1 -run TestBuildLowStockMail`
  Expected: ok

- [ ] **Step 5: コミット**
  `git add backend/notify_mail.go backend/notify_mail_test.go` → `git commit -m "メール通知：残り少ない商品のメールの文を作る"`

### Task 2: DB から載せる商品を読む

**Files:**
- Create: `backend/notify_query.go`
- Test: `backend/notify_query_test.go`

**Interfaces:**
- Consumes: Task 1 の `lowStockMail`・`lowStockItem`。products.go の `productColumns`・`scanProduct`（is_low・order_state を DB で計算するもの。二重に書かない）。
- Produces: `func loadLowStockMail(ctx context.Context, db *sql.DB, shopID int64) (lowStockMail, error)`（ShopName・Items・WaitingCount を埋める。AppURL・Now は呼ぶ側）。お店がないときは `errNoShop`（`var errNoShop = errors.New("NOTIFY_SHOP_ID のお店がありません")`）。

- [ ] **Step 1: 失敗するテストを書く**（`TestLoadLowStockMail*`。`clearProducts(t)` と `createProduct` を使う）
  - testShopID の商品：未発注で在庫 ≤ 発注点（載る）、在庫 > 発注点（載らない）、販売終了で在庫 0（載らない）、発注済み（WaitingCount に数える）、発注して取り消した商品（載る）。otherShopID の残り少ない商品（載らない）。→ Items の Code が期待どおり・WaitingCount = 1・ShopName = `テストの小店`。
  - shopID = 999999 → `errors.Is(err, errNoShop)`。

- [ ] **Step 2: 失敗を確かめる**　Run: `pwsh backend/run-tests.ps1 -run TestLoadLowStockMail`　Expected: FAIL（未定義）

- [ ] **Step 3: `loadLowStockMail` を書く**（shops の名前を読む → `SELECT productColumns FROM products WHERE shop_id = $1` を scanProduct で読み、IsLow かつ OrderState で振り分ける）

- [ ] **Step 4: 通ることを確かめる**　Run: 同じ　Expected: ok

- [ ] **Step 5: コミット**　`git commit -m "メール通知：載せる商品と入荷待ちの件数を DB から読む"`

### Task 3: SMTP で送る

**Files:**
- Create: `backend/notify_send.go`
- Test: `backend/notify_send_test.go`

**Interfaces:**
- Produces:
  - `type smtpSettings struct { Host, Port, User, Pass string; TLS *tls.Config }`（TLS が nil なら `&tls.Config{ServerName: Host, MinVersion: tls.VersionTLS12}`。テストでは自前の証明書を信じる設定を渡す）
  - `func buildMessage(from, to, subject, body string, now time.Time) []byte`（ヘッダー：From・To・Subject（`mime.BEncoding.Encode("UTF-8", subject)`）・Date（RFC 1123Z）・MIME-Version: 1.0・Content-Type: text/plain; charset=UTF-8・Content-Transfer-Encoding: base64。本文は "\n" を "\r\n" にしてから base64、76 字で折り返す。改行は CRLF）
  - `func sendMail(s smtpSettings, from, to string, msg []byte) error`（net/smtp で Dial → Hello → `Extension("STARTTLS")` がなければ `errors.New("SMTP サーバーが STARTTLS に対応していないので送りません")` → StartTLS → Auth（PlainAuth）→ Mail → Rcpt → Data → Quit）

- [ ] **Step 1: 失敗するテストを書く**
  - `TestBuildMessage`：Subject が `=?UTF-8?b?` で始まり、`mime.WordDecoder` で戻すと元の件名。本文の base64 を戻すと "\r\n" 区切りの元の本文。
  - `TestSendMailNeedsStartTLS`：テストの中で小さな偽の SMTP サーバー（net.Listen 127.0.0.1:0、EHLO に STARTTLS を出さない）を立てる → sendMail がエラー、サーバーに `DATA` が届いていない。
  - `TestSendMailDelivers`：偽の SMTP サーバーが STARTTLS を出し、テストで作った自己署名の証明書（crypto/x509、127.0.0.1）で TLS に切り替え、AUTH PLAIN・MAIL・RCPT・DATA を受ける → 届いた DATA に件名のヘッダーがあり、RCPT の宛先が渡した to。

- [ ] **Step 2: 失敗を確かめる**　Run: `pwsh backend/run-tests.ps1 -run "TestBuildMessage|TestSendMail"`　Expected: FAIL（未定義）

- [ ] **Step 3: `buildMessage` と `sendMail` を書く**

- [ ] **Step 4: 通ることを確かめる**　Run: 同じ　Expected: ok

- [ ] **Step 5: コミット**　`git commit -m "メール通知：STARTTLS が使えるときだけ SMTP で送る"`

### Task 4: notify の命令と設定

**Files:**
- Create: `backend/notify.go`
- Modify: `backend/main.go`（main() の最初で `len(os.Args) > 1 && os.Args[1] == "notify"` なら notifyMain(os.Args[2:]) を呼んで終わる）
- Test: `backend/notify_test.go`

**Interfaces:**
- Consumes: Task 1〜3 のすべて。
- Produces:
  - `type notifyConfig struct { DatabaseURL string; ShopID int64; To, From, AppURL string; SMTP smtpSettings }`
  - `func loadNotifyConfig(files []string, dryRun bool) (notifyConfig, error)`（.env の読み方は loadConfigFrom と同じ。要るもの：DATABASE_URL・NOTIFY_SHOP_ID（1 以上）・NOTIFY_APP_URL。dryRun でないときはさらに NOTIFY_TO・NOTIFY_FROM・SMTP_HOST・SMTP_PORT・SMTP_USER・SMTP_PASS。足りないときは名前だけを入れたエラー。AUTH_MODE・COGNITO_* は見ない）
  - `func runNotify(ctx context.Context, db *sql.DB, cfg notifyConfig, dryRun bool, now time.Time, out io.Writer, send func(msg []byte) error) error`
    - 0 件 → `送る商品はありません（入荷待ち N 件）` を出して send を呼ばない。
    - dryRun → `件名：…`・空行・本文を out に出し、send を呼ばない。
    - それ以外 → buildMessage を send に渡し、`送りました：N 件` を出す（アドレスは出さない）。
  - `func notifyMain(args []string)`（`--dry-run` 以外の引数はエラー。DB に Ping。失敗は `log.Fatal`＝終わりのコード 1。send は `sendMail(cfg.SMTP, cfg.From, cfg.To, msg)`）

- [ ] **Step 1: 失敗するテストを書く**
  - `TestRunNotifySends`：残り少ない商品 2 件 → send が 1 回、out は `送りました：2 件`、out に cfg.To の文字が入っていない。
  - `TestRunNotifyNothingToSend`：入荷待ちだけ 1 件 → send が 0 回、out に `送る商品はありません（入荷待ち 1 件）`。
  - `TestRunNotifyDryRun`：dryRun → send が 0 回、out に `件名：【しなものノート】` と `発注書を作る：`。
  - `TestRunNotifyNoShop`：ShopID 999999 → エラー・send 0 回。
  - `TestLoadNotifyConfig`：dryRun では SMTP_* なしで通る。dryRun でないとき SMTP_PASS がないと、エラーに `SMTP_PASS` が入り、ほかの値（パスワードなど）は入らない。NOTIFY_SHOP_ID が `0` や `abc` ならエラー。（t.Setenv を使い、files は空）

- [ ] **Step 2: 失敗を確かめる**　Run: `pwsh backend/run-tests.ps1 -run "TestRunNotify|TestLoadNotifyConfig"`　Expected: FAIL（未定義）

- [ ] **Step 3: notify.go を書き、main.go に入り口を足す**

- [ ] **Step 4: 通ることを確かめる**　Run: `pwsh backend/run-tests.ps1`（全部）　Expected: ok

- [ ] **Step 5: コミット**　`git commit -m "メール通知：notify の命令（--dry-run・0 件の日は送らない）"`

### Task 5: 本番で動かす準備と文書

**Files:**
- Create: `deploy/notify.sh`（`cd "$(dirname "$0")"` → `docker compose -f compose.prod.yaml exec -T api /api notify "$@"`。失敗したら `メール通知に失敗しました` を stderr に出して 1 で終わる。成功したら api の出力をそのまま残す。backup.sh と同じ書き方）
- Modify: `deploy/build.ps1`（Copy-Lf で notify.sh をコピーし、tar の一覧に足す）
- Modify: `deploy/.env.prod.example`（設計書の表の名前を、値を空にして足す。SMTP_HOST・SMTP_PORT・NOTIFY_APP_URL は見本の値を入れてよい）
- Modify: `deploy/README.md`（notify.sh の 1 行）
- Modify: `docs/deploy.md`（新しい節：SES の東京リージョンで送り先・送り元のアドレスを確認する／SMTP の送信用の名前とパスワードを作る（まことさんの作業・値はチャットに書かない）／.env.prod に足す → `docker compose -f compose.prod.yaml up -d` で api を作り直す／`bash notify.sh --dry-run` で中身を見る → `bash notify.sh` で 1 通届くのを確かめる／cron に `0 22 * * * bash /home/<ユーザー名>/shinamono/notify.sh >> /home/<ユーザー名>/backups/notify.log 2>&1`／週 1 回の確認に notify.log を足す）
- Modify: `docs/requirements.md`（168 行目の「残り少ない商品の通知」に：メール・毎朝 7:00・0 件の日は送らない・送り先は .env.prod・設計書の場所）

- [ ] **Step 1: notify.sh を書き、構文を確かめる**
  Run: `& 'C:\Program Files\Git\bin\bash.exe' -n deploy/notify.sh`　Expected: 何も出ない（終わりのコード 0）

- [ ] **Step 2: build.ps1・.env.prod.example・README・deploy.md・requirements.md を直す**

- [ ] **Step 3: 全部のテストを流す**
  Run: `pwsh database/run-db-tests.ps1`・`pwsh backend/run-tests.ps1`・`cd frontend; npm test; npx tsc -b; pwsh e2e/run.ps1`　Expected: すべて 0・e2e は「すべて期待どおり」

- [ ] **Step 4: 本物の値が入っていないことを確かめる**
  Run: `git diff main --stat` と、差分を `@` で検索（見本の `<…>` 以外にアドレスがない）

- [ ] **Step 5: コミット**　`git commit -m "メール通知：notify.sh・設定の見本・本番の手順書"`
