# mise & ざいこ 試作品の使いやすさの見直し Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 試作品 `frontend/` に、画面設計書の 11/17 追加分と 11/19 案（一覧のボタンを1つに・タブ・＋−・日付ごとの履歴・S7 まとめて出荷）を入れる。

**Architecture:** データは今までどおり `src/mock/store.tsx`（ブラウザの中だけ）。業務ルールの判定は store の関数に置き、画面は store を呼ぶだけにする。確認は型チェック・lint と、Playwright で画面を操作するスクリプト `e2e/check.mjs`。

**Tech Stack:** React 19 + TypeScript + Vite + react-router-dom 7。確認用に、PC に入っている Playwright（`%APPDATA%\npm\node_modules\playwright`）。

**Spec:** `docs/screens.md`（S2〜S7。「11/19 案」と 2026-11-17 追加の行）。業務ルールの番号（R1〜R10）は `docs/business-rules.md`。

## Global Constraints

- 画面の文言・コメントは日本語。データは架空のお店（実在のお店のデータを入れない）
- ボタンと入力欄の高さは 44px 以上。幅 375px で横にはみ出さない（screens.md 4 章）
- 新しいパッケージは入れない（試作品のため）
- 業務ルール：在庫はマイナスにしない（R1）、数は 1 以上の整数（R6）、記録は直さず反対の記録を足す（R7）、入荷で発注済みの印が外れる（R9）、販売終了の商品は発注済みにできない（R9）
- アプリ名は「mise & ざいこ」

## Review Focus

1. S7 で1行だけ在庫が足りない → どれも記録されず、その行にエラーが出る（Task 5 の確認に入れた）
2. S7 で同じ画面のまま2回［まとめて記録する］を押す → 2回目は記録されない（確認画面から戻ると入力が空になる。Task 5）
3. 訂正の訂正（訂正の記録をもう一度訂正）→ 訂正ボタンを出さない（Task 4）
4. 出荷で［＋］を押し続ける → 在庫の数で止まる（Task 3）
5. 販売終了の商品 → 一覧のタブ・S5・S7 の選択肢に出ない、発注済みボタンも出ない（Task 2・3・5）

---

### Task 1: store に発注済み・訂正・まとめて出荷を足す

**Files:**
- Modify: `frontend/src/mock/store.tsx`

**Interfaces:**
- Produces:
  - `Product.orderedAt: string | null`（`'2026-11-18'` の形）。初めのデータ：CF-002 は `'2026-11-18'`、ほかは `null`
  - `Movement.correctsId: number | null`
  - `type OrderState = 'unordered' | 'waiting' | 'none'`、`orderState(p: Product): OrderState`（販売中かつ残り少ないかつ印なし＝unordered、販売中かつ印あり＝waiting）
  - `setOrdered(id: number, on: boolean): void`（販売終了なら何もしない）
  - `recordMovement(productId, kind, quantityText, note, correctsId?: number | null)` の戻り値を `{ ok: true; id: number; unmarked: boolean } | { ok: false; errors }` に（入荷で印を外したら `unmarked: true`）
  - `isCorrected(m: Movement, movements: Movement[]): boolean`（その記録を訂正した記録があるか）
  - `type BulkRow = { productId: number; quantityText: string }`
  - `validateBulkOut(rows: BulkRow[]): { ok: true; lines: { product: Product; quantity: number; after: number }[] } | { ok: false; rowErrors: Record<number, string>; message?: string }`（空の欄は無視。全部空なら `message: '数を入れた商品がありません'`）
  - `recordBulkOut(rows: BulkRow[], note: string): { ok: true; count: number } | { ok: false; rowErrors: Record<number, string>; message?: string }`（全部か、1つも記録しない）

- [ ] **Step 1:** 上の型と関数を足す。訂正は R7：もとの記録と反対の種類で、登録（initial）の訂正は不可、すでに訂正された記録の訂正も不可（エラー `'この記録は訂正できません'`）
- [ ] **Step 2:** `cd frontend; npm run build` → エラーなし（画面側の呼び出しが合わなければ、この Task の中で直す）
- [ ] **Step 3:** コミット `試作品：store に発注済みの印・訂正・まとめて出荷を追加`

### Task 2: メニューと S2 商品一覧

**Files:**
- Modify: `frontend/src/components/Layout.tsx`、`frontend/src/pages/ProductListPage.tsx`、`frontend/src/index.css`

**Interfaces:**
- Consumes: `orderState`、`setOrdered`（Task 1）

- [ ] **Step 1:** メニューを「商品一覧・入出荷・まとめて出荷（`/moves/bulk`）・履歴」にする
- [ ] **Step 2:** 一覧の上を、件数つきのタブ［すべて］［未発注］［入荷待ち］にし、その下に「在庫の金額（仕入れ価格）：27,500円（未入力 1 件を除く）」を1行で出す。その下に「在庫は最後に出荷を記録した時点の数です」（R10）
- [ ] **Step 3:** 並び順：未発注 → 入荷待ち → そのほか（それぞれ商品コード順）。入荷待ちは「入荷待ち」の印と弱めの色
- [ ] **Step 4:** カードのボタンは［入出荷］だけ。未発注の商品だけ小さく［発注済みにする］。入荷待ちには「発注済み 11/18」と小さい［印を外す］（`window.confirm` で確認）。カードのボタン以外を押すと `/products/:id/edit`、右に「›」
- [ ] **Step 5:** `npm run build` と `npm run lint` → エラーなし
- [ ] **Step 6:** コミット `試作品：一覧をタブとボタン1つに、発注済みの印を追加`（まだコミットしていない名前の変更 `index.html`・`LoginPage.tsx` も一緒に入れる）

### Task 3: S5 入出荷（＋−・続けて記録・訂正から開く）

**Files:**
- Modify: `frontend/src/pages/StockMovePage.tsx`、`frontend/src/index.css`

**Interfaces:**
- Consumes: `recordMovement(..., correctsId)` と戻り値の `unmarked`（Task 1）
- Produces: URL `/moves/new?corrects=<movementId>` で訂正として開く（Task 4 が使う）

- [ ] **Step 1:** 種類は2つの大きなボタン（`aria-pressed`）。数の欄の左右に［−］［＋］（44px 以上）。［−］は 1 未満にしない。出荷のとき、数が今の在庫と同じなら［＋］を `disabled`
- [ ] **Step 2:** 記録したら画面に残り、お知らせ「「〇〇」を出荷しました（3 個）」を出す。入荷で印が外れたら「発注済みの印を外しました」も足す（R9）。商品と数は空・1 に戻し、種類とメモは残す（R10）
- [ ] **Step 3:** `?corrects=` で開いたら、商品・反対の種類・同じ数・メモ「訂正：11/12 17:10 の記録」を入れ、上に「訂正の記録です。数を確かめてから記録してください」（R7）
- [ ] **Step 4:** `npm run build`・`npm run lint` → エラーなし
- [ ] **Step 5:** コミット `試作品：入出荷に＋−と訂正を追加し、続けて記録できるように`

### Task 4: S6 履歴（日付ごと・訂正ボタン）

**Files:**
- Modify: `frontend/src/pages/HistoryPage.tsx`、`frontend/src/index.css`

- [ ] **Step 1:** 日付ごとの見出し「11月19日（木）」と、横に「入荷 ＋10 ／ 出荷 −6」。1行は時刻だけ
- [ ] **Step 2:** 入荷・出荷の行に［訂正］（`/moves/new?corrects=<id>`）。登録の行、販売終了の商品の行、訂正の記録の行、すでに訂正された行には出さない。訂正された行には「訂正済み」の印
- [ ] **Step 3:** `npm run build`・`npm run lint` → エラーなし
- [ ] **Step 4:** コミット `試作品：履歴を日付ごとにまとめ、訂正ボタンを追加`

### Task 5: S7 まとめて出荷（新しい画面）

**Files:**
- Create: `frontend/src/pages/BulkOutPage.tsx`
- Modify: `frontend/src/App.tsx`（`/moves/bulk`）、`frontend/src/index.css`

**Interfaces:**
- Consumes: `validateBulkOut`、`recordBulkOut`（Task 1）

- [ ] **Step 1:** 入力：日付（初めは今日）とメモ（初めは「11/19 販売分」、日付を変えるとメモも「M/D 販売分」に変わる）、絞り込みの欄、販売中の商品の行（商品名・今の在庫・数の欄）
- [ ] **Step 2:** ［確かめる］→ `validateBulkOut`。エラーは行の下に出し、上に「入力を直してください。記録はしていません。」。OK なら確認の表示「ブレンドコーヒー豆 200g　3 個　在庫 24 → 21」と［まとめて記録する］［戻って直す］
- [ ] **Step 3:** ［まとめて記録する］→ `recordBulkOut` → `/` へ移り「3 件の出荷を記録しました」
- [ ] **Step 4:** `npm run build`・`npm run lint` → エラーなし
- [ ] **Step 5:** コミット `試作品：S7 まとめて出荷を追加`

### Task 6: S3・S4（発注点の目安・S4 の上のボタン）

**Files:**
- Modify: `frontend/src/components/ProductForm.tsx`、`frontend/src/pages/ProductEditPage.tsx`

- [ ] **Step 1:** 発注点の欄の下に「目安：1 日に売れる数 × 届くまでの日数 ＋ 予備（例：2 × 3 ＋ 4 ＝ 10）」（R8）
- [ ] **Step 2:** S4 の上に［入出荷］（`/moves/new?product=id`、販売中だけ）と［履歴を見る］（`/history?product=id`）
- [ ] **Step 3:** `npm run build`・`npm run lint` → エラーなし
- [ ] **Step 4:** コミット `試作品：発注点の目安と、編集画面の入出荷・履歴ボタン`

### Task 7: 画面を操作して確かめる・設計書に結果を書く

**Files:**
- Create: `frontend/e2e/check.mjs`
- Modify: `docs/screens.md`（5 章に 11/19 の確認結果を足す）

- [ ] **Step 1:** `check.mjs`（Playwright、`http://localhost:5180`、ログインしてから操作）で次を確かめ、1つでも違えば終了コード 1：
  - 一覧のタブ：すべて 5・未発注 2・入荷待ち 1（初めのデータ）
  - CF-002 を 5 個入荷 → 入荷待ちから外れ「発注済みの印を外しました」
  - 出荷で在庫 4 の商品の［＋］が 4 で押せなくなる
  - S7：CF-001 に 3、TE-010 に 99 → どれも記録されず TE-010 の行にエラー
  - S7：CF-001 に 3、TE-010 に 2 → 一覧に「2 件の出荷を記録しました」、CF-001 の在庫 21
  - 履歴の［訂正］→ S5 に反対の種類と「訂正の記録です」。記録すると、もとの行に「訂正済み」、［訂正］が消える
  - 幅 375px で、どの画面も `document.documentElement.scrollWidth <= 375`
- [ ] **Step 2:** dev サーバーを動かして `node e2e/check.mjs` → 全部「OK」
- [ ] **Step 3:** 各画面の写真（PC 1280・スマホ 390）を撮って運営者に見せる
- [ ] **Step 4:** screens.md 5 章に確認の表を足す。コミット `試作品：11/19 の見直しを画面操作で確認`
