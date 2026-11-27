# しなものノートの見た目をひとふでノートにそろえる 実装計画

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** ログイン画面をひとふでノートと同じ表紙（日よけ＋看板）にし、中の画面の見出し・カードをそろえ、挿絵 3 枚を描き直し、講師向け Excel の画面写真を撮り直して改訂第6版を作る。

**Architecture:** 画面は frontend（Vite＋React＋TS）の LoginPage.tsx と index.css だけを直す。挿絵は Canva で作り webp にして public\illust を差し替える。Excel は第5版をコピーし、L シートの画像だけを COM で差し替える。

**Tech Stack:** React 19・TypeScript・CSS、Canva（MCP）、Playwright（e2e・撮影）、Excel COM（PowerShell 7）

**Spec:** C:\dev\stock-app\docs\superpowers\specs\2026-11-28-hitofude-style-brushup-design.md

## Global Constraints
- 機能・文言・画面の並び・ボタンの名前は変えない（e2e は getByRole の名前で動いている）
- 色は今の :root の変数を使う（ひとふでノートと同じ値：--bg #fbf1e4・--accent #a4441d・--line #e6d3bd・--accent-soft #f4e4d0）
- 絵のルール：人物は手描きの線画（ひとふでノートの表紙 MAHbjFAAFts と同じタッチ）、物はセピア 1 色の水彩＋細いペンの線（C:\dev\shop-ai-app-rename\docs\brand\README.md）。年配の人物・怖い絵は描かない。AI らしい光沢・多色はなし
- 挿絵は運営者に見せて OK をもらってから差し替える
- 第5版のファイルは上書きしない。新しいファイルは C:\Users\makoto0492\Downloads\mise＆ざいこ_要件定義書・サイトレイアウト_改訂第6版.xlsx
- Excel の文章（シートの文字）は変えない（運営者の指示「画像だけ」）。ファイルの作成者の欄は空にする
- コミットは stock-app だけ。プッシュ先はない（ローカルのみ）

## Review Focus
1. 幅 320px：看板の「mise & しなものノート」が枠からはみ出さない（ひとふでノートは clamp と keep-all で 2 行にしている）→ Task 2 の確認に入れる
2. 動きを減らす設定：新しい飾りに動きを入れない（入れないので確認だけ）
3. 日よけの画像が読み込めないとき：alt="" で文字の邪魔をしない
4. 中の画面のカードの枠を変えたとき、未発注（赤の太線）・入荷待ちの印が見分けられるまま → Task 3 の撮影で目で確かめる
5. Excel：差し替えたあとも各 L シートの印刷範囲が画像の下まで入る → Task 5 で PDF を見て確かめる

---

### Task 1: 挿絵 3 枚を Canva で作る（運営者の OK まで）

**Files:**
- Replace: `frontend/public/illust/login.webp`（880×660）、`empty.webp`（640×360 で作り 320×180 で表示）、`done.webp`（88×88 で作り 44×44 で表示）

- [ ] Step 1: Canva の generate-image で各 2 案ずつ作る。題材は設計書のとおり（login＝エプロンの店主が倉庫の棚の前でスマホで在庫を確かめる線画、吹き出し 3 つ：段ボール・チェック・棒グラフ／empty＝空いた棚とこれから置く箱／done＝段ボール箱とチェックの付いたメモ）
- [ ] Step 2: 案を運営者に見せ、選んでもらう（直しの指示があれば作り直す）
- [ ] Step 3: 選んだ絵を書き出し、sharp で webp にして上のサイズで保存
- [ ] Step 4: コミット `git add frontend/public/illust && git commit -m "挿絵 3 枚をアプリシリーズの絵のルールで描き直す（運営者が OK）"`

### Task 2: ログイン画面を表紙（日よけ＋看板）の形にする

**Files:**
- Create: `frontend/public/illust/cover-awning.webp`（C:\Users\makoto0492\OneDrive\ドキュメント\shop-ai-app\public\illustrations\cover-awning.webp をコピー）
- Modify: `frontend/src/pages/LoginPage.tsx`、`frontend/src/index.css`（.login・.login-card・.login-reading・.login-catch・.login-heading・.feature-card・.sample の行）
- Test: `frontend/e2e/check.mjs`

**Interfaces:** なし（クラス名は ひとふでノートと同じ cover / cover-awning / cover-sign / login-logo / login-subtitle / login-catch / login-lead を使う）

- [ ] Step 1: e2e に足す：ログイン画面で `getByRole('heading', { level: 1, name: 'mise & しなものノート' })` が見える／幅 320px で /login の scrollWidth ≤ 320（今の 375px の確認の並びに 320 を足す）
- [ ] Step 2: `pwsh frontend/e2e/run.ps1` → 見出しの確認が失敗する（今の h1 はロゴの部品で名前が違う）
- [ ] Step 3: LoginPage の上を表紙にする：`<div className="cover">` に日よけの img（alt=""）と `.cover-sign`（読みがな → h1.login-logo「mise & しなものノート」（文字。Logo 部品は使わない）→ p.login-subtitle「在庫が見える、小さなお店のノート。」→ p.login-catch「「あれ、まだあったっけ？」はもう不要。」→ p.login-lead「入荷と出荷を記録するだけで、残り少ない商品がすぐわかります。」）。下にバッジは置かない（しなものノートは無料回数の表示がないため。設計書の「小さなバッジ」は置かない判断）
- [ ] Step 4: CSS：ひとふでノートの globals.css 297〜325 行（.cover〜.login-catch-em）と同じ値を移す。.login-heading は左 4px の線、.feature-card は 1px の --line の枠・白・うすい影、.login-card の外枠は消してページの幅いっぱいに（max-width 480px は残す）
- [ ] Step 5: `pwsh frontend/e2e/run.ps1` → 全部合格（46＋足した分）
- [ ] Step 6: 幅 320・375・1280 で撮って目で確かめる（看板が 2 行・はみ出しなし）
- [ ] Step 7: コミット「ログイン画面を ひとふでノートと同じ表紙（日よけ＋看板）にする」

### Task 3: 中の画面の見出し・カードをそろえる

**Files:**
- Modify: `frontend/src/index.css`（h1 のページ見出し、カード類の枠と角丸）

- [ ] Step 1: ページの h1 の左に 4px の --accent の線（ひとふでノートの main h2 と同じ形）。カード（商品のカード・履歴の日のまとまり・まとめて出荷の表）の枠を 1px の --line・角丸 12px・うすい影 `0 1px 4px rgba(80,50,20,.06)` にそろえる。未発注の赤い太線・入荷待ちの印・ボタンは変えない
- [ ] Step 2: `pwsh frontend/e2e/run.ps1` → 全部合格
- [ ] Step 3: S2〜S7 を 375・1280 で撮って目で確かめる（Review Focus 4）
- [ ] Step 4: コミット「中の画面の見出しとカードの枠を ひとふでノートにそろえる」

### Task 4: 画面写真を撮り直す

**Files:**
- 使う：scratchpad\req\run.ps1（一時的な DB・API 8091・Vite 5181）と shot.mjs（番号の丸つきで img\S1〜S7b の pc/sp を撮る）

- [ ] Step 1: `pwsh <scratchpad>\req\run.ps1` → img\S1-pc.png … S7b-sp.png の 16 枚が新しい時刻になる
- [ ] Step 2: 16 枚を目で確かめる（新しい名前・新しい挿絵・番号の丸の位置がずれていない。ずれていれば shot.mjs の位置を直して撮り直す）

### Task 5: 改訂第6版を作る

**Files:**
- Create: C:\Users\makoto0492\Downloads\mise＆ざいこ_要件定義書・サイトレイアウト_改訂第6版.xlsx（と同じ名前の .pdf は作らない）

- [ ] Step 1: 第5版をコピーし、COM で開く。images.json の各シートで、今の Picture を全部消し、finish.ps1 と同じ大きさ・位置の決め方で新しい画像を入れる（S7 は S7b も）。印刷範囲を取り直す。作成者の情報を消して保存
- [ ] Step 2: 確かめる：各 L シートの画像の数が第5版と同じ、PDF に書き出して（scratchpad に）L シートが画像の下まで入っている
- [ ] Step 3: 運営者に第6版の場所を伝える（Excel の文字は旧名のまま、と添える）
