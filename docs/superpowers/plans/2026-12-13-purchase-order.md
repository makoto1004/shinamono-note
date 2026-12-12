# 発注書の作成 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 未発注の商品を仕入れ先ごとにまとめ、メールに貼る発注の文を作る画面と、いつもの発注数・たのんだ数を商品に残す仕組みを作る。

**Architecture:** products に `usual_order_qty`・`ordered_qty` の 2 列を足す（0007）。まとめて発注済みにする API `POST /api/products/order` と、お店の名前の `GET /api/shop` を足す。仕入れ先のまとめ方・数の確かめ・メールの文は、画面の外に出した純粋な関数（`frontend/src/purchaseOrder.ts`）で作り、node --test で確かめる。

**Tech Stack:** Go（net/http・database/sql・lib/pq）、PostgreSQL、React 19 + TS + Vite、node --test、Playwright の e2e（frontend/e2e/check.mjs・run.ps1）。

**Spec:** docs/superpowers/specs/2026-12-13-purchase-order-design.md

## Global Constraints

- 画面の文言・コメントは日本語。ファイルは CRLF のものが多い（複数行の書き換えは Edit で）。
- 数の範囲：`usual_order_qty`・`ordered_qty` とも 1〜99999 の整数・空可。まとめて発注済みにするのは 1 回 1〜200 件、同じ id は 1 回まで。
- 「未発注」の条件は今と同じ：販売中・在庫 ≦ 発注点・`ordered_at` が空。
- `ordered_at` を NULL にする所では必ず `ordered_qty` も NULL にする。CHECK `ordered_qty IS NULL OR ordered_at IS NOT NULL`。
- エラーの形は今のまま（入力の誤り＝422 VALIDATION、状態の食い違い＝409）。新しいコード：`ALREADY_ORDERED`（1 件の発注済みにする）、`ORDER_CONFLICT`（まとめて。details に `ids`）。
- 新しい SQL は `0007_purchase_order.sql`（0004 は feature/stocktake-ai が使う）。マイグレーションの一覧（backend/main_test.go の migrationFiles・database/run-db-tests.ps1・frontend/e2e/run.ps1・deploy/build.ps1・docs/deploy.md）に 0007 を足す。
- メールに仕入れ価格・金額を入れない。アプリからメールを送らない。
- README.md は書かない・変えない（まことさんが書く）。
- テスト：`pwsh database/run-db-tests.ps1`・`pwsh backend/run-tests.ps1`・`cd frontend; npm test`・`npx tsc -b`・`pwsh frontend/e2e/run.ps1`。

## Review Focus

1. 2 人が同時に同じ商品を発注済みにする → あとの人は 409、たのんだ数は先の人のまま（Task 3 の `TestOrderBulkAlreadyOrdered`）。
2. 前からある「発注済みにする」を、もう発注済みの商品で押す → 409 で数が消えない（Task 2 の `TestSetOrderAlreadyOrdered`）。
3. 仕入れ先が「〇〇商店」と「〇〇商店 」・空・null → 2 つ目までは 1 つ、空と null は「未登録」1 つ（Task 4 のテスト）。
4. 入荷（1 件・まとめて）・取り消し・販売終了のあと → `ordered_qty` が空（Task 2 のテスト）。
5. ☑ の商品の数が空・0・100000・「1.5」 → 発注済みにできず、その行にエラー（Task 4 のテスト）。

---

### Task 1: DB 0007（2 列と CHECK）

**Files:**
- Create: `database/migrations/0007_purchase_order.sql`、`database/tests/0007_purchase_order_test.sql`
- Modify: `database/run-db-tests.ps1`、`backend/main_test.go`（migrationFiles）、`frontend/e2e/run.ps1`、`deploy/build.ps1`、`docs/deploy.md`（流す SQL の一覧）

**Interfaces:**
- Produces: `products.usual_order_qty INTEGER NULL CHECK (usual_order_qty BETWEEN 1 AND 99999)`、`products.ordered_qty INTEGER NULL CHECK (ordered_qty BETWEEN 1 AND 99999)`、制約 `products_ordered_qty_needs_order CHECK (ordered_qty IS NULL OR ordered_at IS NOT NULL)`。

- [ ] **Step 1: テスト SQL を書く**：(a) usual_order_qty に 0・100000 は入らない、1・99999・NULL は入る、(b) ordered_at が NULL のまま ordered_qty = 5 は入らない、(c) ordered_at と ordered_qty = 12 は入る、(d) 今ある商品は 2 列とも NULL のまま。
- [ ] **Step 2: `pwsh database/run-db-tests.ps1` で失敗を確かめる**
- [ ] **Step 3: 0007 を書く**（BEGIN／COMMIT で囲む。頭のコメントに「0006 のあとに流す。0004 は AI 機能のブランチで使う番号」）。一覧の 5 か所に 0007 を足す。
- [ ] **Step 4: DB テストが全部通る**
- [ ] **Step 5: コミット**（`git add` は上のファイルだけ）

### Task 2: API 商品の 2 列・印を外す所・1 件の発注済みにするの 409

**Files:**
- Modify: `backend/products.go`（productJSON・productColumns・scanProduct）、`backend/product_edit.go`（create／update の入力・setStatus・setOrder）、`backend/movement_create.go`、`backend/movement_bulk.go`、`docs/openapi.yaml`
- Test: `backend/products_test.go`、`backend/product_edit_test.go`（なければ今の商品のテストのファイル）、`backend/movement_create_test.go`、`backend/movement_bulk_test.go`

**Interfaces:**
- Consumes: Task 1 の列。
- Produces: 商品の JSON に `usual_order_qty *int json:"usual_order_qty"`・`ordered_qty *int json:"ordered_qty"`。`POST /api/products`・`PATCH /api/products/{id}` が `usual_order_qty`（数か null）を受ける。`PATCH /api/products/{id}/order` の `ordered:true` で、もう印のある商品は 409 `ALREADY_ORDERED`「この商品はもう発注済みです。画面を読み込み直してください」。

- [ ] **Step 1: テストを書く**：`TestCreateUsualOrderQty`（12 が保存されて返る）、`TestUpdateUsualOrderQtyClear`（null で消える）、`TestUsualOrderQtyOutOfRange`（0・100000・1.5 → 422 の `usual_order_qty`）、`TestSetOrderAlreadyOrdered`（DB で ordered_at・ordered_qty=12 を入れた商品に `ordered:true` → 409、ordered_qty は 12 のまま）、`TestSetOrderClearsQty`（`ordered:false` → ordered_qty が空）、`TestSetOrderTrueNoQty`（印のない商品に `ordered:true` → ordered_qty は空）、`TestEndClearsOrderedQty`（販売終了で空）、`TestMoveInClearsOrderedQty`（1 件の入荷で空）、`TestBulkInClearsOrderedQty`（まとめて入荷で空）。
- [ ] **Step 2: `pwsh backend/run-tests.ps1 -run "UsualOrderQty|SetOrder|ClearsOrderedQty|EndClears"` で失敗を確かめる**
- [ ] **Step 3: 作る**。setOrder の `ordered:true` は `WHERE … AND ordered_at IS NULL` にし、0 行なら商品があるか確かめて 404 か 409 を返す。ordered_at を NULL にする 4 か所（product_edit.go の setStatus と setOrder、movement_create.go、movement_bulk.go）に `ordered_qty = NULL`（または同じ CASE）を足す。openapi.yaml に 2 列と 409 を書く。
- [ ] **Step 4: `pwsh backend/run-tests.ps1` が全部通る**
- [ ] **Step 5: コミット**

### Task 3: API まとめて発注済みにする・お店の名前

**Files:**
- Create: `backend/product_order_bulk.go`、`backend/shop.go`、`backend/product_order_bulk_test.go`、`backend/shop_test.go`
- Modify: `backend/main.go`（ルート 2 つ）、`docs/openapi.yaml`

**Interfaces:**
- Consumes: Task 2 の productColumns・scanProduct。
- Produces: `POST /api/products/order`（入力 `{"items":[{"id":int64,"qty":int}]}`、200 で `{"items":[商品の JSON…]}`）。`GET /api/shop`（200 で `{"name":string}`）。

- [ ] **Step 1: テストを書く**：`TestOrderBulk`（2 件 → 両方に ordered_at と qty、order_canceled_at は空、返る items が 2 件）、`TestOrderBulkAlreadyOrdered`（1 件がもう発注済み → 409 `ORDER_CONFLICT`、details.ids にその id、もう 1 件にも印が付いていない、先の qty は変わらない）、`TestOrderBulkEnded`（販売終了 → 409・何も変わらない）、`TestOrderBulkOtherShop`（ほかのお店の id → 409 で何も変わらない）、`TestOrderBulkValidation`（items が空・201 件・同じ id 2 回・qty 0／100000 → 422）、`TestShopName`（自分のお店の名前が返る）、`TestShopUnauthorized`（401）。
- [ ] **Step 2: `pwsh backend/run-tests.ps1 -run "OrderBulk|Shop"` で失敗を確かめる**
- [ ] **Step 3: 作る**。1 つのトランザクションで、対象の id を `SELECT … FOR UPDATE`（shop_id・status='active'・ordered_at IS NULL の条件で）→ 件数が合わなければ当てはまらない id を details に入れて 409 でロールバック → 1 件ずつ UPDATE して RETURNING productColumns。
- [ ] **Step 4: `pwsh backend/run-tests.ps1` が全部通る**
- [ ] **Step 5: コミット**

### Task 4: 発注書の計算（純粋な関数）

**Files:**
- Create: `frontend/src/purchaseOrder.ts`、`frontend/src/purchaseOrder.test.ts`
- Modify: `frontend/package.json`（test のスクリプトに `src/purchaseOrder.test.ts`）

**Interfaces:**
- Consumes: store の `Product` 型（Task 5 で `usualOrderQty: number | null`・`orderedQty: number | null` を足す。このタスクでは関数の引数を必要な項目だけの型 `OrderSource = { id; code; name; stock; reorderPoint; supplier: string | null; active: boolean; orderedAt: string | null; usualOrderQty: number | null }` にして、store に依存しない）。
- Produces:
  - `UNREGISTERED_SUPPLIER = '仕入れ先が未登録'`
  - `groupBySupplier(products: OrderSource[]): { supplier: string; items: OrderSource[] }[]` … 未発注だけを、前後の空白を取った仕入れ先でまとめる。空・null は `UNREGISTERED_SUPPLIER`。仕入れ先の名前順、未登録は最後。中は商品コード順。
  - `parseOrderQty(text: string): number | null` … 1〜99999 の整数なら数、ほかは null。
  - `buildOrderMail(input: { supplier: string; lines: { name: string; code: string; qty: number }[]; shopName: string }): string`
  - `formatQtyError = '数は 1〜99999 の整数で入れてください'`

- [ ] **Step 1: テストを書く**：まとめ方（「〇〇商店」と「〇〇商店 」が 1 つ、空文字と null が未登録 1 つで最後、発注済み・販売終了・在庫 > 発注点は入らない）、`parseOrderQty`（"12"→12、""・"0"・"100000"・"1.5"・"abc"→null、" 12 "→12）、`buildOrderMail` の文がそのまま次になること：

```
〇〇商店 御中

いつもお世話になっております。
下記のとおり発注いたします。

・ドリップバッグ（CF-001）12 個
・紙コップ（CP-010）100 個

よろしくお願いいたします。
テストのお店
```

未登録のときは 1 行目が `（仕入れ先） 御中`。
- [ ] **Step 2: `cd frontend; npm test` で失敗を確かめる**
- [ ] **Step 3: 作る**
- [ ] **Step 4: `npm test` と `npx tsc -b` が通る**
- [ ] **Step 5: コミット**

### Task 5: store と今の画面（登録・編集・一覧）

**Files:**
- Modify: `frontend/src/api/client.ts`（ApiProduct に 2 列）、`frontend/src/store.tsx`（Product・toProduct・productBody・`orderProducts`・`shopName`）、`frontend/src/pages/ProductNewPage.tsx`・`ProductEditPage.tsx`（欄・入荷待ちの数）、`frontend/src/pages/ProductListPage.tsx`（入荷待ちの数・「発注書を作る」のリンク）、`frontend/src/productLimits.ts` とそのテスト（いつもの発注数の上限 99999 を足す）

**Interfaces:**
- Consumes: Task 2・3 の API、Task 4 の `parseOrderQty`。
- Produces: `Product.usualOrderQty: number | null`、`Product.orderedQty: number | null`。store の `orderProducts(items: { id: number; qty: number }[]): Promise<{ ok: true } | { ok: false; message: string; conflictIds?: number[] }>`（終わったら reload）。`shopName: string | null`（ログインのあと `GET /api/shop` で読む）。

- [ ] **Step 1: テストを書く**：productLimits のテストに、いつもの発注数の上限 99999 の確かめを足す。
- [ ] **Step 2: `npm test` で失敗を確かめる**
- [ ] **Step 3: 作る**。登録・編集に「いつもの発注数（任意）」の欄と説明「発注書に最初から入る数。ケースで仕入れるなら 1 ケースの数など」。範囲外は欄の下に `formatQtyError`。一覧・編集の入荷待ちのバッジの横に `orderedQty` があれば「12 個」。一覧の未発注が 1 件以上なら、未発注の数の近くに「発注書を作る」（/orders へ）。`setOrdered` の 409 はそのまま API のメッセージを出す（今と同じ）。
- [ ] **Step 4: `npm test`・`npx tsc -b` が通る**
- [ ] **Step 5: コミット**

### Task 6: 発注書の画面

**Files:**
- Create: `frontend/src/pages/PurchaseOrderPage.tsx`
- Modify: `frontend/src/App.tsx`（`/orders`）、`frontend/src/components/Layout.tsx`（「棚卸し」の前に「発注書」）、`frontend/src/index.css`（画面と `@media print`）

**Interfaces:**
- Consumes: Task 4 の関数、Task 5 の `products`・`orderProducts`・`shopName`。

- [ ] **Step 1: 作る**（設計書 4-3 のとおり）。要点：仕入れ先の選択（「〇〇商店（2 件）」）、最初は全部 ☑、数は `usualOrderQty` か空、☑ と数を変えるたびに文を作り直す（文を手で直したあとなら「直した文が元に戻ります」の確認）、「コピーする」（`navigator.clipboard.writeText`。成功「コピーしました」・失敗「コピーできませんでした。文を選んでコピーしてください」）、「印刷する」（`window.print()`。印刷ではメニュー・ボタン・☑・入力を隠し、宛名・商品と数の表・お店の名前・今日の日付）、「選んだ商品を発注済みにする」（☑ の数がどれか不正なら押せず行にエラー。確認「〇〇商店の 2 件を発注済みにしますか？」、文を手で直してあれば「たのんだ数は上の数の欄の値で記録します。文の中で数を変えたときは、欄も直してください」を足す。成功「2 件を発注済みにしました」。409 なら「ほかの人がもう発注済みにした商品があります。画面を読み込み直しました」）、未発注がないときは「発注が必要な商品はありません」。
- [ ] **Step 2: `npx tsc -b` と `npm test` が通る。`npm run dev` で画面を開き、2 つの仕入れ先・未登録・コピー・印刷のプレビューを目で確かめる**
- [ ] **Step 3: コミット**

### Task 7: e2e・手順書・要件定義書

**Files:**
- Modify: `frontend/e2e/check.mjs`（発注書の流れ）、`database/seed/e2e_data.sql`（仕入れ先 2 つと未登録の未発注の商品、いつもの発注数の入った商品）、`docs/deploy.md`（戻し方に `UPDATE products SET ordered_qty = NULL;`）、`docs/requirements.md`（F8 と 9-2 に「2026-12-13 発注書の作成を追加」）

- [ ] **Step 1: e2e を書く**：発注書を開く → 仕入れ先を選ぶ → 数にいつもの発注数が入っている → 文に商品と数がある → 1 件の ☑ を外すと文から消える → 発注済みにする → 一覧で「入荷待ち」と「12 個」→ 入荷を記録すると数が消える。もう 1 つのタブ（または API）で先に発注済みにしてから押すと 409 のメッセージ。
- [ ] **Step 2: `pwsh frontend/e2e/run.ps1` が通る**
- [ ] **Step 3: deploy.md と requirements.md を直す**
- [ ] **Step 4: 全部のテスト（Global Constraints の 5 つ）が通る**
- [ ] **Step 5: コミット**
