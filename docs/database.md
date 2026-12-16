# DB設計書：mise & しなものノート（お店の在庫・商品管理アプリ）

- 作成日：2026-11-17
- 状態：承認済み（2026-11-19 運営者が OK）。同じ日に、承認済みの要件定義（業務フロー・F8・R7〜R10）に合わせて書き直した
- もとにした書類：[requirements.md](./requirements.md)、[business-rules.md](./business-rules.md)、[screens.md](./screens.md)
- テーブルを作る SQL：[database/migrations/0001_init.sql](../database/migrations/0001_init.sql)
- 決まりのテスト：[database/tests/0001_constraints_test.sql](../database/tests/0001_constraints_test.sql)（2026-11-19 に 28 項目すべて合格）
- 2026-11-28 講師の指摘への対応（2026-11-28 運営者が OK）：[database/migrations/0002_feedback.sql](../database/migrations/0002_feedback.sql) と 11 章。テストは [database/tests/0002_feedback_test.sql](../database/tests/0002_feedback_test.sql)（12 項目すべて合格。0001 のテストも 0002 のあとで合格）。まとめて流すのは `pwsh database/run-db-tests.ps1`
- データベース：PostgreSQL 17（開発中は Docker。`127.0.0.1:5433`）
- 2026-12-07 講師の指摘 3 回目への対応（運営者の OK 待ち）：[database/migrations/0006_feedback3.sql](../database/migrations/0006_feedback3.sql) と 14 章。テストは [database/tests/0006_feedback3_test.sql](../database/tests/0006_feedback3_test.sql)・移行のテスト（0006_migration_seed.sql・0006_migration_check.sql）。同じ日に、1・2・4・5・6 章を 0002・0003・0005・0006 を入れた今の形に書き直した
- 流す SQL は番号の順：0001_init → 0002_feedback → 0003_stocktake → 0005_product_icon → 0006_feedback3（0004 は AI の機能のブランチで使う番号。そのブランチを入れるときに入る）
- 画面の項目と、この章の列の対応：[screen-db-mapping.md](./screen-db-mapping.md)

## 1. テーブルの一覧

| テーブル | 保存するもの | 増え方 | 作った SQL |
|---|---|---|---|
| shops（お店） | お店 | 最初の版は 1 行（運営者が作る） | 0001 |
| shop_users（お店の利用者） | どの利用者（Cognito の sub）が、どのお店を使えるか | 最初の版は 1 行（店主） | 0001 |
| products（商品） | 商品・今の在庫・発注点・発注済みの印・発注を取り消した日・値段・絵 | 商品を登録するたびに 1 行 | 0001（0002・0005 で列を足した） |
| movement_kinds（記録の種類） | 登録・入荷・出荷・棚卸し・破損の種類 | 種類を足すときだけ（今は 5 行） | 0001（0003・0006 で行を足した） |
| stock_movements（在庫の記録） | 在庫の増減の履歴と訂正。出荷・破損はその時の値段も | 登録・入荷・出荷・破損・棚卸し・訂正のたびに 1 行。直さない・消さない | 0001（0002・0006 で列を足した） |
| stocktakes（棚卸しの回） | 1 回の棚卸しの日・数えた数・ロスの合計・メモ | 棚卸しを確定するたびに 1 行。直さない・消さない | 0003 |
| stocktake_items（棚卸しのズレ） | 1 回の棚卸しで、ズレのあった商品ごとの帳簿・数えた数・金額・原因のメモ | ズレのあった商品ごとに 1 行。直さない・消さない | 0003 |

- 利用者の名簿とパスワードは AWS Cognito が持つので、このデータベースには作らない（業務ルール 7 章・R12）。
- 最初の版の画面と機能は 1 店のまま。お店の表は、こみせレジと同じデータベースを使うための土台（要件定義 3 章「作らないもの」）。

## 2. 要件とテーブルの対応

要件定義の機能（F1〜F8）と業務フロー（2-2）が、どのテーブルのどの列を使うか。

| 機能 | 業務フロー | 読む・書くテーブル | 使う列・処理 |
|---|---|---|---|
| F1 商品の一覧 | 1・2（開店前に一覧を見る） | products を読む | 販売中（status = 'active'）の商品。在庫の金額は cost_price × stock。並び順と「未発注」「入荷待ち」は 3 章の判定 |
| F2 商品の登録 | ときどき A | products に 1 行、stock_movements に「登録」を 1 行 | 最初の在庫数を stock と、登録の記録の quantity・stock_after に入れる |
| F3 商品の編集・販売終了 | ときどき B・C | products を更新 | stock 以外を更新する（R3）。発注点（reorder_point）を変えても記録は足さない（R8）。販売終了は status = 'ended' にし、ordered_at を空にする |
| F4 入荷・出荷・破損の記録 | 6（入荷）・7（閉店後の出荷・破損） | products の stock を更新し、stock_movements に 1 行（まとめてなら商品ごとに 1 行） | 1 つのトランザクションで行う（5 章）。入荷なら ordered_at を空にする（R9）。business_date に選んだ日。出荷・破損は sale_price・cost_price に商品の今の値段を写す（2026-12-07） |
| F5 在庫の履歴 | ときどき D（訂正） | stock_movements を読む | API は新しい順（occurred_at DESC, id DESC）で返す。画面は日の見出し（business_date、なければ起きた日）で分ける |
| F9 売上・粗利 | 8（月末） | stock_movements を読む（products は商品名・コードのため） | 出荷（out）と出荷の取り消しの記録の quantity × sale_price・cost_price を月ごとに足す。破損（damage）は入れない（2026-12-07） |
| F10 記録の訂正 | ときどき D（訂正） | stock_movements に取り消し 1 行（corrects_id）と訂正後 1 行（replaces_id）、products の stock を更新 | 1 つのトランザクション。値段の写し方は 14 章 |
| 棚卸し | 月末 | stocktakes に 1 行、stocktake_items と stock_movements（count）にズレのあった商品ごとに 1 行、products の stock を更新 | 1 つのトランザクション（12 章） |
| F6 ログイン | 1 | shop_users を読む | 通行証の sub から、使えるお店を決める（6 章） |
| F7 ほかのアプリへのリンク | ― | ― | データベースは使わない |
| F8 発注済みの印 | 4（発注した商品に印を付ける） | products を更新 | ordered_at に印を付けた時刻を入れる。外すときは空にする |

- 業務フローの 3（仕入れ先に発注する）と 5（納品書と照らす）は、アプリの外の作業なので、データベースには何も残さない。
- 業務フローの 7（閉店後のまとめての出荷）は、商品ごとに 1 行ずつ出荷の記録を足す。メモ（note）に「11/17 販売分」のように日付を入れる（R10）。2026-11-29 から、選んだ日は business_date にも入れる。2026-12-07 から、まとめて入荷・まとめて破損も同じ形で足す。

## 3. 「残り少ない」「未発注」「入荷待ち」の判定（R4・R9）

判定の結果は列に持たず、一覧を出すたびに products の列から計算する。数が変わるたびに印を書き直す手間とずれを防ぐため。

| 表示 | 条件 |
|---|---|
| 在庫なし（2026-12-07） | status = 'active' かつ stock = 0（画面で計算する。一覧の印は「残り少ない」の代わりに「在庫なし」） |
| 残り少ない | status = 'active' かつ stock ≦ reorder_point |
| 未発注 | 残り少ない かつ ordered_at が空 |
| 入荷待ち | status = 'active' かつ ordered_at が空でない（残り少なくなくても、早めに頼んだときは入荷待ち） |
| ふつう | 上のどれでもない販売中の商品 |

- 発注点が 0 の商品は、在庫が 0 になったときに「残り少ない」になる。
- 並び順：未発注 → 入荷待ち → そのほか。それぞれの中は商品コード順（画面設計書 S2）。
- 販売終了の商品は判定しない。「残り少ない」の件数と在庫の金額の合計にも入れない。

## 4. テーブルのつながり

```mermaid
erDiagram
    shops ||--|{ shop_users : "利用者がいる"
    shops ||--o{ products : "商品がある"
    products ||--o{ stock_movements : "記録がある"
    movement_kinds ||--o{ stock_movements : "種類を表す"
    stock_movements |o--o| stock_movements : "取り消す（corrects_id）"
    stock_movements |o--o| stock_movements : "置きかえる（replaces_id）"
    shops ||--o{ stocktakes : "棚卸しの回がある"
    stocktakes ||--o{ stocktake_items : "ズレのあった商品"
    products ||--o{ stocktake_items : "ズレがある"
    stock_movements ||--o| stocktake_items : "棚卸しの記録"

    shops {
        bigint id PK
        varchar name
    }
    shop_users {
        uuid user_sub PK
        bigint shop_id FK
    }
    products {
        bigint id PK
        bigint shop_id FK
        varchar code
        varchar name
        varchar barcode
        int stock
        int reorder_point
        varchar supplier
        int cost_price
        int sale_price
        smallint tax_rate
        varchar status
        timestamptz ordered_at
        timestamptz order_canceled_at
        text icon
    }
    movement_kinds {
        varchar code PK
        varchar label
        smallint direction
    }
    stock_movements {
        bigint id PK
        bigint shop_id FK
        bigint product_id FK
        varchar kind FK
        int quantity
        int stock_after
        varchar note
        bigint corrects_id FK
        bigint replaces_id FK
        date business_date
        int sale_price
        int cost_price
        uuid created_by
        timestamptz occurred_at
    }
    stocktakes {
        bigint id PK
        bigint shop_id FK
        date business_date
        int counted_count
        int diff_count
        bigint loss_total
        int missing_cost_count
        varchar note
    }
    stocktake_items {
        bigint id PK
        bigint stocktake_id FK
        bigint product_id FK
        int book_stock
        int counted
        int diff
        int cost_price
        bigint diff_value
        varchar note
        bigint movement_id FK
    }
```

| もと | つながる先 | 関係 | 外部キー |
|---|---|---|---|
| shops | shop_users | 1 つのお店に、利用者が 1 人以上 | shop_users.shop_id → shops.id |
| shops | products | 1 つのお店に、商品がたくさん | products.shop_id → shops.id |
| products | stock_movements | 1 つの商品に、記録がたくさん | stock_movements.(product_id, shop_id) → products.(id, shop_id) |
| movement_kinds | stock_movements | 1 つの種類に、記録がたくさん | stock_movements.kind → movement_kinds.code |
| stock_movements | stock_movements | 1 つの記録に、取り消しの記録が 0〜1 件（同じ商品） | stock_movements.(corrects_id, product_id) → stock_movements.(id, product_id) |
| stock_movements | stock_movements | 1 つの記録に、訂正後の記録が 0〜1 件（同じお店なら別の商品でもよい。0002） | stock_movements.(replaces_id, shop_id) → stock_movements.(id, shop_id) |
| shops | stocktakes | 1 つのお店に、棚卸しの回がたくさん（0003） | stocktakes.shop_id → shops.id |
| stocktakes | stocktake_items | 1 回の棚卸しに、ズレのあった商品が 0 件以上 | stocktake_items.(stocktake_id, shop_id) → stocktakes.(id, shop_id) |
| products | stocktake_items | 1 つの商品に、棚卸しのズレがたくさん（同じ回には 1 行） | stocktake_items.(product_id, shop_id) → products.(id, shop_id) |
| stock_movements | stocktake_items | 棚卸しの記録（count）1 件に、ズレの行が 1 つ | stocktake_items.movement_id → stock_movements.id（UNIQUE） |

- どの外部キーも `ON DELETE RESTRICT`（使われている行は消せない）。商品と記録を消さない決まり（R5）を、データベースでも守る。
- 「0〜1 件」は一意の索引（stock_movements_corrects_once_idx・stock_movements_replaces_once_idx。0002）で守る。

## 5. テーブルの定義

### shops（お店）

| 列 | 型 | 空 | 決まり | 説明 |
|---|---|---|---|---|
| id | bigint | × | 主キー・自動の番号 | |
| name | varchar(100) | × | 空白だけは不可 | お店の名前。運営者が SQL で入れる。画面にも API にも出さない（1 店だけの版で、画面にお店の名前を出す所がないため。こみせレジとお店の切り替えを作るときに使う） |
| created_at | timestamptz | × | 今の時刻 | 作った時刻 |
| updated_at | timestamptz | × | 今の時刻・自動で更新 | 直した時刻 |

### shop_users（お店の利用者）

| 列 | 型 | 空 | 決まり | 説明 |
|---|---|---|---|---|
| user_sub | uuid | × | 主キー | Cognito の利用者 ID（sub）。1 人は 1 つのお店だけ |
| shop_id | bigint | × | shops への外部キー | |
| created_at | timestamptz | × | 今の時刻 | |

- 最初の版は店主 1 人・アカウント 1 つ（要件定義 2 章）。スタッフのアカウントと権限は 3 つ目の版で、この表に役割の列を足す。

### products（商品）

| 列 | 型 | 空 | 決まり | 説明 | 要件 |
|---|---|---|---|---|---|
| id | bigint | × | 主キー・自動の番号 | | |
| shop_id | bigint | × | shops への外部キー | どのお店の商品か | |
| code | varchar(32) | × | 同じお店の中で重ならない・空白だけは不可 | 商品コード。大文字と小文字は別。販売終了の商品とも重ならない | R2 |
| name | varchar(100) | × | 空白だけは不可 | 商品名 | 4 章 |
| barcode | varchar(64) | ○ | 同じお店の中で重ならない | 画面にも API にも出さない。3 つ目の版のバーコードの読み取りで使う（今は使わないが、あとで表を作り直さないように先に用意した） | 9-2 |
| stock | integer | × | 0 以上 | 今の在庫。在庫の記録と同じトランザクションでだけ変える | R1・R3 |
| reorder_point | integer | × | 0〜999,999 | 発注点。登録で必ず入れ、編集でいつでも変えられる | R4・R8 |
| supplier | varchar(100) | ○ | | 仕入れ先 | 4 章 |
| cost_price | integer | ○ | 0〜9,999,999 | 仕入れ価格（円、1 個あたり）。在庫の金額の計算と、出荷・破損の記録への写しに使う | F1・R11 |
| sale_price | integer | ○ | 0〜9,999,999 | 売値（円、1 個あたり、税込み）。2026-11-28 から S3・S4 で入れ、出荷・破損の記録に写して S9 の売上に使う。（0001 の SQL のコメント「画面には出さない」は古い。0001 は流し済みなので SQL は直さず、0006 の頭とこの表で直した） | F2・F9・R11 |
| tax_rate | smallint | ○ | 8 か 10 | 税率。8＝軽減税率。画面にも API にも出さない。売上は税込みの売値で数える簡易な計算にしたので使わない（業務ルール 4-4）。こみせレジで税率ごとに分けるときに使う | ― |
| status | varchar(10) | × | active か ended | 販売中・販売終了 | R5 |
| ordered_at | timestamptz | ○ | 販売終了なら空 | 発注済みの印を付けた時刻。空なら印なし | F8・R9 |
| order_canceled_at | timestamptz | ○ | ordered_at と同時に持たない・販売終了なら空（0002） | 発注を取り消した時刻。S4 に「12/1 に発注を取り消しました」と出す | F8・R9 |
| icon | text | ○ | 制約なし（値の確かめは API。0005） | 商品の絵：blend・decaf・hojicha・giftbox・filter・sweets のどれかか空（絵なし） | ― |
| created_at | timestamptz | × | 今の時刻 | | |
| updated_at | timestamptz | × | 今の時刻・自動で更新 | | |

- 商品写真・ジャンルの列は作らない（最初の版では作らないと 2026-11-19 に決定。課題の Excel の Q-03・Q-10）。

### movement_kinds（記録の種類）

| 列 | 型 | 空 | 決まり | 説明 |
|---|---|---|---|---|
| code | varchar(20) | × | 主キー | 種類のコード |
| label | varchar(20) | × | | 画面に出す名前 |
| direction | smallint | × | 1・-1・0 | 1＝増える、-1＝減る、0＝決めた数にする |

今の 5 行：

| code | label | direction | 入れた SQL |
|---|---|---|---|
| initial | 登録 | 0 | 0001 |
| in | 入荷 | 1 | 0001 |
| out | 出荷 | -1 | 0001（画面の選択肢では「出荷（販売）」） |
| count | 棚卸し | 0 | 0003 |
| damage | 破損 | -1 | 0006 |

- 2 つ目の版の棚卸し（数えた数にする）は、direction = 0 の行を 1 行足すだけで増やせた（要件定義 9-2「先に用意しておくこと」。0003）。破損も 1 行足すだけで増やせた（0006）。

### stock_movements（在庫の記録）

| 列 | 型 | 空 | 決まり | 説明 | 要件 |
|---|---|---|---|---|---|
| id | bigint | × | 主キー・自動の番号 | | |
| shop_id | bigint | × | 商品と同じお店（外部キー） | | |
| product_id | bigint | × | products への外部キー | | |
| kind | varchar(20) | × | movement_kinds への外部キー | 記録の種類 | |
| quantity | integer | × | 0〜999,999。登録・棚卸し以外は 1 以上（0003） | 数。棚卸しの記録は「数えた数」 | R6 |
| stock_after | integer | × | 0 以上 | 記録したあとの在庫 | R1 |
| note | varchar(200) | ○ | | メモ（「11/17 販売分」「訂正：11/17 17:10 の記録」など） | R7・R10 |
| corrects_id | bigint | ○ | 同じ商品の記録への外部キー。登録・棚卸しの記録は指せない。もとの記録と反対の向き。1 つの記録に 1 件まで（0002） | 取り消しの記録なら、取り消したもとの記録。ふつうの記録は空 | R7 |
| replaces_id | bigint | ○ | 同じお店の記録への外部キー。corrects_id と同時に持たない。1 つの記録に 1 件まで。同じトランザクションでもとを取り消したときだけ（0002） | 訂正後の記録なら、置きかえたもとの記録 | R7 |
| business_date | date | ○ | | 営業日（実際に入出荷した日）。売上の月と履歴の日の見出しに使う。空なら起きた日（日本時間）。0002 で足し、2026-12-07 から 1 件ずつの入出荷でも入る（範囲の確かめは API：今日から 31 日前まで） | R11 |
| sale_price | integer | ○ | 0〜9,999,999（0006） | 記録した時の売値（税込・1 個あたり）。出荷・破損と、その取り消し・訂正後の記録に API が写す。ふつうの入荷・登録・棚卸しは空 | R11 |
| cost_price | integer | ○ | 0〜9,999,999（0006） | 記録した時の仕入れ価格（1 個あたり）。写し方は sale_price と同じ | R11 |
| created_by | uuid | × | | 記録した人（Cognito の sub） | 9-2 |
| occurred_at | timestamptz | × | 今の時刻 | 起きた時刻。しなものノートから入れた記録は届いた時刻と同じ | |
| created_at | timestamptz | × | 今の時刻 | サーバーに届いた時刻 | R13 |

- 直したり消したりすると、トリガー（自動で動く処理）がエラーにする（R5・R7）。間違えたときは反対の記録を足す。（0006 の移行の間だけ、このトリガーを止めて値段を入れた。14 章）
- 訂正の決まり（2026-11-19 に追加、2026-11-28・2026-12-07 に変更）：
  - 取り消しの記録は、もとと反対の向き：出荷・破損の取り消しは入荷、入荷の取り消しは出荷。同じ向きを入れるとトリガーがエラーにする（破損は向き −1 なので、0001 のトリガーのまま使える）。
  - 訂正後の記録の種類は入荷・出荷・破損のどれでもよい（販売と破損の取り違えを直せる）。
  - 「登録」「棚卸し」の記録は訂正できない。最初の在庫数を間違えたときは、入荷か出荷をメモつきで足す（画面設計書 S6 で、登録・棚卸しの行には［訂正］を出さない）。
  - 訂正の記録も在庫がマイナスにならない（R1。stock_after の CHECK）。
  - ~~1 つの記録を何回かに分けて訂正してもよい（例：あとで残りの数に気づいた）。~~ → 2026-11-28 に変更（0002）：1 つの記録の訂正は 1 回だけ（取り消し 1 件・訂正後 1 件。一意の索引）。直したあとでまた間違いに気づいたら、訂正後の記録をもう一度訂正する。取り消しの記録は訂正できない。
  - corrects_id・replaces_id があるので、履歴の画面で「訂正済み」「訂正の取り消し」「訂正後」と示せる。
- ~~「別の商品に記録した」間違いは、間違えた商品に訂正（corrects_id あり）、正しい商品にふつうの記録（corrects_id なし）を足す（業務ルール 2-3）。~~ → 2026-11-28 から：間違えた商品に取り消し（corrects_id）、正しい商品に訂正後（replaces_id）を足す（業務ルール 2-3）。

### stocktakes（棚卸しの回。0003）

| 列 | 型 | 空 | 決まり | 説明 |
|---|---|---|---|---|
| id | bigint | × | 主キー・自動の番号 | |
| shop_id | bigint | × | shops への外部キー | |
| business_date | date | × | （API：今日から 31 日前まで） | 棚卸しの日。ロスの月と表示に使う |
| counted_count | integer | × | 0 以上 | 数えた商品の数（ズレなしも含む） |
| diff_count | integer | × | 0 以上・counted_count 以下 | ズレのあった商品の数 |
| loss_total | bigint | × | | ズレの金額の合計（仕入れ価格がある商品だけ） |
| missing_cost_count | integer | × | 0 以上 | ズレがあって仕入れ価格がない商品の数 |
| note | varchar(200) | ○ | | 棚卸し全体のメモ。2026-12-07 から S10 の確認の画面で入れ、S11 の詳細に出す |
| created_by | uuid | × | | 記録した人 |
| created_at | timestamptz | × | 今の時刻 | |

### stocktake_items（棚卸しのズレ。ズレのあった商品だけ。0003）

| 列 | 型 | 空 | 決まり | 説明 |
|---|---|---|---|---|
| id | bigint | × | 主キー・自動の番号 | |
| stocktake_id | bigint | × | stocktakes への外部キー（同じお店） | |
| shop_id | bigint | × | | |
| product_id | bigint | × | products への外部キー（同じお店）。同じ回に同じ商品は 1 行 | |
| book_stock | integer | × | 0 以上 | 数えたときに見ていた帳簿の数 |
| counted | integer | × | 0〜999,999 | 数えた数 |
| diff | integer | × | 0 ではない・counted − book_stock と同じ | ズレ |
| cost_price | integer | ○ | 0 以上 | その時の仕入れ価格（あとで変えても変わらない） |
| diff_value | bigint | ○ | cost_price が空なら空、あれば diff × cost_price | ズレの金額 |
| note | varchar(100) | ○ | | 原因のメモ |
| movement_id | bigint | × | stock_movements への外部キー・UNIQUE | つながる棚卸しの記録（count） |

- 2 つの表は追加だけ。直す・消すはトリガーで止める（12 章）。

## 6. 業務ルールとデータベースの決まり

ルールの番号は、要件定義 6 章と課題の Excel（改訂第 4 版）の 05_業務ルールに合わせた。

| ルール | データベースでの守り方 | API（Go）での守り方 |
|---|---|---|
| R1 在庫は 0 より少なくならない | stock・stock_after の CHECK | 出荷・破損の前に在庫を確かめ、足りなければ 409 |
| R2 商品コードは重ならない | (shop_id, code) の UNIQUE | 重なったら 409（DUPLICATE_CODE） |
| R3 在庫は記録でだけ変える | ― | 商品の編集 API では stock を受け付けない |
| R4 残り少ないの判定 | 列に持たず、3 章の条件で計算する | 一覧の API で計算して返す |
| R5 記録・商品は消さない | 外部キーの RESTRICT・記録のトリガー | 削除の API を作らない |
| R6 入出荷の数は 1 以上 | quantity の CHECK | 入力の確認で 422 |
| R7 訂正は反対の記録で | 記録のトリガー（直す・消すを止める・訂正の向きを確かめる）、corrects_id の外部キー | 訂正も記録を足す API で行う |
| R8 発注点は商品ごとに決める | reorder_point の NOT NULL・CHECK | 登録で必須。編集で変えても記録は足さない |
| R9 発注済みの印 | 販売終了の商品は印を持てない CHECK（products_ordered_only_active） | 入荷の記録・販売終了と同じトランザクションで ordered_at を空にする。販売終了の商品に印を付けようとしたら 409（PRODUCT_ENDED） |
| R10 売れた数は閉店後にまとめて記録 | 出荷の記録を商品ごとに 1 行ずつ足す | ~~1 件ずつ記録の API を呼ぶ（まとめて送る API は作らない）~~ → まとめて入出荷の API（POST /api/stock-movements/bulk。2026-11-23 に足し、2026-12-07 に入荷・破損も）が、全部の行を 1 つのトランザクションで足す。1 行でも記録できなければ、どれも記録しない |
| 破損は売上に入れない・記録の値段（2026-12-07） | movement_kinds の damage（向き −1）。stock_movements.sale_price・cost_price の CHECK（0〜9,999,999） | 出荷・破損の記録に商品の今の値段を写す。売上の SQL は out とその取り消しだけを数え、記録の値段で計算する |
| 入出荷の日付は 31 日前まで（2026-12-07） | business_date は日付の型だけ | 入出荷・まとめて入出荷・棚卸しで、今日から 31 日前まで・未来は 422 |
| R11 同時に操作しても在庫がマイナスにならない | CHECK が最後の守り | 商品の行をロックし、確認 → 更新 → 記録の追加を 1 つのトランザクションで行う |
| R12 ログインしていない人は見られない | 利用者の表とパスワードを持たない | 通行証を確かめ、sub から shop_users でお店を決める |
| R13 日時は UTC で保存 | すべて timestamptz。コンテナの時刻も UTC | 画面に返すときに日本時間にする |

## 7. 安全のための決まり

- **ほかのお店のデータを見せない**：データベースは、記録のお店と商品のお店が違うと入れられない（外部キー）。ただし、**ログインした人に自分のお店のデータだけを見せるのは API の仕事**。API は通行証の sub から shop_users でお店を決め、すべての SQL に `shop_id = そのお店` の条件を付ける。画面から送られた shop_id は使わない。
- **SQL の組み立て**：利用者の入力は SQL の文字列につなげず、プレースホルダー（`$1` など）で渡す（SQL インジェクションを防ぐ）。
- **接続情報**：データベースのパスワードは `.env` に書き、Git に入れない（`.env.example` には見本の値だけ）。
- **データベースの場所**：開発中は `127.0.0.1` だけで待ち受け、ほかのパソコンからはつなげない。
- **バックアップ**：公開したあとは毎日自動でバックアップし、7 日分を残す。公開する前に、元に戻す練習を 1 回する（要件定義 7 章）。

## 8. こう分けた理由

| 決めたこと | 理由 |
|---|---|
| 今の在庫（products.stock）と記録（stock_movements）を分けた | 一覧を速く出すために今の数を持ち、数が合わない理由は記録で追う。2 つは同じトランザクションで更新する |
| 記録に stock_after（記録したあとの在庫）を持たせた | 履歴を見るときに、毎回すべての記録を足し算しなくてよい |
| 「残り少ない」を列に持たない | 在庫や発注点が変わるたびに書き直す手間と、書き忘れによるずれを防ぐ |
| 発注済みを「時刻の列 1 つ」にした | 最初の版は印だけで管理すると決めた（2026-11-17）。印を付けた日を一覧に出せる。発注の数・発注書は 2 つ目の版で別の表にする |
| 訂正のもとの記録（corrects_id）を持たせた | 訂正をメモの文字だけに頼らず、どの記録を直したかを確実にたどれるようにする（R7） |
| 記録の種類を表（movement_kinds）に分けた | 棚卸しや、こみせレジの売上・数え直しなどを、表を作り直さずに 1 行足すだけで増やせる |
| お店の表を最初から入れた | こみせレジと同じデータベースを使い、お店ごとにデータを分けるため。あとから足すと、全部の表と SQL を直すことになる |
| 起きた時刻と届いた時刻を分けた | レジがオフラインで記録したあとで送ってきたときに、起きた順に並べられるようにする |
| 記録にも shop_id を持たせた | お店ごとの履歴を速く出すため。外部キーで、商品と同じお店であることを確かめる |
| 利用者の表を作らない | パスワードを自分で持たないため。ログインは Cognito に任せる |
| 記録に、その時の値段（sale_price・cost_price）を写した（2026-12-07） | 値段を変えても過去の売上・粗利が変わらないように。値段の履歴の表を作る形より、表が増えず、訂正のつながりでも写しやすい（設計書の案 A） |

## 9. あとの版で変えること（今は入れない）

要件定義 9-2 と、こみせレジの要件（C:\dev\kantan-pos\docs\requirements.md 7 章）で決めたもの：

| 版 | 変えること |
|---|---|
| 2 つ目 | 棚卸し：movement_kinds に「棚卸し」（direction = 0）を足す → 2026-12-03 に作った（0003・12 章） |
| 2 つ目 | 発注書：発注の数と仕入れ先ごとの発注書の表を足す |
| 3 つ目 | スタッフのアカウントと権限：shop_users に役割の列を足す |
| 3 つ目 | バーコードの読み取り：products.barcode を画面で使う |
| 課題の提出後 | こみせレジ：記録の種類（売上・取り消し／返品・数え直し・ロス）、レジから来た売上だけ在庫のマイナスを許す（R1 の CHECK を変える）、オフラインの記録を起きた時刻の順に計算し直す、商品の写真の場所・イベント・まとめ割・お店の設定の表 |

## 10. 使い方

```powershell
# データベースを起動する（最初の起動のときに 0001_init.sql が自動で流れる）
docker compose up -d

# テーブルを作り直す（中のデータは消える。開発中だけ）
docker compose down -v
docker compose up -d

# 決まりのテストを流す（最後に ROLLBACK するのでデータは残らない）
Get-Content database\tests\0001_constraints_test.sql -Raw -Encoding utf8 |
  docker compose exec -T db psql -U sorosoro -d sorosoro -v ON_ERROR_STOP=1

# 表のつくりを見る（提出用の画面はこれで撮る）
docker compose exec db psql -U sorosoro -d sorosoro -c '\d stock_movements'
```

- 0001_init.sql は、データベースを最初に作るときだけ自動で流れる。SQL を直したあとは「作り直す」の手順が必要。
- 2026-11-28 から 0002_feedback.sql もある（compose はファイル名の順に両方流す）。今ある開発用の DB には `psql -f database/migrations/0002_feedback.sql` で足す。
- 今は 0001・0002・0003・0005・0006 がある（compose は `database/migrations` の中をファイル名の順に流す）。今ある開発用の DB には、まだ流していない番号のファイルだけを番号の順に `psql -f` で足す。
- 決まりのテストは `pwsh database/run-db-tests.ps1` でも流せる（Docker を使わず、一時的な DB を作って消す）。

## 11. 講師の指摘への対応（2026-11-28、0002_feedback.sql）

| 指摘 | 変えたこと | 守る決まり |
|---|---|---|
| 「印を外す」の目的 | products.order_canceled_at（発注を取り消した日時）を足した | 発注済みの印と同時に持たない（CHECK）。販売終了の商品は持たない（CHECK） |
| 訂正のしかた | stock_movements.replaces_id（訂正後の記録が指す、もとの記録）を足した。取り消しは今の corrects_id | 1 つのもとの記録に取り消し 1 件・訂正後 1 件まで（一意の索引）。訂正後は、同じトランザクションでもとを取り消したときだけ足せる（終わりに確かめる制約トリガー）。取り消しの記録は訂正できない（トリガー）。訂正後は同じお店の中なら別の商品でもよい（外部キー (replaces_id, shop_id)）。取り消しと訂正後を 1 つの記録で兼ねない（CHECK） |
| 売上・粗利 | 表は足さない。出荷の記録と products の売値・仕入れ価格から計算する（→ 2026-12-07 から記録に写した値段で計算する。14 章）。stock_movements.business_date（営業日）を足した | 集計用の索引 (shop_id, kind, occurred_at)。business_date は日付の型 |
| 入出荷は必ず履歴に | 変えない（0001 から、記録の書き換え・削除をトリガーで止めている） | ― |

```
もとの記録  出荷 8（id 10）── 取り消し  入荷 8（corrects_id = 10）
                          └─ 訂正後    出荷 5（replaces_id = 10。別の商品でもよい）
```

- 訂正後の記録は、ふつうの入荷・出荷と同じく、また訂正できる。
- 売上・粗利の月（R11）は、訂正のつながり（corrects_id・replaces_id）を再帰でさかのぼった、いちばん最初の記録の営業日（business_date）、なければ起きた日（日本時間）で数える（API の SQL で行う。2026-11-29 変更）。
- 2026-11-29（最後の点検のあと）：stock_movements.business_date（営業日）を足した。「訂正後は取り消しのあと」の確かめを、トランザクションの終わりに行う制約トリガー（DEFERRABLE INITIALLY DEFERRED）に変えた（在庫が途中でマイナスにならない順で入れられるように）。古い二重の訂正があるときは、0002 が分かりやすい理由で止まる。

## 12. 棚卸し（2026-12-03、0003_stocktake.sql）

- movement_kinds に `('count', '棚卸し', 0)`。stock_movements の数は「数えた数」で、登録と同じく 0 も入れられる（`stock_movements_quantity_check` を置きかえた）。
- 棚卸しの記録は訂正できない：訂正の印を持たない（`stock_movements_count_not_correction`）、訂正の相手にもならない（トリガー `stock_movements_no_count_correction`）。
- `stocktakes`（棚卸しの回）：お店・棚卸しの日・数えた商品の数・ズレのあった商品の数・ロスの合計・仕入れ価格がない商品の数・メモ・記録した人・日時。
- `stocktake_items`（ズレのあった商品だけ）：帳簿の数・数えた数・ズレ（＝数えた数 − 帳簿、0 は入らない）・その時の仕入れ価格・ズレの金額（＝ズレ × 仕入れ価格、仕入れ価格がなければ空）・原因のメモ・つながる履歴の行（1 つだけ）。同じ回に同じ商品は 1 行。ほかのお店の商品は入らない。
- 2 つの表は追加だけ。直す・消すはトリガーで止める。

## 13. 商品の絵（2026-12-05、0005_product_icon.sql）

- products に `icon`（文字・空でよい）。商品一覧の行の左に出す絵。値は `blend`・`decaf`・`hojicha`・`giftbox`・`filter`・`sweets` のどれかか、空（絵なし）。
- 値の確かめは API（Go）で行い、データベースには制約を付けない（絵を足すたびに移行ファイルを作らずに済むように）。
- 番号が 0004 でないのは、AI の作業のブランチ（`feature/stocktake-ai`）が 0004 を使っているため。
- 見本のデータの絵は `database/seed/sample_icons.sql`（0005 と sample_data.sql のあとに流す）。提出用の schema.sql（0001 ＋ sample_data.sql）には入れない。

## 14. 講師の指摘 3 回目への対応（2026-12-07、0006_feedback3.sql）

| 指摘 | 変えたこと | 守る決まり |
|---|---|---|
| ① 値段を変えても過去の売上が変わらない | stock_movements に sale_price・cost_price（その時の 1 個あたりの円）を足した | 0〜9,999,999・空可（CHECK）。写すのは API |
| ② 販売と破損を分ける | movement_kinds に `('damage', '破損', -1)` | 向きは出荷と同じ。取り消しは入荷の向き（0001 の訂正のトリガーがそのまま使える）。数の CHECK（1 以上）もそのまま成り立つ |
| ④ 実際の日付で記録する | 列は足さない（business_date は 0002 からある） | 範囲（31 日前まで・未来は不可）は API |
| ⑦ 画面と DB の整合 | 列は足さない・消さない | 対応表は [screen-db-mapping.md](./screen-db-mapping.md) |

- 値段の写し方（API）：
  - 出荷（販売）・破損の記録：商品の今の売値・仕入れ価格。商品に値段がなければ空。
  - 訂正の取り消しの記録：もとの記録の値段。
  - 訂正後の記録が出荷・破損：もとと同じ商品なら、もとの記録の値段。別の商品なら、その商品の今の値段。
  - ふつうの入荷・登録・棚卸し・訂正後の入荷：空。
- 移行：0006 を流す前からある出荷（out）と、出荷を取り消した入荷（in で corrects_id が出荷を指すもの）に、その時の商品の値段を入れた。記録は変更できない決まりなので、移行の間だけトリガー stock_movements_no_update_delete を止め、すぐ戻す。移行の直後の売上は前と同じになる。
- 売上の計算（API の SQL）：記録ごとの「数 × 記録の値段」を足す。商品のその月の記録に値段が空のものが 1 件でもあれば、その商品の売上（原価）は空。破損とその取り消しは数えない。

## 15. AI の答えと使用量（2026-12-04、0004_stocktake_advice.sql）

- `stocktake_advices`：棚卸しの回ごとの AI の答え。お店・回・実際に答えたモデル・答え（JSON）・トークン数・聞いた人・日時。同じお店の回にだけつながる。
- `ai_usages`：AI を呼んだ記録。お店・機能（`stocktake_advice`）・モデル・トークン数・料金（円）・うまくいったか・日時。失敗した呼び出しも残す（アプリ全体の 1 か月の料金の上限を数えるため）。
- 2 つの表は追加だけ。直す・消すはトリガーで止める。
- 0004 は 0005〜0007 より先に作った番号。表を足すだけで 0005〜0007 とつながりがないので、0007 のあとに流してもよい（本番は 0005〜0006 で作ったあとに 0004 を足す。docs/deploy.md）。
