# mise & ざいこ かんたんロケーション（配置図） Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 棚と BOX の配置図（マス目・＋／－）を作り、商品がどの棚のどの BOX にあるかを探せるようにする。有料プランの印（shops.plan）で使える人を分ける。

**Architecture:** マス目の判定（重なり・はみ出し・減らせるか）は、画面用の `frontend/src/location/grid.ts` と Go の API の両方で同じ規則にする。規則の確認用の例は 1 つの JSON（`shared/location-grid-cases.json`）にまとめ、TS と Go の両方のテストで読む。DB は 0002 の SQL で表を足し、テスト SQL で確かめる。

- **第 1 部（今のコードの上に作れる）**：DB と試作品（`frontend/`。仮のデータはブラウザの中だけ）
- **第 2 部（⑥ 実装のあと）**：Go の API。今は Go のコードがないので、URL・エラー・規則だけを決める。ファイルの場所は ⑥ の構成が決まってから、この計画に書き足す

**Tech Stack:** PostgreSQL 17（Docker、5433）・React 19 + TypeScript + Vite + react-router-dom 7・Node 24（`node --test` で .ts をそのまま実行）・Playwright（PC に入っているもの）・Go 1.27（第 2 部）

**Spec:** `docs/superpowers/specs/2026-11-23-location-map-design.md`（承認済み f1b3724）。7-2 の決めごとを含む。

## Global Constraints

- 入れるのは課題2・課題3が終わってから（設計書の冒頭）。課題の提出物のブランチに混ぜない → 作業は `feature/location-map` ブランチで行う
- 床は幅 6〜20・奥行き 4〜16 マス、最初は 12×8。段 1〜8（下から 1 段目）、列 1〜6。BOX の幅は 1〜6 列・高さは 1 段
- 1 店の配置図は 3 つまで。名前は 1〜20 文字（前後の空白を除く）
- 用意する棚：壁ぎわの棚 4×1 マス・3 段 × 3 列／中央の棚（島）2×2 マス・2 段 × 2 列／小さい棚 1×1 マス・2 段 × 1 列。BOX 小・中・大＝1・2・3 列分
- 位置の数え方：床の x・y は左上が 0（x は右へ、y は下へ）。段（tier）と列（col）は 1 から（段は下から、列は左から）
- 1 商品 1 BOX。場所を入れるのは配置図（BOX の中身）からだけ。商品の登録・編集の画面に場所を選ぶ項目を足さない
- 編集は「保存」を押すまで書かない。見取り図と正面の図の編集は配置図 1 つ分でまとめて 1 回の保存
- 消える場所は保存の前に「◯件の商品の場所が未設定になります」と件数と名前を出す。販売終了の商品も数に入れる
- 無料プラン：配置図のメニューは出すが「有料プランの機能です」。作った配置図があれば見るだけ（編集・入れる・出す・移すは不可）。商品の画面の場所の表示は出す
- メニューと画面の名前は「配置図」。画面の文言・コメントは日本語。データは架空のお店
- ボタンと入力欄の高さは 44px 以上。幅 375px で横にはみ出さない
- 試作品に新しいパッケージは入れない

## Review Focus

1. 棚に BOX があり商品が入っている状態で、その棚を消して保存 → 保存の前に、その商品の名前が並んだ確認が出る。やめると何も変わらない（Task 4・Task 6 にテストを入れた）
2. 床のふちに棚を置いたあと床を小さくする → ＋／－の－が押せない（Task 2・Task 5）
3. 幅 375px のスマホ → 床 20×16 でも横にはみ出さず、＋／－と矢印が 44px 以上（Task 7）
4. 有料 → 無料に戻した → 配置図は見られるが、編集・入れる・出すのボタンが出ない。商品の画面の場所の表示は残る（Task 6・Task 7）
5. 同じ配置図を 2 つのタブで開き、両方で保存 → あとの保存は「ほかの画面で変わりました。読み直してください」で止まる（Task 4・第 2 部 Task 9）

---

# 第 1 部：DB と試作品

### Task 1: DB の表（0002_locations.sql）とテスト SQL

**Files:**
- Create: `database/migrations/0002_locations.sql`
- Create: `database/tests/0002_locations_test.sql`

**Interfaces:**
- Produces（第 2 部が使う）：
  - `shops.plan VARCHAR(10) NOT NULL DEFAULT 'free' CHECK (plan IN ('free','paid'))`
  - `layouts (id BIGINT identity PK, shop_id, name VARCHAR(20), floor_w SMALLINT 6..20 DEFAULT 12, floor_d SMALLINT 4..16 DEFAULT 8, entrance_x SMALLINT NULL, entrance_y SMALLINT NULL, version INTEGER NOT NULL DEFAULT 1, created_at, updated_at)`。`UNIQUE (id, shop_id)`・`UNIQUE (shop_id, name)`・入口は 2 つとも空か 2 つとも入っている（CHECK）
  - `shelves (id, shop_id, layout_id, name VARCHAR(20), x SMALLINT >=0, y SMALLINT >=0, w SMALLINT 1..20, d SMALLINT 1..16, tiers SMALLINT 1..8, cols SMALLINT 1..6)`。`FOREIGN KEY (layout_id, shop_id) REFERENCES layouts (id, shop_id) ON DELETE CASCADE`・`UNIQUE (layout_id, name)`・`UNIQUE (id, shop_id)`
  - `boxes (id, shop_id, shelf_id, name VARCHAR(20), tier SMALLINT 1..8, col SMALLINT 1..6, width SMALLINT 1..6, CHECK (col + width - 1 <= 6))`。`FOREIGN KEY (shelf_id, shop_id) REFERENCES shelves (id, shop_id) ON DELETE CASCADE`・`UNIQUE (shelf_id, name)`・`UNIQUE (id, shop_id)`
  - `products.box_id BIGINT NULL`、`FOREIGN KEY (box_id, shop_id) REFERENCES boxes (id, shop_id) ON DELETE SET NULL (box_id)`（**列を指定する**。指定しないと shop_id まで空にしようとして失敗する。PostgreSQL 15 以降の書き方）
  - トリガー `layouts_limit`：INSERT の前に `SELECT 1 FROM shops WHERE id = NEW.shop_id FOR UPDATE` でお店の行をロックしてから数え、3 つあれば `RAISE EXCEPTION 'LAYOUT_LIMIT'`
  - 名前の CHECK は `btrim(name) <> ''`（0001 と同じ書き方）
- 重なり・はみ出し（棚が床の中か、BOX が棚の段・列の中か）は DB では見ない（API の仕事。設計書 5 章）

- [ ] **Step 1: テスト SQL を書く**（0001_constraints_test.sql と同じ形：BEGIN、架空のお店 2 つ、`pg_temp.expect_error`、最後に「すべて合格」と ROLLBACK）。確かめること：
  - 配置図を 3 つ作れて、4 つ目は `LAYOUT_LIMIT` で失敗／となりのお店はそれとは別に 3 つ作れる
  - 床 21×8・5×8・入口の片方だけ・空白だけの名前・同じお店で同じ配置図の名前 → 失敗
  - 段 9・列 7・BOX の列 5＋幅 3 → 失敗
  - となりのお店の BOX を自分のお店の商品に入れる → 失敗
  - BOX を消す → 入っていた商品の box_id が空、shop_id はそのまま
  - 配置図を消す → 棚・BOX も消え、商品の box_id が空
  - 販売終了の商品にも box_id を入れられる・そのまま残る
  - 新しいお店の plan は 'free'、'gold' は失敗

- [ ] **Step 2: 0002 がない状態で実行して失敗を確かめる**

Run（stock-app で）: `docker compose exec -T db psql -U sorosoro -d sorosoro -v ON_ERROR_STOP=1 -f - < database/tests/0002_locations_test.sql`
Expected: `relation "layouts" does not exist` で止まる

- [ ] **Step 3: `database/migrations/0002_locations.sql` を書く**（上の Interfaces どおり。コメントは日本語で、何を守る決まりかを書く）

- [ ] **Step 4: DB を作り直して両方のテストを通す**

Run: `docker compose down -v; docker compose up -d`（健康になるまで待つ）→ 0001 のテストと 0002 のテストを Step 2 と同じ形で実行
Expected: 両方とも最後に「すべて合格」。0001 のテストも壊れていない

- [ ] **Step 5: `docs/database.md` に表 4 つ（shops.plan・layouts・shelves・boxes・products.box_id）と決まりの理由を足す**（「要件との対応」の章に「設計書 2026-11-23」の行）

- [ ] **Step 6: Commit**

```bash
git add database/migrations/0002_locations.sql database/tests/0002_locations_test.sql docs/database.md
git commit -m "DB：配置図の表（layouts・shelves・boxes）と商品の場所・有料プランの印を追加"
```

### Task 2: マス目の判定（grid.ts）と共通の確認例

**Files:**
- Create: `shared/location-grid-cases.json`
- Create: `frontend/src/location/grid.ts`
- Create: `frontend/src/location/grid.test.ts`

**Interfaces:**
- Produces（Task 3〜7 と第 2 部が使う）：

```ts
export type Box = { id: string; name: string; tier: number; col: number; width: number };
export type Shelf = { id: string; name: string; x: number; y: number; w: number; d: number; tiers: number; cols: number; boxes: Box[] };
export type Layout = { id: string; name: string; floorW: number; floorD: number; entrance: { x: number; y: number } | null; version: number; shelves: Shelf[] };
export const LIMITS: { floorW: [6, 20]; floorD: [4, 16]; tiers: [1, 8]; cols: [1, 6]; layoutsPerShop: 3; nameMax: 20 };

export function canPlaceShelf(layout: Layout, shelf: Shelf): boolean;          // 床の中・ほかの棚（同じ id は除く）と重ならない・入口のマスに乗らない
export function canPlaceBox(shelf: Shelf, box: Box): boolean;                  // 段・列の中・同じ段のほかの BOX と重ならない
export function canResizeFloor(layout: Layout, floorW: number, floorD: number): boolean; // 範囲内・すべての棚と入口が中に残る
export function canResizeShelfFront(shelf: Shelf, tiers: number, cols: number): boolean; // 範囲内・すべての BOX が中に残る
export function isEdgeCell(layout: Layout, x: number, y: number): boolean;     // 入口を置けるふちのマスか
export function findFreeSpot(layout: Layout, w: number, d: number): { x: number; y: number } | null; // 左上から 1 行ずつ探して最初に置ける場所
export function findFreeBoxSpot(shelf: Shelf, width: number): { tier: number; col: number } | null;  // 上の段の左から探す
export function removedBoxIds(before: Layout, after: Layout): string[];        // before にあって after にない BOX（棚ごと消えたものも含む）
export function validateLayout(layout: Layout): string | null;                // 全体を確かめ、だめなら理由の文（保存の前に使う）。名前の長さと重なりの名前も見る
```

- `grid.ts` はほかのファイルを import しない（`node --test` でそのまま動かすため）

- [ ] **Step 1: `shared/location-grid-cases.json` を書く**：`{ "canPlaceShelf": [{ "name": "...", "layout": {...}, "shelf": {...}, "expect": true }], "canPlaceBox": [...], "canResizeFloor": [...], "canResizeShelfFront": [...] }`。入れる例：床の右下のすみにぴったり（true）／1 マスはみ出す（false）／となりの棚と 1 マス重なる（false）／となりの棚とすき間 0 で並ぶ（true）／入口のマスに乗る（false）／自分自身との重なりは数えない（true）／BOX 列 3＋幅 2 で列 4 の棚（true）、列 5 の棚に列 4＋幅 2（false）／同じ段の BOX と重なる（false）／違う段なら同じ列でもよい（true）／ふちの棚がある床を 1 マス小さく（false）／BOX のある段を減らす（false）・空いた段を減らす（true）

- [ ] **Step 2: `grid.test.ts` を書く**：JSON の例を全部読んで関数の答えと比べるテストに加え、`findFreeSpot`（空の 12×8 に 4×1 → {x:0,y:0}、左上が埋まっていればその右）、`findFreeBoxSpot`（3 段の棚の最初の BOX → {tier:3,col:1}）、`removedBoxIds`（棚を消すとその棚の BOX が全部入る・BOX を動かしただけなら入らない）、`isEdgeCell`（12×8 の (0,3)・(11,0) は true、(5,4) は false）、`validateLayout`（21 文字の名前・同じ名前の棚 2 つ → 理由の文が返る、正しい配置図 → null）

- [ ] **Step 3: 失敗を確かめる**

Run（frontend で）: `node --test src/location/grid.test.ts`
Expected: FAIL（grid.ts がない）

- [ ] **Step 4: `grid.ts` を書く**（重なりは長方形どうしの判定。数え方は Global Constraints の「位置の数え方」）

- [ ] **Step 5: テストと型チェックを通す**

Run: `node --test src/location/grid.test.ts` と `npx tsc -b`
Expected: 全部 PASS・型のエラーなし

- [ ] **Step 6: Commit**（`shared/location-grid-cases.json`・`frontend/src/location/grid.ts`・`grid.test.ts`、メッセージ「配置図：マス目の判定と共通の確認例」）

### Task 3: 用意する棚・BOX と名前の付け方

**Files:**
- Create: `frontend/src/location/presets.ts`
- Modify: `frontend/src/location/grid.test.ts`（presets のテストを足す）

**Interfaces:**
- Consumes: Task 2 の `Shelf`・`Box`・`Layout`・`findFreeSpot`・`findFreeBoxSpot`
- Produces:

```ts
export type ShelfPresetKey = 'wall' | 'island' | 'small';
export const SHELF_PRESETS: Record<ShelfPresetKey, { label: string; w: number; d: number; tiers: number; cols: number }>;
// wall：「壁ぎわの棚」4×1・3段×3列／island：「中央の棚（島）」2×2・2段×2列／small：「小さい棚」1×1・2段×1列
export const BOX_PRESETS: { label: string; width: number }[]; // 「BOX 小」1・「BOX 中」2・「BOX 大」3
export function nextShelfName(layout: Layout): string; // 使われていない最初の「棚A」「棚B」…「棚Z」、そのあと「棚27」…
export function nextBoxName(shelf: Shelf): string;     // 使われていない最初の「BOX1」「BOX2」…
export function newShelf(layout: Layout, key: ShelfPresetKey, newId: string): Shelf | null; // 置ける場所がなければ null。正面の段×列は空（BOX なし）
export function newBox(shelf: Shelf, width: number, newId: string): Box | null;
```

- [ ] **Step 1: テストを足す**：空の床に wall → 名前「棚A」・{x:0,y:0}・3 段 3 列／棚A があるとき次は「棚B」・棚A を消したらまた「棚A」／床が埋まっていれば null／3 列の棚に BOX 大を 2 つ目 → 1 つ目と同じ段に入らないので次の段へ
- [ ] **Step 2: 失敗を確かめる**（`node --test src/location/grid.test.ts`）
- [ ] **Step 3: `presets.ts` を書く**（`grid.test.ts` から import するため、`presets.ts` が import するのは `./grid.ts` だけにし、拡張子つきで書く。`tsconfig` が拡張子つきの import を許していなければ `allowImportingTsExtensions` を足す）
- [ ] **Step 4: テストと `npx tsc -b` を通す**
- [ ] **Step 5: Commit**（「配置図：用意する棚・BOX と名前の付け方」）

### Task 4: 試作品の仮のデータ（locationStore）

**Files:**
- Create: `frontend/src/mock/locationStore.tsx`
- Modify: `frontend/src/App.tsx`（`StoreProvider` の内側に `LocationStoreProvider` を入れる）

**Interfaces:**
- Consumes: Task 2・3、既存の `useStore()`（商品の一覧と `active`）
- Produces:

```ts
export type Plan = 'free' | 'paid';
export type ProductLocation = { layoutId: string; layoutName: string; shelfId: string; shelfName: string; tier: number; boxId: string; boxName: string };
export type SaveResult = { ok: true; layout: Layout } | { ok: false; code: 'VERSION_CONFLICT' | 'INVALID_LAYOUT' | 'PLAN_REQUIRED'; message: string };
export function useLocationStore(): {
  plan: Plan; setPlan(plan: Plan): void;                 // 試作品だけの切り替え（本番は運営者が SQL で）
  layouts: Layout[];                                      // 保存済みのもの
  createLayout(name: string): { ok: true; id: string } | { ok: false; code: 'LAYOUT_LIMIT' | 'PLAN_REQUIRED' | 'INVALID_NAME'; message: string };
  checkSave(draft: Layout): { unassigned: { id: number; name: string }[] }; // 保存すると場所が空になる商品（販売終了も含む）
  saveLayout(draft: Layout): SaveResult;                  // draft.version が保存済みと違えば VERSION_CONFLICT。成功で version + 1、消えた BOX の商品の場所を空にする
  deleteLayout(id: string): void;
  boxOf(productId: number): string | null;
  productsInBox(boxId: string): { active: Product[]; endedCount: number };
  putProduct(productId: number, boxId: string): { ok: true; movedFrom: ProductLocation | null } | { ok: false; code: 'PLAN_REQUIRED' };
  removeProduct(productId: number): { ok: true } | { ok: false; code: 'PLAN_REQUIRED' };
  locationOf(productId: number): ProductLocation | null;
}
```

- 最初のデータ：plan は 'paid'、架空の配置図「倉庫」1 つ（12×8、入口 {x:11,y:4}、棚A＝壁ぎわ・棚B＝中央、棚A の 2 段目に BOX4 があり CF-001 が入っている）
- 新しい id は `crypto.randomUUID()`
- メッセージの文：LAYOUT_LIMIT「配置図は 3 つまでです。使わない配置図を消してから作ってください。」／PLAN_REQUIRED「有料プランの機能です。」／VERSION_CONFLICT「ほかの画面で変わりました。読み直してください。」

- [ ] **Step 1: e2e で確かめる項目を先に決めて `frontend/e2e/location.mjs` の最初の 3 つを書く**（Task 6 で画面を作るまでは失敗する。ここでは書くだけ）：4 つ目の配置図は作れずメッセージが出る／2 つのタブ相当（同じ下書きを 2 回保存）→ 2 回目は VERSION_CONFLICT の文／棚を消した下書きの checkSave に CF-001 が入る
- [ ] **Step 2: `locationStore.tsx` を書く**（`saveLayout` は最初に `validateLayout` で確かめ、だめなら INVALID_LAYOUT と理由の文）
- [ ] **Step 3: `npx tsc -b` と `npx oxlint` が通る**
- [ ] **Step 4: Commit**（「配置図：試作品の仮のデータ」）

### Task 5: 見取り図と棚の正面の図（編集と見る）

**Files:**
- Create: `frontend/src/pages/LocationPage.tsx`（下書きの state を持つ。見取り図と正面の図を行き来しても下書きが残る）
- Create: `frontend/src/components/location/FloorView.tsx`
- Create: `frontend/src/components/location/ShelfFrontView.tsx`
- Create: `frontend/src/components/location/StepButtons.tsx`（「幅 [－][＋]」の形の共通部品。押せないときは `disabled`）
- Modify: `frontend/src/App.tsx`（`/locations` と `/locations/:layoutId` の 2 つ。`?shelf=&box=` で開く棚と光らせる BOX を受け取る）
- Modify: `frontend/src/components/Layout.tsx`（メニューの「履歴」の後ろに「配置図」）
- Modify: `frontend/src/index.css`

**Interfaces:**
- Consumes: Task 2〜4
- Produces: URL `/locations/:layoutId?shelf=<shelfId>&box=<boxId>` → その棚の正面の図を開き、その BOX を光らせる（Task 6・7 が使う）

画面の決まり（設計書 4-1・4-2）：
- 上に配置図の切り替え（select）と［＋配置図］。見る時は棚をタップで正面の図、［編集する］で編集
- 編集：［棚を置く ▾］（3 種類）・選んだ棚の 幅／奥行き の［－］［＋］・矢印 4 つ・［名前を変える］［消す］・床の 幅／奥行き の［－］［＋］・入口を置く（ふちのマスをタップ）・［保存］
- 正面の図：段／列 の［－］［＋］・［BOX を置く ▾］（小・中・大）・選んだ BOX の 幅［－］［＋］・［←］［→］・上下の段へ［↑］［↓］・［名前を変える］［消す］
- ボタンは `canPlaceShelf` などで押せるか決め、押せないものは disabled（押してからエラーにしない）
- マス目は CSS grid。1 マスの大きさは画面の幅に合わせる（床 20 マスで 375px に収まる）
- 保存のとき：`checkSave` で 1 件以上なら「◯件の商品の場所が未設定になります」と商品名の一覧を出し、［保存する］［やめる］。やめると下書きはそのまま
- 保存しないで別の画面へ行くときは「保存していない変更があります。移動しますか？」（react-router の `useBlocker`）

- [ ] **Step 1: `frontend/e2e/location.mjs` に足す**：壁ぎわの棚を置く → 幅［＋］で 5×1 → 保存 → 再表示しても 5×1／ふちの棚がある床の幅［－］が disabled／正面の図で段［＋］→ 見取り図へ戻る → また正面へ → 段の数が残っている（下書き）／棚A を消して保存 → 確認に「ブレンドコーヒー豆 200g」→［やめる］で棚A が残る
- [ ] **Step 2: 失敗を確かめる**（`npx vite --port 5180` を動かして `node e2e/location.mjs`）
- [ ] **Step 3: 画面を作る**
- [ ] **Step 4: `node e2e/location.mjs`・既存の `node e2e/check.mjs`・`npx tsc -b`・`npx oxlint` が全部通る**
- [ ] **Step 5: Commit**（「配置図：見取り図と棚の正面の図」）

### Task 6: BOX の中身と商品の場所の表示

**Files:**
- Create: `frontend/src/components/location/BoxPanel.tsx`（4-3）
- Create: `frontend/src/components/LocationLabel.tsx`（「場所：倉庫・棚A・2段目・BOX4」。押すと `/locations/:layoutId?shelf=&box=`。場所がなければ「場所：未設定」）
- Modify: `frontend/src/pages/LocationPage.tsx`（見る時に BOX をタップで BoxPanel）
- Modify: `frontend/src/pages/ProductEditPage.tsx`（フォームの上に LocationLabel。フォームの項目は足さない）
- Modify: `frontend/src/pages/ProductListPage.tsx`（商品名の下に小さく LocationLabel。未設定のときは出さない）

**Interfaces:**
- Consumes: Task 4 の `productsInBox`・`putProduct`・`removeProduct`・`locationOf`、Task 5 の URL

画面の決まり：
- BoxPanel：見出し「倉庫・棚A・2段目・BOX4」、販売中の商品（名前・在庫の数）と［出す］、販売終了があれば「販売終了 ◯件」、［商品を入れる］→ 商品名で検索して選ぶ。ほかの BOX に入っていれば「棚B・1段目・BOX2 から移します。よろしいですか？」
- 光らせる：URL の box の BOX に太い枠と背景色（動きは付けない）

- [ ] **Step 1: e2e に足す**：BOX4 に「カフェインレス豆 200g」を入れる → 商品の編集画面に「場所：倉庫・棚A・2段目・BOX4」→ 押すと正面の図で BOX4 に `aria-current="location"`／ほかの BOX に入っている商品を入れると「から移します」の確認／販売終了の商品が入った BOX に「販売終了 1件」
- [ ] **Step 2: 失敗を確かめる**
- [ ] **Step 3: 作る**
- [ ] **Step 4: e2e 2 本・`npx tsc -b`・`npx oxlint` が通る**
- [ ] **Step 5: Commit**（「配置図：BOX の中身と商品の場所の表示」）

### Task 7: 無料プランの表示とスマホの幅

**Files:**
- Modify: `frontend/src/pages/LocationPage.tsx`・`frontend/src/components/location/BoxPanel.tsx`
- Modify: `frontend/src/index.css`
- Modify: `docs/screens.md`（S8「配置図」として 4-1〜4-6 を足す。設計書へのリンク）

画面の決まり（4-6）：
- plan が 'free' で配置図が 0 個：「有料プランの機能です」と 1〜2 行の説明だけ
- plan が 'free' で配置図がある：見るだけ。［編集する］［＋配置図］［商品を入れる］［出す］を出さない
- 試作品だけ：ページの一番下に小さく「試作品：プランを切り替える（有料／無料）」

- [ ] **Step 1: e2e に足す**：無料に切り替え → 編集・入れる・出すのボタンがない／商品の編集画面の場所の表示は残る／配置図を全部消してから無料 → 「有料プランの機能です」／幅 375px で床 20×16 の配置図：`document.documentElement.scrollWidth <= 375`、［＋］［－］と矢印の高さ 44px 以上
- [ ] **Step 2: 失敗を確かめる**
- [ ] **Step 3: 作る**
- [ ] **Step 4: e2e 2 本・`npx tsc -b`・`npx oxlint` が通る。幅 375px と 1280px の画面写真を撮って見る**
- [ ] **Step 5: Commit**（「配置図：無料プランの表示とスマホの幅、画面設計書に S8」）

---

# 第 2 部：Go の API（⑥ 実装のあと）

**着手の前に：** ⑥ でできた Go のパッケージの分け方・テストの書き方・エラーの返し方を見て、下の Task 8〜10 に **Files** を書き足す（この計画をコミットし直す）。下の URL・コード・規則は決定済みなので変えない。
- Go のテストの exe はノートンに誤検知で止められることがある（Win64:Evo-gen）。`go env GOTMPDIR` が `C:\Users\makoto0492\go-tmp`（ノートンの除外済み）になっているか確かめてから `go test` を動かす（2026-11-23 にほかのセッションで設定済み）

決定済みの API（`docs/openapi.yaml` に足す）：

| URL | 動き | エラー |
|---|---|---|
| `GET /api/layouts` | `{ plan, layouts: [{ id, name, version }] }` | — |
| `POST /api/layouts` `{ name }` | 201、空の配置図（12×8） | 403 `PLAN_REQUIRED`／409 `LAYOUT_LIMIT`／422 `INVALID_NAME` |
| `GET /api/layouts/{id}` | 配置図 1 つ分（棚と BOX を含む） | 404 |
| `POST /api/layouts/{id}/check` 配置図 1 つ分 | `{ unassigned: [{ id, name }] }`（何も書かない） | 403／422 `INVALID_LAYOUT` |
| `PUT /api/layouts/{id}` 配置図 1 つ分＋`version` | 200、新しい version の配置図 | 403／409 `VERSION_CONFLICT`／422 `INVALID_LAYOUT` |
| `DELETE /api/layouts/{id}` | 204（商品の場所は DB の SET NULL で空になる） | 403 |
| `PUT /api/products/{id}/box` `{ box_id }` | 200 | 403／404（ほかのお店の BOX も 404） |
| `DELETE /api/products/{id}/box` | 204 | 403 |
| 既存の商品の API | 返す商品に `location`（ProductLocation と同じ項目、snake_case）か `null` を足す。プランに関係なく返す | — |

- 配置図 1 つ分の形：棚・BOX は、今あるものは `id`（数）、新しく置いたものは `tmp_id`（文字）で送る。送られてこなかった棚・BOX は消す
- 無料プランで許すのは GET だけ（作った配置図があれば読める）

### Task 8: マス目の判定（Go）

- Produces: Task 2 と同じ 4 つの判定と `ValidateLayout(l Layout) error`。テストは `shared/location-grid-cases.json` を読んで同じ答えになること（TS と Go で規則がずれないように）
- [ ] テストを書く → 失敗 → 作る → 通る → Commit

### Task 9: 配置図の API

- Consumes: Task 1 の表、Task 8
- テスト（DB を使う結合テスト）：4 つ目は 409 `LAYOUT_LIMIT`／同じ version で 2 回保存 → 2 回目は 409 `VERSION_CONFLICT`／重なる棚 → 422 で DB は何も変わらない／保存で BOX を消すと、その商品の box_id が空・check が同じ商品を返す／棚・BOX の id が保存の前後で変わらない（商品の場所が残る）／無料のお店の POST・PUT・DELETE は 403、GET は 200
- 保存は 1 つのトランザクション。最初に `SELECT version FROM layouts WHERE id = $1 AND shop_id = $2 FOR UPDATE`
- [ ] テストを書く → 失敗 → 作る → 通る → openapi.yaml を直す → Commit

### Task 10: 商品の場所の API と試作品のつなぎ替え

- テスト：ほかのお店の BOX を入れる → 404／無料で PUT・DELETE → 403／商品の一覧の `location` が正しい・無料でも出る
- 試作品の `locationStore` を API に置きかえるのは、ほかの画面を API につなぐときと同じやり方で行う（⑥ のやり方に合わせる）
- [ ] テストを書く → 失敗 → 作る → 通る → e2e を API につないで通す → Commit
