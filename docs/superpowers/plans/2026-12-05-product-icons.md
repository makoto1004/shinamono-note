# 商品のアイコン（見た目の 2 回目）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 商品ごとに 6 枚の水彩の絵から 1 つを選べるようにし、商品一覧の各行の左に出す（選ばなければ名前の 1 文字目の丸）。

**Architecture:** `products` に `icon text NULL` を足す（移行 0005）。Go の API は値を 6 つの決まった値か null だけ受け付け、一覧・1 件の JSON に `icon` を返す。画面は値と名前の一覧を `productIcons.ts` 1 か所にまとめ、絵を出す部品 `ProductIcon` を一覧で使い、`ProductForm` にラジオボタンの「絵」の欄を足す。

**Tech Stack:** PostgreSQL・Go（net/http・database/sql・lib/pq）・React 19 + TypeScript + Vite・node --test・e2e は Playwright の自前スクリプト（`frontend/e2e/check.mjs`）

**Spec:** `docs/superpowers/specs/2026-12-05-product-icons-design.md`

## Global Constraints

- 値は `blend`・`decaf`・`hojicha`・`giftbox`・`filter`・`sweets` の 6 つと null（絵なし）だけ。データベースに CHECK 制約は付けない（確かめるのは Go）。
- 移行ファイルの番号は **0005**（0004 は未マージの `feature/stocktake-ai` が使う）。
- 空文字の `icon` は null として保存する。6 つ以外の値は 400（ほかの項目と同じ入力エラーの形 `writeValidation`）。
- CSV の書き出し（`productCSVHeader`）には `icon` を入れない。
- 絵のファイルは `frontend/public/icons/products/<値>.webp`、192×192 の WebP、1 枚 20KB 前後（6 枚合計 150KB 以下）。元は `C:\dev\stock-app-icons\transparent\<番号>-<値>.png`（例 `1-blend.png`）。
- 一覧の絵は 48×48、`alt=""`、`loading="lazy"`。絵なしは同じ 48×48 のうすいミントの丸に商品名の最初の 1 文字。
- 販売終了の商品（行の `ended` クラス）は絵もうすくする。
- フォームの「絵」の欄：7 つ（6 枚＋「絵なし」）のラジオボタン。キーボードで選べる。スマホでは折り返す。
- UI の文言・コメントは日本語。CSS クラスは kebab-case。コンポーネントは `src/components/` に 1 ファイル 1 つ、`export default`。

## Review Focus

1. 編集で `icon` を送らない PATCH（ほかの項目だけ変える）→ 今の絵がそのまま残る（Task 2 のテスト `TestUpdateKeepsIcon`）。
2. API が返す値が画面の一覧にない（あとで値を減らした・DB を手で書いた）→ 画面は落ちず「絵なし」の丸を出す（Task 3 の `iconSrc` のテスト）。
3. 商品名が空白や絵文字で始まる → 丸の 1 文字は文字列の最初の 1 文字（サロゲートを割らない）。空なら「？」（Task 3 の `initialOf` のテスト）。
4. 絵を選んだあと「絵なし」に戻して保存 → `icon: null` を送り、一覧が丸に戻る（Task 5 の e2e）。
5. 販売終了の商品の絵 → うすくなり、行の高さがほかと同じ（Task 4 の目で見る確認）。

---

### Task 1: データベースに `icon` の欄を足す

**Files:**
- Create: `database/migrations/0005_product_icon.sql`
- Create: `database/tests/0005_product_icon_test.sql`
- Modify: `database/seed/sample_data.sql`（CF-001・CF-002・TE-001・GD-001 に icon）
- Modify: `database/run-db-tests.ps1`・`backend/main_test.go:26`（`migrationFiles`）・`backend/schema_test.go:22`・`frontend/e2e/run.ps1:48` の次・`deploy/build.ps1:64`・`docs/database.md`・`docs/deploy.md`（0003 を並べている所すべてに 0005 を足す）

**Interfaces:**
- Produces: 列 `products.icon text NULL`（既定 NULL）

- [ ] **Step 1: テストを書く** `0005_product_icon_test.sql`（0003 のテストと同じ書き方）：`icon` を入れずに INSERT すると NULL／`'blend'` を入れて読み出せる／`'anything'` も DB では入る（確かめは Go の役目）。
- [ ] **Step 2: 失敗を確かめる** `pwsh database/run-db-tests.ps1` → 0005 のテストが「列 icon がない」で失敗。
- [ ] **Step 3: 移行を書く** `ALTER TABLE products ADD COLUMN icon text;`（先頭に日本語のコメント：何のための欄か・値は Go で確かめる・0004 を飛ばした理由）。上の一覧の全ファイルに 0005 を足す。`sample_data.sql` は INSERT の列に `icon` を足し、CF-001=`blend`・CF-002=`decaf`・TE-001=`hojicha`・GD-001=`giftbox`・GD-002=NULL。`schema_test.go` は 0001 と seed の間に 0005 を流すようにする（seed が icon を使うため）。
- [ ] **Step 4: 通ることを確かめる** `pwsh database/run-db-tests.ps1` と `pwsh backend/run-tests.ps1` → 全部 PASS。
- [ ] **Step 5: コミット** `git add database docs/database.md docs/deploy.md backend/main_test.go backend/schema_test.go frontend/e2e/run.ps1 deploy/build.ps1` → 「商品の絵の欄（icon）を足す 0005」

### Task 2: API で `icon` を読み書きする

**Files:**
- Create: `backend/product_icon.go`
- Modify: `backend/products.go`（`productJSON`・`productColumns`・`scanProduct`・`productCreate`・`validate`・INSERT）、`backend/product_edit.go`（`update` の switch）
- Test: `backend/products_test.go`・`backend/product_edit_test.go`・`backend/export_test.go`

**Interfaces:**
- Consumes: 列 `products.icon`
- Produces: JSON の `"icon": string | null`（一覧・1 件・登録・編集の返事すべて）。`func checkIcon(f map[string]string, v *string) *string`（空白を取り、空は nil、6 つ以外は `f["icon"] = "絵は一覧の中から選んでください"`）。`var productIcons = []string{"blend", "decaf", "hojicha", "giftbox", "filter", "sweets"}`

- [ ] **Step 1: テストを書く**
  - `TestCreateWithIcon`：`{"icon":"sweets", ...}` で登録 → 201、返事の `icon == "sweets"`。`icon` なしで登録 → `icon` は null。
  - `TestCreateRejectsUnknownIcon`：`"icon":"cake"` → 400、`fields.icon == "絵は一覧の中から選んでください"`。
  - `TestUpdateIcon`：PATCH `{"icon":"filter"}` → 200・`"filter"`。PATCH `{"icon":""}` → null。PATCH `{"icon":null}` → null。PATCH `{"icon":"cake"}` → 400。
  - `TestUpdateKeepsIcon`：icon が `blend` の商品に PATCH `{"name":"新しい名前"}` → `icon` は `blend` のまま。
  - `export_test.go` の既存のヘッダーの確かめが変わらずに通ること（`icon` 列が増えていない）。
- [ ] **Step 2: 失敗を確かめる** `pwsh backend/run-tests.ps1 -run 'Icon'` → FAIL（`icon` が返らない）。
- [ ] **Step 3: 作る** `productColumns` の `sale_price` の次に `icon` を足し、`scanProduct` で `sql.NullString` → `*string`。`productCreate.Icon *string` を `checkIcon` で確かめて INSERT に足す（$9）。`update` の switch に `case "icon":`（`*string` に読み、`set("icon", checkIcon(f, s))`）。
- [ ] **Step 4: 通ることを確かめる** `pwsh backend/run-tests.ps1` → 全部 PASS。
- [ ] **Step 5: コミット** 「商品の絵（icon）を API で読み書きする」

### Task 3: 画面のデータに `icon` を通す

**Files:**
- Create: `frontend/src/productIcons.ts`・`frontend/src/productIcons.test.ts`
- Modify: `frontend/package.json`（`test` に `"src/productIcons.test.ts"` を足す）、`frontend/src/api/client.ts`（`ApiProduct.icon: string | null`）、`frontend/src/store.tsx`（`Product.icon`・`ProductInput.icon`・API からの変換・`productBody`・`productToInput`）、`frontend/src/pages/ProductNewPage.tsx`（`EMPTY.icon = ''`）

**Interfaces:**
- Produces（`productIcons.ts`）：
  - `export const PRODUCT_ICONS: readonly { key: ProductIconKey; label: string }[]`（順と名前：blend「ブレンド」、decaf「カフェインレス」、hojicha「ほうじ茶」、giftbox「ギフト箱」、filter「フィルター」、sweets「焼き菓子」）
  - `export type ProductIconKey = 'blend' | 'decaf' | 'hojicha' | 'giftbox' | 'filter' | 'sweets'`
  - `export function iconSrc(icon: string | null): string | null`（一覧にあれば `/icons/products/<値>.webp`、なければ null）
  - `export function initialOf(name: string): string`（前後の空白を取った最初の 1 文字。`Array.from` で数える。空なら `'？'`）
- Produces（store）：`Product.icon: string | null`、`ProductInput.icon: string`（`''` が絵なし）、`productBody` は `icon: input.icon || null` を送る。

- [ ] **Step 1: テストを書く** `productIcons.test.ts`（node:test・node:assert）：`iconSrc('blend') === '/icons/products/blend.webp'`／`iconSrc(null) === null`／`iconSrc('cake') === null`／`initialOf('  ほうじ茶') === 'ほ'`／`initialOf('🍪クッキー') === '🍪'`／`initialOf('   ') === '？'`／`PRODUCT_ICONS.length === 6`。
- [ ] **Step 2: 失敗を確かめる** `cd frontend; npm test` → FAIL（モジュールがない）。
- [ ] **Step 3: 作る** 上の Interfaces どおり。store の型を足し、変換 2 か所と `productBody` に通す。
- [ ] **Step 4: 通ることを確かめる** `npm test` → PASS、`npm run build` → エラーなし。
- [ ] **Step 5: コミット** 「画面のデータに商品の絵（icon）を通す」

### Task 4: 絵のファイルと一覧の表示

**Files:**
- Create: `frontend/public/icons/products/{blend,decaf,hojicha,giftbox,filter,sweets}.webp`
- Create: `frontend/src/components/ProductIcon.tsx`
- Modify: `frontend/src/pages/ProductListPage.tsx`（`li.product` の中、`product-main` の前に置く）、`frontend/src/index.css`（または一覧のスタイルがあるファイル）

**Interfaces:**
- Consumes: `iconSrc`・`initialOf`（Task 3）、`Product.icon`
- Produces: `export default function ProductIcon({ icon, name, size }: { icon: string | null; name: string; size: number })` → 絵があれば `<img className="product-icon" src alt="" width height loading="lazy">`、なければ `<span className="product-icon product-icon-none" aria-hidden="true">{initialOf(name)}</span>`

- [ ] **Step 1: 絵を作る** Python の Pillow で `transparent\<番号>-<値>.png` を 192×192（LANCZOS）にして WebP（quality 82、透明を保つ）で保存。各ファイルの大きさを表示し、合計 150KB 以下を確かめる（超えたら quality を下げる）。
- [ ] **Step 2: 部品と一覧を作る** 行の左に `<ProductIcon icon={p.icon} name={p.name} size={48} />`。CSS：`.product-icon` は 48×48・縮まない（`flex-shrink: 0`）・`object-fit: contain`。`.product-icon-none` は丸・うすいミント（既存のミントの変数を使う）・文字は中央。`.product.ended .product-icon { opacity: .45 }`。行は絵と本文を横に並べ、390px 幅で崩れない。
- [ ] **Step 3: 確かめる** `npm run build` → エラーなし。開発サーバー（`AUTH_MODE=dev`）で一覧を 1280px と 390px で開き、見本データの 5 件（絵 4・丸 1）・販売終了がうすいことを画面写真で確かめる。開発用 DB には 0005 を流してから見る。
- [ ] **Step 4: コミット** 「商品一覧の行の左に商品の絵を出す」（webp 6 枚を含める）

### Task 5: 登録・編集で絵を選ぶ

**Files:**
- Modify: `frontend/src/components/ProductForm.tsx`（商品名の欄の次に「絵」の欄）、スタイルのファイル
- Test: `frontend/e2e/check.mjs`

**Interfaces:**
- Consumes: `PRODUCT_ICONS`・`iconSrc`（Task 3）、`ProductInput.icon`
- Produces: `<fieldset className="field icon-picker">`・`<legend>絵<span className="opt">任意</span></legend>`・`name="icon"` のラジオ 7 つ（値 `''` のラベル「絵なし」が最後）。各ラベルに 48px の絵と名前。選んだものに枠（`:has(:checked)` かクラス）。ラジオ自体は見た目だけ隠し、フォーカスの枠は見えるようにする。`errors.icon` があれば欄の下に出す。

- [ ] **Step 1: e2e を書く** `check.mjs` に足す：登録画面で「焼き菓子」を選んで登録 → 一覧のその行に `img[src="/icons/products/sweets.webp"]` がある／編集で「絵なし」を選んで保存 → その行に img がなく `.product-icon-none` に商品名の 1 文字目／キーボード（Tab で欄へ、矢印キー）で選び直せる。
- [ ] **Step 2: 失敗を確かめる** `pwsh frontend/e2e/run.ps1` → 新しい確かめが FAIL。
- [ ] **Step 3: 作る** 上の Interfaces どおり。スマホ幅では折り返す（`flex-wrap`）。
- [ ] **Step 4: 通ることを確かめる** `pwsh frontend/e2e/run.ps1` → 全部 OK。`npm test`・`npm run build`・`npm run lint` → エラーなし。390px で欄を画面写真で確かめる。
- [ ] **Step 5: コミット** 「登録・編集の画面で商品の絵を選べるようにする」
