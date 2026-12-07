# 講師の指摘（3 回目）への対応 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 販売時点の値段・破損・入出荷の日付・まとめて入出荷・在庫なしの表示・画面と DB の整合を、資料・DB・API・画面・テストまで通して直し、第三者向けの手順書を作る。

**Architecture:** 記録（stock_movements）に、その時の売値・仕入れ価格を写す 2 列と、種類 damage を足す（0006）。売上は記録の値段で計算する。まとめて出荷の API・画面を、種類（in／out／damage）を選べる「まとめて入出荷」に広げる。

**Tech Stack:** Go（net/http・database/sql・lib/pq）、PostgreSQL、React 19 + TS + Vite、node --test、Playwright の e2e（frontend/e2e/check.mjs・run.ps1）。

**Spec:** docs/superpowers/specs/2026-12-07-instructor-feedback-3-design.md

## Global Constraints

- 画面の文言・コメントは日本語。ファイルは CRLF のものが多い（複数行の書き換えは Edit で）。
- 種類の呼び名：`in`＝入荷、`out`＝出荷（販売）／履歴では「出荷」、`damage`＝破損、`initial`＝登録、`count`＝棚卸し。
- 値段の列の範囲は products と同じ 0〜9,999,999・空可。
- 日付（business_date）：YYYY-MM-DD、今日（日本時間）から 31 日前まで、未来は不可。空なら今日。既存の `checkBusinessDate` を使う。
- エラーの形は今のまま（入力の誤り＝422 VALIDATION、在庫不足＝409 INSUFFICIENT_STOCK）。
- 0004 は feature/stocktake-ai が使っているので新しい SQL は `0006_feedback3.sql`。マイグレーションの一覧（backend/main_test.go の migrationFiles・database/run-db-tests.ps1・frontend/e2e/run.ps1・deploy/build.ps1・docs/deploy.md）に 0006 を足す。
- README.md は書かない・変えない（まことさんが書く）。講師の指摘の原文はリポジトリに書かない。
- テスト：`pwsh database/run-db-tests.ps1`・`pwsh backend/run-tests.ps1`・`cd frontend; npm test`・`npx tsc -b`・`pwsh frontend/e2e/run.ps1`。

## Review Focus

1. 値段が空の商品の出荷と、あとで値段を入れた商品が同じ月にまざる → その商品は「―」で合計に入らない（Task 4 のテスト）。
2. 破損をあとで「販売」に訂正 → 売上に入り、訂正の前の月で数える（Task 3 のテスト）。
3. まとめて入荷で、販売終了の商品や同じ商品 2 回 → 何も記録しない（Task 2 のテスト）。
4. 31 日より前・未来の日付を 1 件ずつの入出荷で送る → 422（Task 2 のテスト）。
5. 在庫 0 で発注済みの商品 → 「在庫なし」と「入荷待ち」の両方の印（Task 7 の e2e）。

---

### Task 1: DB 0006（破損の種類・値段の列・移行）

**Files:**
- Create: `database/migrations/0006_feedback3.sql`、`database/tests/0006_feedback3_test.sql`
- Modify: `database/run-db-tests.ps1`（t6 の段）、`backend/main_test.go`（migrationFiles）、`frontend/e2e/run.ps1`、`deploy/build.ps1`、`docs/deploy.md`（流す SQL の一覧）

**Interfaces:**
- Produces: `movement_kinds('damage','破損',-1)`、`stock_movements.sale_price INTEGER`・`cost_price INTEGER`（CHECK 0〜9999999）。

- [ ] **Step 1: テスト SQL を書く**：(a) damage の行がある・向き −1、(b) damage の記録が入る・在庫 0 未満の stock_after は入らない、(c) sale_price に −1・10000000 は入らない、(d) 移行：0006 の前に入れた `out` と、`out` を取り消した `in` に商品の値段が入り、ふつうの `in`・`initial` は空のまま。(e) damage の記録を `in`（corrects_id 付き）で取り消せる。
- [ ] **Step 2: `pwsh database/run-db-tests.ps1` で失敗を確かめる**
- [ ] **Step 3: 0006 を書く**：kind を列挙している CHECK・トリガー（0001〜0003）を探し、damage を入れる必要があるものだけ直す。移行は `UPDATE stock_movements m SET sale_price = p.sale_price, cost_price = p.cost_price FROM products p WHERE p.id = m.product_id AND (m.kind = 'out' OR (m.kind = 'in' AND m.corrects_id IN (SELECT id FROM stock_movements WHERE kind = 'out')))`。ファイルの頭に「売値は S3・S4・S9 で使う（0001 のコメントは古い）」と書く。
- [ ] **Step 4: DB テストが全部通る**
- [ ] **Step 5: コミット**

### Task 2: API 入出荷（1 件ずつ・まとめて）に破損・日付・値段の写し

**Files:**
- Modify: `backend/movement_create.go`、`backend/movement_bulk.go`、`backend/movements.go`（movementJSON に `SalePrice *int json:"sale_price"`・`CostPrice *int json:"cost_price"`、一覧の SELECT）
- Test: `backend/movement_create_test.go`、`backend/movement_bulk_test.go`

**Interfaces:**
- Consumes: Task 1 の列と種類。
- Produces: `POST /api/stock-movements` の `kind` に `damage`、`business_date`（*string）。`POST /api/stock-movements/bulk` の `kind`（*string、必須：in／out／damage）。ハンドラの名前 `bulkOut` は `bulkMove` に変える（main.go のルートも）。

- [ ] **Step 1: テストを書く**：`TestCreateDamage`（在庫が減る・kind damage・応答の sale_price/cost_price が商品の値）、`TestCreateDamageOverStock`（409）、`TestCreateWithBusinessDate`（`business_date` が残る）、`TestCreateBusinessDateOutOfRange`（32 日前・明日 → 422 の `business_date`）、`TestCreateInHasNoPrice`（入荷は値段が空）、`TestBulkIn`（在庫が増え発注の印が外れる）、`TestBulkDamage`、`TestBulkKindRequired`（kind なし・`initial` → 422）、`TestBulkInEndedProduct`（何も記録しない・409 PRODUCT_ENDED）。今の bulk のテストは `kind:"out"` を足して直す。
- [ ] **Step 2: `pwsh backend/run-tests.ps1 -run "TestCreate|TestBulk"` で失敗を確かめる**
- [ ] **Step 3: 実装**：種類の確かめは共通の `validMoveKind(k string) bool`（in・out・damage）。減る種類（out・damage）は在庫の確かめ。入荷なら発注の印を外す（今と同じ）。out・damage の INSERT に商品の今の sale_price・cost_price を写す（UPDATE ... RETURNING で一緒に取る）。kind のエラー文は「入荷・出荷・破損のどれかを選んでください」。
- [ ] **Step 4: Go のテストが全部通る**
- [ ] **Step 5: コミット**

### Task 3: API 訂正（破損・値段の写し）

**Files:**
- Modify: `backend/movement_correct.go`
- Test: `backend/movement_correct_test.go`

**Interfaces:**
- Consumes: Task 2 の `validMoveKind`、値段の列。
- Produces: 訂正の `kind` の決まり：もとが in なら訂正後は in だけ、もとが out／damage なら out か damage。違えば 422 の `kind`「もとの記録と同じ向きの種類を選んでください」。

- [ ] **Step 1: テストを書く**：`TestCorrectDamageToSale`（破損 → 販売に訂正すると、その月の売上に入り、月はもとの記録の日）、`TestCorrectSaleToDamage`（売上から消える）、`TestCorrectCopiesPrice`（取り消しはもとの値段、同じ商品の訂正後はもとの値段＝商品の値段を変えたあとでも、別の商品の訂正後はその商品の今の値段）、`TestCorrectInToOut`（422）。
- [ ] **Step 2: 失敗を確かめる**
- [ ] **Step 3: 実装**：反対の種類は「in → out、out／damage → in」。もとの記録の sale_price・cost_price も読み、上の決まりで INSERT に入れる。
- [ ] **Step 4: Go のテストが全部通る**
- [ ] **Step 5: コミット**

### Task 4: 売上を記録の値段で計算・CSV・履歴の並び

**Files:**
- Modify: `backend/report_sales.go`、`backend/export_reports.go`（「仕入れの合計」→「原価」、月の入出荷の種類に「破損」）、`backend/export_csv.go` などの種類の呼び名の所
- Test: `backend/report_sales_test.go`、`backend/export_test.go`

**Interfaces:**
- Produces: 応答の形は今と同じ（salesReportJSON）。

- [ ] **Step 1: テストを書く**：`TestSalesUsesPriceAtSale`（11 月に 1,000 円で 2 個出荷 → 売値を 1,500 円に変える → 11 月の売上 2,000 のまま）、`TestSalesDamageNotCounted`、`TestSalesMixedMissingPrice`（値段なしで 1 個出荷 → 値段を入れて 1 個出荷 → その商品は sales・gross_profit が null・合計に入らない・missing_sale_price_count 1）。CSV のテストの見出しを「原価」に。
- [ ] **Step 2: 失敗を確かめる**
- [ ] **Step 3: 実装**：moves に `m.sale_price, m.cost_price` を持たせ、sold で `sum(qty)`・`CASE WHEN bool_and(sale_price IS NOT NULL) THEN sum(qty * sale_price::bigint) END`（原価も同じ）。products は名前とコードのためだけに JOIN。
- [ ] **Step 4: Go のテストが全部通る**
- [ ] **Step 5: コミット**

### Task 5: openapi.yaml

**Files:** Modify: `docs/openapi.yaml`

- [ ] **Step 1**：kind の enum に damage（記録・作成・訂正）、作成に business_date、bulk に kind（必須）、記録に sale_price・cost_price、売上の説明を「記録した時の値段」に。bulk の題を「まとめて入出荷」。
- [ ] **Step 2**：`npx --yes @redocly/cli lint docs/openapi.yaml` がエラー 0（今の警告の数より増えない）
- [ ] **Step 3: コミット**

### Task 6: 画面 入出荷（S5）・まとめて入出荷（S7）

**Files:**
- Modify: `frontend/src/api/client.ts`（kind の型に damage、bulk に kind、作成に business_date、記録に sale_price・cost_price）、`frontend/src/store.tsx`（`MovementKind` に damage、`KIND_LABEL.damage='破損'`、`recordMovement(productId, kind: MoveKind, quantityText, note, date)`、`recordBulkOut` → `recordBulk(kind: MoveKind, rows, note, date)`、`export type MoveKind = 'in' | 'out' | 'damage'`）、`frontend/src/pages/StockMovePage.tsx`、`frontend/src/pages/BulkOutPage.tsx` → `BulkMovePage.tsx`（git mv）、`frontend/src/App.tsx`、`frontend/src/components/Layout.tsx`（メニュー「まとめて入出荷」）
- Test: `frontend/e2e/check.mjs`

**Interfaces:**
- Produces: `MoveKind`、`recordMovement(..., date: string)`、`recordBulk(kind, rows, note, date)`。

- [ ] **Step 1: e2e を書く**：S5 で破損を選ぶと「売上には入りません」が出る・日付の欄（初めは今日）・破損で記録すると在庫が減る。S7 の題「まとめて入出荷」・入荷を選んで 2 商品を追加 → 1 つ削除 → 記録 → 在庫が増え入荷待ちの印が外れる。破損でまとめて記録。今の S7 の e2e は「出荷（販売）」を選ぶ手順を足して直す。
- [ ] **Step 2: `pwsh frontend/e2e/run.ps1` で新しい項目が失敗するのを確かめる**
- [ ] **Step 3: 実装**：S5 の種類は 3 つのラジオ（入荷／出荷（販売）／破損）。S7 は一番上に種類（3 つ）と日付、確かめの画面の題と完了のメッセージは種類に合わせる（「N 件の入荷を記録しました」など）。入荷なら確かめの画面に「入荷待ちの印が外れます」。
- [ ] **Step 4: `npx tsc -b`・`npm test`・e2e が全部通る**
- [ ] **Step 5: コミット**

### Task 7: 画面 履歴・訂正・売上・商品一覧（在庫なし）

**Files:**
- Modify: `frontend/src/pages/HistoryPage.tsx`（並びと時刻を occurredAt に、日ごとの見出しは businessDate があればその日）、`frontend/src/pages/CorrectPage.tsx`（もとが out／damage なら訂正後の種類を 販売／破損 から選ぶ）、`frontend/src/pages/SalesPage.tsx`（注意書き「売れた時の値段で計算します」）、`frontend/src/pages/ProductListPage.tsx`（在庫 0 は `badge empty-stock`「在庫なし」、まとめの行に「在庫なし N 件」）、`frontend/src/store.tsx`（`isOutOfStock(p: Product): boolean`）、`frontend/src/index.css`（`.badge.empty-stock`：今の配色で赤の `.badge.low` と見分けられる濃い色）
- Test: `frontend/e2e/check.mjs`、`frontend/src/*.test.ts`（isOutOfStock）

- [ ] **Step 1: テストを書く**：`isOutOfStock`（0 → true、1 → false）。e2e：在庫 0 の商品に「在庫なし」があり「残り少ない」がない・在庫 0 で発注済みなら「在庫なし」と「入荷待ち」・まとめの行の件数、履歴に「破損」・過去の日付の記録がその日の見出しの下、訂正で破損 → 販売、売上の注意書き。
- [ ] **Step 2: 失敗を確かめる**
- [ ] **Step 3: 実装**
- [ ] **Step 4: tsc・npm test・e2e が全部通る**
- [ ] **Step 5: コミット**

### Task 8: 画面と DB の整合（入力の上限・棚卸しのメモ・絵の一覧）

**Files:**
- Modify: `frontend/src/components/ProductForm.tsx`（maxLength：商品名 100・コード 32・仕入れ先 100、数の欄の上限）、`frontend/src/store.tsx`（validateProduct に上限：在庫・発注点 999,999、値段 9,999,999、文字数。`FIELD_NAME` に note を足し、メモのエラーを欄の下に出す）、`StockMovePage.tsx`・`BulkMovePage.tsx`（メモ maxLength 200）、`frontend/src/pages/StocktakePage.tsx`（確かめの画面に「メモ（任意）」200 文字、送る）、`frontend/src/pages/StocktakeDetailPage.tsx`（メモを出す）
- Test: `frontend/src/productIcons.test.ts`（`backend/product_icon.go` と `docs/openapi.yaml` を読んで、PRODUCT_ICONS の key と同じ並びかを確かめる）、store の検証のテスト（あれば同じファイルに。なければ e2e で 101 文字の商品名が欄の下にエラー）、e2e：棚卸しのメモが詳細に出る

- [ ] **Step 1: テストを書く**
- [ ] **Step 2: 失敗を確かめる**
- [ ] **Step 3: 実装**
- [ ] **Step 4: tsc・npm test・e2e が全部通る**
- [ ] **Step 5: コミット**

### Task 9: 設計資料（業務ルール・要件・画面・DB・対応表）

**Files:**
- Modify: `docs/business-rules.md`（2-2 の破損、4-4 の売上：記録の値段・破損は入れない・税込の売値で計算（簡易）、日付）、`docs/requirements.md`（講師の指摘 3 回目の対応を要点で）、`docs/screens.md`（S2 在庫なし・今のボタン名・絵、S3/S4 の絵、S5 種類・日付、S6、S7 まとめて入出荷、S8、S9、1 章の一覧とメニューに S10・S11、S10 のメモ）、`docs/database.md`（1・4・5 章を今の形に：0002・0003・0005・0006 の列と表、:145 売値の記述、:193 訂正は 1 回まで、:212 bulk の API はある、使わない列 tax_rate・barcode・shops.name の理由）
- Create: `docs/screen-db-mapping.md`（画面 S0〜S11 ごとに：項目／DB の列 または 計算／API の名前／必須／上限。最後に「画面に出さない列と理由」）

- [ ] **Step 1: 書く**（値は実際の SQL・画面・API と照らして書く。推測で書かない）
- [ ] **Step 2: 対応表の全部の行を、SQL・ProductForm・各ページと 1 行ずつ照らす**（ずれがあれば Task 8 の直し漏れとして直す）
- [ ] **Step 3: コミット**

### Task 10: 環境構築手順書 docs/setup.md

**Files:** Create: `docs/setup.md`

- [ ] **Step 1: 書く**：設計書の「手順書」の章の 7 項目の順。バージョンは実際に確かめた値（go.mod の go の行、package.json、compose.yaml の postgres の版、`node -v` など）。環境変数は .env.example の項目ごとに説明（値の例は架空・秘密は書かない、AUTH_MODE=dev を入れる）。DB は compose で起動 → migrations を番号順（0001・0002・0003・0005・0006。0004 は AI 機能の版で入る）→ 見本のデータ（sample_data.sql・sample_icons.sql）。起動・動作確認（画面の手順とテストのコマンド）。
- [ ] **Step 2: 第三者の目で試す**：一時的なフォルダーに `git clone`（ローカルのブランチから）→ 手順どおりに DB（別の名前のコンテナかポートで、開発用の DB を壊さない）・API・画面を起動 → 画面が開いて商品が出るのを確かめる → 片付ける。つまずいた所を手順書に直す。
- [ ] **Step 3: コミット**

### 最後

- [ ] 全部のテスト（DB・Go・npm test・tsc・e2e）を通す
- [ ] 最後の点検（ブランチ全体、新しい担当）→ 直す → まことさんに報告（main への取り込みとプッシュは OK のあと）
