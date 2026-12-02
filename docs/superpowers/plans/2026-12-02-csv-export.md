# CSV の書き出し 実装計画

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在庫・売上（月）・入出荷の記録（月）を、Excel で開ける CSV としてダウンロードできるようにする。

**Architecture:** Go の API に CSV を返す 3 つの URL を足す（`requireIdentity` の内側。お店の分だけ）。共通の書き出し（BOM・CRLF・ファイル名・数式の注入の対策）は 1 つのファイルにまとめる。画面は通行証を付けて fetch し、Blob をファイルとして保存させる。

**Tech Stack:** Go 1.27（`encoding/csv`・`net/http`・PostgreSQL 17）、React 19 + TypeScript + Vite、e2e は Playwright（`pwsh frontend/e2e/run.ps1`）。

**Spec:** `docs/superpowers/specs/2026-12-02-csv-export-design.md`（41ba5bc）

## Global Constraints

- コメント・画面の文言・コミットメッセージ・資料は日本語。
- CSV：先頭に BOM（`﻿`）、改行は CRLF、`encoding/csv` で書く。`Content-Type: text/csv; charset=utf-8`、`Content-Disposition: attachment; filename="export.csv"; filename*=UTF-8''<url.PathEscape(日本語の名前)>`。
- ファイル名：`在庫_YYYY-MM-DD.csv`（日本時間の今日）、`売上_YYYY年M月.csv`、`入出荷_YYYY年M月.csv`（月は 0 を付けない。例 `2026年11月`、`2026年3月`）。
- 文字の欄（商品コード・商品名・仕入れ先・メモ）が `=` `+` `-` `@` タブ `\r` で始まるときは、先頭に `'` を付ける。数の欄・日付の欄はそのまま。
- 金額は記号・カンマなしの整数。値がないときは空の欄。合計の行は入れない。バーコードの列は入れない。
- 月の形の確かめは売上の API と同じ（`^[0-9]{4}-(0[1-9]|1[0-2])$`、2000〜2100 年）。だめなら `writeValidation(w, map[string]string{"month": "月は 2026-11 の形で指定してください"})`。
- ほかのお店の行は絶対に出さない（`identityFrom(r).ShopID` で絞る）。401 / 403 はほかの API と同じ。
- 既存のテスト（`pwsh backend/run-tests.ps1`・`pwsh database/run-db-tests.ps1`・`cd frontend; npm test; npm run lint; npx tsc -b`・`pwsh frontend/e2e/run.ps1` の 92 項目）は全部通ったままにする。
- `git add -A` は使わない。ブランチ `feature/csv-export`。リモートはない（プッシュしない）。`.env` は開かない。

## Review Focus

1. 商品名・メモにカンマ・改行・`"` が入っている → Excel で 1 行のまま正しく読める（`encoding/csv` が囲む）。Task 1・2 のテストで確かめる。
2. メモが `=HYPERLINK(...)` や `-1+1` で始まる → 先頭に `'` が付き、式として動かない。Task 1 の `safeText` のテスト。
3. その月に記録・売上が 1 件もない → 見出しの行だけの CSV（200）。エラーにしない。Task 2 のテスト。
4. 月の境目：日本時間 12/1 0:30 に記録したもの（UTC では 11/30）→ 入出荷は 12 月の CSV に入る。Task 2 のテスト。
5. 書き出しの途中でログインの期限が切れる（401）→ 画面は移らず、理由の文と［ログインし直す］。Task 3 の e2e。

---

### Task 1: CSV の共通部分と在庫の書き出し

**Files:**
- Create: `backend/export_csv.go`（共通：`writeCSV`・`safeText`・`validMonth`・`monthLabel`）、`backend/export_products.go`、`backend/export_test.go`
- Modify: `backend/main.go`（`newHandler` に `GET /api/exports/products.csv`）、`backend/report_sales.go`（月の確かめを `validMonth` に置きかえる。動きは変えない）、`docs/openapi.yaml`（products.csv）

**Interfaces:**
- Produces（Task 2 が使う）：
  - `func writeCSV(w http.ResponseWriter, filename string, header []string, rows [][]string)` — ヘッダーを付けて BOM＋CRLF で書く
  - `func safeText(s string) string`
  - `func validMonth(month string) bool`
  - `func monthLabel(month string) string` — `"2026-11"` → `"2026年11月"`、`"2026-03"` → `"2026年3月"`
  - `func (h *productHandler) exportCSV(w http.ResponseWriter, r *http.Request)`
- 列（在庫）：`商品コード,商品名,在庫,発注点,在庫が少ない,仕入れ先,仕入れ価格,売値,在庫の金額,状態,発注`
  - 在庫が少ない：`is_low` なら `少ない`、ちがえば空
  - 状態：`active` → `販売中`、`ended` → `販売終了`
  - 発注：`order_state` が `waiting` → `発注済み（YYYY-MM-DD）`（`ordered_at` の日本時間の日付）、`unordered` → `未発注`、それ以外は空
  - 並び：`ORDER BY code`。販売終了も含める。既存の `productColumns`・`scanProduct` を使う

- [ ] **Step 1: テストを書く**（`export_test.go`）
  - `TestSafeText`：表で `"=1+1"→"'=1+1"`・`"+81"→"'+81"`・`"-3"→"'-3"`・`"@x"→"'@x"`・`"\tA"→"'\tA"`・`"深煎り"→"深煎り"`・`""→""`
  - `TestMonthLabel`：`"2026-11"→"2026年11月"`、`"2026-03"→"2026年3月"`
  - `TestExportProducts`：商品を 3 つ作る（1 つは仕入れ価格なし・1 つは販売終了・1 つは名前が `豆, "深煎り"\n300g`・1 つは発注済み）→ `GET /api/exports/products.csv` が 200、`Content-Type` が `text/csv; charset=utf-8`、`Content-Disposition` に `filename*=UTF-8''` と `%E5%9C%A8%E5%BA%AB_`（「在庫_」）、本文が `﻿商品コード,商品名,在庫,発注点,在庫が少ない,仕入れ先,仕入れ価格,売値,在庫の金額,状態,発注\r\n` で始まる。`csv.NewReader`（BOM を外して）で読むと行数＝商品数＋1、商品コード順、カンマと改行の入った名前がそのまま 1 つの欄、仕入れ価格なしの行は仕入れ価格と在庫の金額が空、販売終了の行は `販売終了`、発注済みの行は `発注済み（` で始まる。
  - `TestExportProducts_ほかのお店は出ない`：`otherShopID` の商品があっても出ない。
- [ ] **Step 2: 失敗を見る** — `pwsh backend/run-tests.ps1`（未定義で失敗）
- [ ] **Step 3: 実装** — 上の Interfaces どおり。`writeCSV` は `w.Write([]byte("﻿"))` のあと `csv.NewWriter(w)`・`UseCRLF = true`・`Flush` と `Error()` を確かめる（ヘッダーを書いたあとなのでエラーはログだけ）。日本時間は `time.LoadLocation("Asia/Tokyo")`（読めなければ `time.FixedZone("JST", 9*3600)`）。
- [ ] **Step 4: 通るのを見る** — `pwsh backend/run-tests.ps1` 全部 PASS。`gofmt -l backend` が空。
- [ ] **Step 5: openapi.yaml** に `/api/exports/products.csv`（200 `text/csv`、401、403）を足す。YAML として読めることを確かめる。
- [ ] **Step 6: コミット** — 「API：在庫を CSV で書き出す（BOM・CRLF・数式の注入の対策）」

### Task 2: 売上と入出荷の記録の書き出し

**Files:**
- Create: `backend/export_reports.go`
- Modify: `backend/report_sales.go`（集計を `querySales` に切り出し、`sales` ハンドラーはそれを使う。JSON の中身は変えない）、`backend/main.go`、`backend/export_test.go`、`docs/openapi.yaml`

**Interfaces:**
- Consumes: Task 1 の `writeCSV`・`safeText`・`validMonth`・`monthLabel`
- Produces:
  - `func querySales(ctx context.Context, db *sql.DB, shopID int64, month string) (salesReportJSON, error)`
  - `func (h *movementHandler) exportSalesCSV(w, r)` — `GET /api/exports/sales.csv?month=YYYY-MM`
  - `func (h *movementHandler) exportMovementsCSV(w, r)` — `GET /api/exports/movements.csv?month=YYYY-MM`
- 列（売上）：`月,商品コード,商品名,販売数,売上,仕入れの合計,粗利`。並びは `querySales` の items の順（画面と同じ）。値がなければ空。
- 列（入出荷）：`記録した日時,営業日,種類,商品コード,商品名,数,記録後の在庫,訂正,メモ`
  - 月：`m.created_at` を日本時間にした日付がその月の中（`(m.created_at AT TIME ZONE 'Asia/Tokyo')` が `月の 1 日 0:00` 以上・次の月の 1 日未満）
  - 並び：`ORDER BY m.created_at, m.id`（古い順）。既存の `movementSelect`・`scanMovement` を使う
  - 記録した日時：`created_at` を日本時間で `2006-01-02 15:04`
  - 種類：`initial`→`登録`、`in`→`入荷`、`out`→`出荷`
  - 数：`out` は `-数`、それ以外は `数`
  - 訂正：`corrects_id` あり→`訂正の取り消し`、`replaces_id` あり→`訂正後`、`is_corrected`→`訂正済み`、どれもなければ空（この順で最初に当たるもの）

- [ ] **Step 1: テストを書く**
  - `TestExportSales_画面と同じ数字`：売値・仕入れ価格のある商品と、売値のない商品に 2026-11 の出荷を入れる → `querySales` の結果（＝`GET /api/reports/sales?month=2026-11`）と、CSV の各行の販売数・売上・仕入れの合計・粗利が一致。売値のない行は売上・粗利が空。ファイル名は `売上_2026年11月.csv`（PathEscape したもの）。
  - `TestExportMovements`：2026-11 に入荷・出荷・訂正（取り消し＋訂正後）を入れ、`created_at` を `'2026-11-30 23:59+09'` と `'2026-12-01 00:30+09'` にした記録も入れる → 11 月の CSV に 11/30 23:59 の行があり、12/1 0:30 の行はない。出荷の数は `-3` の形、種類と訂正の言葉、メモの `=1+1` は `'=1+1`、古い順。ファイル名は `入出荷_2026年11月.csv`。
  - `TestExport_記録のない月は見出しだけ`：`month=2001-01` の売上・入出荷 → 200、BOM＋見出しの 1 行だけ。
  - `TestExport_月の形がちがう`：`month=2026-13`・`month=` → 400 で `月は 2026-11 の形で指定してください`。
  - `TestExportMovements_ほかのお店は出ない`。
  - 既存の `report_sales_test.go` は変えずに全部通ること（切り出しで JSON が変わっていない証拠）。
- [ ] **Step 2: 失敗を見る** — `pwsh backend/run-tests.ps1`
- [ ] **Step 3: 実装** — 上の Interfaces どおり。
- [ ] **Step 4: 通るのを見る** — `pwsh backend/run-tests.ps1` 全部 PASS。`gofmt -l backend` が空。
- [ ] **Step 5: openapi.yaml** に 2 つの URL（`month` の引数、200 `text/csv`、400、401、403）。
- [ ] **Step 6: コミット** — 「API：売上と入出荷の記録を月ごとに CSV で書き出す」

### Task 3: 画面のボタンと資料

**Files:**
- Modify: `frontend/src/api/client.ts`（`download`）、`frontend/src/store.tsx`（`exportCsv`）、`frontend/src/pages/ProductListPage.tsx`、`frontend/src/pages/SalesPage.tsx`、`frontend/src/pages/HistoryPage.tsx`、`frontend/src/index.css`（必要なら）、`frontend/e2e/check.mjs`、`docs/screens.md`（S2・S6・S9）、`docs/requirements.md`（2つ目の版の CSV：書き出しは作った・取り込みは未着手）、`docs/business-rules.md`（書き出しの月：売上は営業日、入出荷は記録した日時）

**Interfaces:**
- Consumes: Task 1・2 の 3 つの URL
- Produces:
  - `client.ts`：`export async function download(path: string): Promise<ApiResult<{ blob: Blob; filename: string | null }>>` — `api()` と同じ通行証・同じエラーの形（NETWORK・401 の文も同じ）。`filename` は `Content-Disposition` の `filename*=UTF-8''…` を `decodeURIComponent` したもの、読めなければ null
  - `store.tsx`：`exportCsv: (path: string, fallbackName: string) => Promise<string | null>`（失敗の文を返す。成功は null）。401 は既存の `noteUnauthorized` を通す。保存は `URL.createObjectURL` → 一時的な `<a download>` を押す → `revokeObjectURL`
- ボタン（文言はこのとおり）：
  - S2 商品一覧：［在庫を CSV で書き出す］ → `/api/exports/products.csv`、代わりの名前 `在庫_<日本時間の今日 YYYY-MM-DD>.csv`
  - S9 売上・粗利：［この月を CSV で書き出す］ → `/api/exports/sales.csv?month=<画面の月>`、代わりの名前 `売上_<YYYY年M月>.csv`
  - S6 在庫の履歴：月を選ぶ欄（`<input type="month">`、`aria-label="書き出す月"`、初めは日本時間の今月）と［この月を CSV で書き出す］ → `/api/exports/movements.csv?month=<選んだ月>`、代わりの名前 `入出荷_<YYYY年M月>.csv`
  - （代わりの名前は、サーバーの名前が読めなかったときだけ使う。設計書「同じ形の名前」）
  - 押している間は文言を「書き出し中…」にして押せなくする。失敗したらボタンの近くに `<p className="error" role="alert">` で文

- [ ] **Step 1: 実装**（上のとおり。ボタンは目立たせすぎない `button ghost` 系）
- [ ] **Step 2: e2e を足す**（`check.mjs`、ログイン後のどこか）
  - 3 つのボタンそれぞれ：`page.waitForEvent('download')` → `suggestedFilename()` が `在庫_` で始まり `.csv` で終わる／`売上_<画面の月のラベル>.csv`／`入出荷_<今月のラベル>.csv`。保存した中身の先頭が `﻿商品コード,`／`﻿月,`／`﻿記録した日時,`。
  - 401：`/api/exports/products.csv` を 401 にして押す → 「ログインの期限が切れました。もう一度ログインしてください」と［ログインし直す］が出て、URL は `/products` のまま。
- [ ] **Step 3: 確かめる** — `cd frontend; npm test; npm run lint; npx tsc -b` がエラーなし。`pwsh frontend/e2e/run.ps1` が全部 OK（92＋足した分）。
- [ ] **Step 4: 資料を直す**（screens・requirements・business-rules）
- [ ] **Step 5: コミット** — 「画面：在庫・売上・入出荷を CSV で書き出すボタン（e2e 合格）」
