# 棚卸しと差異の記録 実装計画

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 月末に全部の商品を数え、ズレのある商品の在庫を数えた数に合わせ、ズレとロスの金額を「回」ごとに残す（S10・S11）。

**Architecture:** DB に種類 `count`（direction 0）と表 `stocktakes`・`stocktake_items` を足す（0003）。Go に `POST/GET /api/stocktakes` を足し、確定は 1 つのトランザクションで商品を番号順にロックして記録する。画面は S10 で数を入れ、確認の画面を経て確定し、S11 で回ごとに見る。履歴・CSV は `stocktake_items` をつないでズレを出す。

**Tech Stack:** PostgreSQL 17・Go 1.27（`net/http`・`database/sql`）・React 19 + TypeScript + Vite・react-router-dom 7・e2e は Playwright（`pwsh frontend/e2e/run.ps1`）。

**Spec:** `docs/superpowers/specs/2026-12-03-stocktake-design.md`（ea7473d）

## Global Constraints

- コメント・画面の文言・コミットメッセージ・資料は日本語。
- 記録の表（`stock_movements`・`stocktakes`・`stocktake_items`）は追加だけ。直さない・消さない（トリガーで止める）。
- ズレ ＝ 数えた数 − **見ていた**帳簿の数。ズレ 0 の商品は記録しない・帳簿を確かめない（`counted_count` にだけ数える）。
- ズレのある商品で、見ていた帳簿 ≠ 今の在庫 → 何も記録せず 409。販売終了・ほかのお店・同じ商品 2 回・数の形が違う → 何も記録せず 422。
- ズレの金額 ＝ ズレ × その時の仕入れ価格（なければ空）。ロスの合計は仕入れ価格のある商品だけを足す（増えた分も足す）。
- 棚卸しの記録は訂正できない（DB・API・画面のすべてで）。発注済みの印は棚卸しで外さない。売上・粗利は変わらない。
- 棚卸しの日：日本時間の今日から 31 日前まで（まとめて出荷と同じ文）。ロスの月と表示に使う。在庫は確定時点で置きかえる。
- 数の欄：0〜999,999 の整数。全角・カンマも読む（既存の `parseCount`）。原因のメモは 100 文字まで、回のメモは 200 文字まで。
- 文言（このとおり）：［確かめる］［棚卸しを確定する］［戻って直す］、「数えた数を入れてください」、「数えていない商品が N 件あります（在庫は変えません）」、「入れた数は保存されていません。離れますか？」、「在庫が変わりました。もう一度数えてください」、「棚卸しを記録しました」、「ズレはありませんでした」、「（棚卸しを含む）」、メニュー「棚卸し」。
- 既存のテスト（`pwsh backend/run-tests.ps1`・`pwsh database/run-db-tests.ps1`・`cd frontend; npm test; npm run lint; npx tsc -b`・`pwsh frontend/e2e/run.ps1` の 103 項目）は全部通ったままにする。
- `git add -A` は使わない。ブランチ `feature/stocktake`。リモートはない（プッシュしない）。`.env` は開かない。

## Review Focus

1. 数えている間に、ズレのある商品が出荷された → 409 で何も記録されず、画面はその行の帳簿を新しくして「在庫が変わりました。もう一度数えてください」。Task 2 のテストと Task 3 の e2e。
2. ズレのない商品だけが数えている間に動いた → 止めずに記録できる（その商品は記録しない）。Task 2 のテスト。
3. 仕入れ価格のない商品にズレ → 金額は空、合計に入らず、「仕入れ価格がない商品 N 件は入っていません」。Task 2・3。
4. 棚卸しの行に［訂正］が出ない・API で訂正しようとしても 422/409 で止まる・DB でも止まる。Task 1・2・3。
5. 入れた数があるまま、メニューで別の画面へ移る・再読み込みする → 確認が出る（キャンセルすれば数は残る）。Task 3 の e2e。

---

### Task 1: DB（0003_stocktake.sql）

**Files:**
- Create: `database/migrations/0003_stocktake.sql`、`database/tests/0003_stocktake_test.sql`
- Modify: `database/run-db-tests.ps1`（0001＋0002＋0003 の DB で 0001・0002・0003 のテスト）、`backend/main_test.go`（`migrationFiles` に 0003）、`frontend/e2e/run.ps1`（0003 を流す）、`deploy/build.ps1`（0003 を tar に入れる）、`docs/deploy.md`（9 章：既存のサーバーでは 0003 を手で流す、の例に 0003 の名前）、`docs/database.md`

**Interfaces:**
- Produces（Task 2 が使う）：
  - `movement_kinds` に `('count', '棚卸し', 0)`
  - `stocktakes(id BIGINT identity PK, shop_id BIGINT NOT NULL REFERENCES shops, business_date DATE NOT NULL, counted_count INTEGER NOT NULL >= 0, diff_count INTEGER NOT NULL >= 0, loss_total BIGINT NOT NULL, missing_cost_count INTEGER NOT NULL >= 0, note VARCHAR(200), created_by UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now())`、`UNIQUE (id, shop_id)`
  - `stocktake_items(id BIGINT identity PK, stocktake_id BIGINT NOT NULL, shop_id BIGINT NOT NULL, product_id BIGINT NOT NULL, book_stock INTEGER NOT NULL >= 0, counted INTEGER NOT NULL 0〜999999, diff INTEGER NOT NULL <> 0 かつ = counted − book_stock, cost_price INTEGER, diff_value BIGINT（cost_price が空なら空、あれば diff × cost_price）, note VARCHAR(100), movement_id BIGINT NOT NULL UNIQUE)`。`FOREIGN KEY (stocktake_id, shop_id) REFERENCES stocktakes (id, shop_id)`、`FOREIGN KEY (product_id, shop_id) REFERENCES products (id, shop_id)`、`FOREIGN KEY (movement_id) REFERENCES stock_movements (id)`、`UNIQUE (stocktake_id, product_id)`
  - `stock_movements_quantity_check` を「`quantity BETWEEN 0 AND 999999 AND (kind IN ('initial','count') OR quantity >= 1)`」に置きかえる
  - 棚卸しの行は訂正の印を持たない：`CHECK (kind <> 'count' OR (corrects_id IS NULL AND replaces_id IS NULL))`
  - 棚卸しの行を訂正の相手にできない：BEFORE INSERT トリガー（`corrects_id` か `replaces_id` が `kind = 'count'` の行を指していたら例外 `この記録は訂正できません（棚卸しの記録）`）
  - `stocktakes`・`stocktake_items` は既存の `reject_stock_movement_change()` と同じ形の関数で UPDATE / DELETE を止める（文言は「棚卸しの記録は変更・削除できません」）

- [ ] **Step 1: テストを書く**（`0003_stocktake_test.sql`、0002 のテストと同じ `pg_temp.expect_error` の形）
  - 合格：`count` の記録で quantity 0・stock_after 0 を入れられる／`stocktakes`・`stocktake_items` に 1 行ずつ入る
  - エラー：`in` で quantity 0／`count` の行に corrects_id／`count` の行を corrects_id・replaces_id で指す／`stocktake_items` の diff 0／diff ≠ counted − book_stock／diff_value ≠ diff × cost_price／`stocktakes` の UPDATE・DELETE／`stocktake_items` の UPDATE・DELETE／ほかのお店の商品を `stocktake_items` に入れる
- [ ] **Step 2: 失敗を見る** — `pwsh database/run-db-tests.ps1`（0003 がないので失敗）
- [ ] **Step 3: `0003_stocktake.sql` を書き、各所に 0003 を足す**（Files のとおり）
- [ ] **Step 4: 通るのを見る** — `pwsh database/run-db-tests.ps1` が「すべて合格」（0001・0002・0003）、`pwsh backend/run-tests.ps1` が ok
- [ ] **Step 5: コミット** — 「DB：棚卸し（種類 count・回と商品ごとのズレの表）」

### Task 2: API（棚卸しの確定・一覧・詳細、履歴と CSV と訂正）

**Files:**
- Create: `backend/stocktake.go`、`backend/stocktake_test.go`
- Modify: `backend/main.go`（3 つの URL）、`backend/movements.go`（`movementSelect` に `LEFT JOIN stocktake_items si ON si.movement_id = m.id`、`movementJSON` に `CountBook *int "count_book"`・`CountDiff *int "count_diff"`）、`backend/movement_correct.go`（`orig.kind == "count"` も訂正できない、文言は既存の 422/409 と同じ扱いで「この記録は訂正できません（登録の記録・棚卸しの記録・訂正済みの記録・訂正の取り消しの記録は訂正できません）」）、`backend/export_reports.go`（`kindCSVLabel` に `count: 棚卸し`、棚卸しの行の「数」は `count_diff`）、`docs/openapi.yaml`

**Interfaces:**
- Consumes: Task 1 の表・種類
- Produces（Task 3 が使う）：
  - `POST /api/stocktakes` 入力 `{ "business_date": "2026-11-30"|null, "note": string|null, "items": [{ "product_id": 1, "book_stock": 24, "counted": 22, "note": "破損"|null }] }`（items は 1 件以上・数えた商品だけ）。201 で `stocktakeJSON`（下）。
  - 409 `{ error: { code: "STOCK_CHANGED", message: "数えている間に在庫が変わった商品があります。どれも記録していません", fields: { "<product_id>": "<今の在庫>" } } }`
  - 422 は `writeValidation`。fields のキー：`business_date`・`note`・`items`（空）・`items.<i>.product_id`（販売終了・見つからない・同じ商品 2 回）・`items.<i>.counted`・`items.<i>.note`
  - `GET /api/stocktakes` → `{ items: stocktakeJSON[] }`（新しい順、items の中の lines は省く）
  - `GET /api/stocktakes/{id}` → `stocktakeJSON`（ほかのお店・ない → 404）
  - `stocktakeJSON`：`id, business_date, counted_count, diff_count, loss_total, missing_cost_count, note, created_at, lines: [{ product_id, product_code, product_name, book_stock, counted, diff, cost_price|null, diff_value|null, note|null, movement_id }]`（lines は商品コード順）
  - 履歴の `movementJSON` に `count_book`・`count_diff`（棚卸しの行だけ数、ほかは null）

- [ ] **Step 1: テストを書く**（`stocktake_test.go`）
  - `TestStocktake_ズレのある商品だけ記録`：A（在庫 24・仕入れ 600）を 22、B（在庫 4）を 4、C（在庫 9・仕入れなし）を 10 → 201、A の在庫 22・C の在庫 10・B の記録は増えない、`counted_count 3・diff_count 2・loss_total -1200・missing_cost_count 1`、lines は A（diff -2・diff_value -1200）と C（diff 1・diff_value null）、履歴に kind `count`・quantity 22・`count_book 24`・`count_diff -2`
  - `TestStocktake_ズレがある商品の帳簿が変わったら409`：A を book 24 で送る前に A を 1 出荷 → 409 `STOCK_CHANGED`・fields `{"<A>":"23"}`、在庫・記録・`stocktakes` は変わらない
  - `TestStocktake_ズレのない商品は動いても止めない`：B を book 4・counted 4 で送る前に B を 1 出荷 → 201、B の在庫は 3 のまま
  - `TestStocktake_入力の誤り`：items 空・販売終了の商品・ほかのお店の商品・同じ商品 2 回・counted -1・counted "abc"・日付が未来・32 日前 → それぞれ 422、何も記録しない
  - `TestStocktake_発注済みの印と売上は変わらない`：発注済みの A を棚卸し → `ordered_at` は残る、同じ月の `/api/reports/sales` が棚卸しの前と同じ
  - `TestStocktake_一覧と詳細はお店の分だけ`：ほかのお店の stocktakes は一覧に出ず、詳細は 404
  - `TestCorrect_棚卸しの記録は訂正できない`：棚卸しの記録に `POST /api/stock-movements/{id}/correct` → 既存の「訂正できない」と同じ状態コード
  - `TestExportMovements_棚卸しの行`：CSV の種類「棚卸し」・数 `-2`・記録後の在庫 22
- [ ] **Step 2: 失敗を見る** — `pwsh backend/run-tests.ps1`
- [ ] **Step 3: 実装** — 確定の順番：入力の確かめ（422）→ トランザクション → 商品を product_id の小さい順に `SELECT stock, status, cost_price FROM products WHERE id=$1 AND shop_id=$2 FOR UPDATE` → 販売終了・ないは 422、ズレのある商品で `stock <> book_stock` は 409 → `stocktakes` を入れる → ズレのある商品ごとに `stock_movements`（kind `count`・quantity＝counted・stock_after＝counted・note＝原因のメモ・business_date）と `products.stock = counted`（`updated_at = now()`）と `stocktake_items` を入れる → コミット。日付の確かめは `movement_bulk.go` の `business_date` と同じ（関数に切り出して共有してよい）。
- [ ] **Step 4: 通るのを見る** — `pwsh backend/run-tests.ps1` ok、`gofmt -l` が新しいファイルで空
- [ ] **Step 5: openapi.yaml** に 3 つの URL と `count_book`・`count_diff`、種類 `count`。YAML として読めること
- [ ] **Step 6: コミット** — 「API：棚卸しの確定・一覧・詳細（ズレのある商品だけ記録・帳簿が変わったら 409）」

### Task 3: 画面（S10 棚卸し・S11 棚卸しの記録・履歴）と資料

**Files:**
- Create: `frontend/src/pages/StocktakePage.tsx`（S10）、`frontend/src/pages/StocktakeListPage.tsx`・`frontend/src/pages/StocktakeDetailPage.tsx`（S11）
- Modify: `frontend/src/App.tsx`（`createBrowserRouter(createRoutesFromElements(...))` ＋ `RouterProvider` に変える。ルートは今と同じ＋ `/stocktake`・`/stocktakes`・`/stocktakes/:id`）、`frontend/src/components/Layout.tsx`（メニュー「棚卸し」→ `/stocktake`）、`frontend/src/api/client.ts`（`ApiMovement.kind` に `'count'`、`count_book`・`count_diff`、`ApiStocktake`）、`frontend/src/store.tsx`（`MovementKind` に `'count'`、`KIND_LABEL.count = '棚卸し'`、`Movement` に `countBook`・`countDiff`、`canCorrect` は `count` も false、`recordStocktake`）、`frontend/src/pages/HistoryPage.tsx`、`frontend/src/index.css`、`frontend/e2e/check.mjs`、`docs/screens.md`（S6・S10・S11）、`docs/requirements.md`、`docs/business-rules.md`（棚卸しの決まり）

**Interfaces:**
- Consumes: Task 2 の API
- Produces：
  - `store.tsx`：`recordStocktake(input: { businessDate: string; note: string; items: { productId: number; bookStock: number; counted: number; note: string }[] }) => Promise<{ ok: true; id: number } | { ok: false; message: string; changed?: Record<number, number> }>`。成功したら `reload()` する。401 は `noteUnauthorized`。
  - App のルーターを data router にするのは、S10 の離れるときの確認に `useBlocker` を使うため（`BrowserRouter` では使えない）。

- [ ] **Step 1: e2e を先に足す**（`check.mjs`、6g3 の CSV のあと）
  - メニュー「棚卸し」→ 販売中の商品が全部並ぶ・「入れた数 0 / N」
  - 1 つ目の商品に帳簿 − 1、2 つ目に帳簿と同じ数 → 行に「−1」・「入れた数 2 / N」→［確かめる］→ ズレのある商品 1 件・「数えていない商品が N−2 件あります（在庫は変えません）」→［棚卸しを確定する］→ S11 の詳細に「棚卸しを記録しました」、商品一覧のその商品の在庫が 1 減る、履歴に「棚卸し」の行と「（棚卸しを含む）」、その行に［訂正］がない
  - 何も入れずに［確かめる］→「数えた数を入れてください」
  - 帳簿が変わった：`/api/stocktakes` の POST を 409（fields にその商品）にして確定 → その行に「在庫が変わりました。もう一度数えてください」、画面は S10 のまま
  - 離れるときの確認：数を 1 つ入れてメニュー「履歴」→ ダイアログ「入れた数は保存されていません。離れますか？」→ キャンセルで S10 のまま・数が残る
  - 401：POST を 401 → ［ログインし直す］、画面は移らない
  - S11 一覧に今の回（日付・ズレのあった商品 1）
- [ ] **Step 2: 失敗を見る** — `pwsh frontend/e2e/run.ps1`（棚卸しの項目が NG）
- [ ] **Step 3: 実装**（Files のとおり。S10 の表・確認の画面・S11 は設計書 4-2 の見取り図どおり。数を入れた行がある間は `useBlocker` と `beforeunload` で確認。確定ボタンは押している間「記録しています…」で押せない）
- [ ] **Step 4: 確かめる** — `cd frontend; npm test; npm run lint; npx tsc -b` がエラーなし。`pwsh frontend/e2e/run.ps1` が全部 OK（103＋足した分）
- [ ] **Step 5: 資料を直す**（screens・requirements・business-rules）
- [ ] **Step 6: コミット** — 「画面：棚卸し（S10）と棚卸しの記録（S11）、履歴の棚卸しの行（e2e 合格）」

### Task 4: 倉庫の絵（運営者に見てもらってから入れる）

**Files:**
- Create: `frontend/public/illust/stocktake.webp`
- Modify: `frontend/src/pages/StocktakePage.tsx`（見出しの上に `<img src="/illust/stocktake.webp" alt="" width={320} height={180}>`。`EmptyState` の絵と同じ大きさ）

- [ ] **Step 1: Canva の画像生成で描く**（設計書 4-5）。頼む文（英語）に必ず入れる：`bright pop watercolor illustration of warehouse shelves with cardboard boxes, paper bags of coffee beans and glass jars, no people`、`clean continuous solid line art, smooth uninterrupted outlines, crisp solid edges`、`isolated on a solid white background`。ネガティブの欄があれば `dotted outline, dashed lines, broken lines, stitched border, cutout line`。点線・破線・ステッチ・切り取り線を思わせる言葉は入れない
- [ ] **Step 2: 運営者に見せて OK をもらう**（OK が出るまで Step 3 に進まない。この Step は止まってよい）
- [ ] **Step 3: 横 640px の webp にして置き、画面に入れる** — `pwsh frontend/e2e/run.ps1` が全部 OK
- [ ] **Step 4: コミット** — 「画面：棚卸しの画面に倉庫の絵」
