# 画面と DB の対応表：mise & しなものノート

- 作成日：2026-12-07（講師の指摘 3 回目 ⑦「画面の項目と DB の列の整合」への答え）
- 状態：運営者の OK 待ち
- 照らした物：database/migrations の 0001・0002・0003・0005・0006、backend/*.go（入力の確かめ checkText・checkInt・checkBusinessDate）、docs/openapi.yaml、frontend/src の pages・components/ProductForm.tsx・productLimits.ts・stockLevel.ts・store.tsx
- もとにした書類：[screens.md](./screens.md)（画面）、[database.md](./database.md)（表と列）、[business-rules.md](./business-rules.md)（決まり）

## 読み方

- **DB の列 または 計算**：`表.列` は DB に入っている値。「計算」は DB に持たず、そのつど出す値。「画面だけ」は DB にも API にも送らない値。
- **API の名前**：画面が呼ぶ API と、送る・受け取る JSON の項目の名前。
- **必須**：画面で入れないといけないか。表示だけの項目は「―」。
- **上限**：画面（入力欄・画面の確かめ）／API（Go の確かめ）／DB（列の型・CHECK）の 3 か所。3 つが同じ数になるようにした（2026-12-07）。
- 「maxLength」は入力欄でそれ以上打てない形。数の上限は、超えると欄の下に理由を出す形。

## S0 トップページ（`/`）

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限 |
|---|---|---|---|---|
| 紹介の文・絵 | 画面だけ（DB は使わない） | ― | ― | ― |
| ［ログイン］［ログインして使う］ | DB は使わない（ログインは AWS Cognito） | ― | ― | ― |

- ログインしたあと、API は通行証の sub から `shop_users.user_sub` を引いて `shop_users.shop_id` でお店を決める。この 2 つの列は画面に出さない（最後の章）。

## S2 商品一覧（`/products`）

読み込み：`GET /api/products?include_ended=true`（販売終了も含めて全部読み、画面で絞る）。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限 |
|---|---|---|---|---|
| 商品の絵 | `products.icon` | `icon` | ― | ― |
| 商品コード | `products.code` | `code` | ― | ― |
| 商品名 | `products.name` | `name` | ― | ― |
| 在庫の数 | `products.stock` | `stock` | ― | ― |
| 発注点 | `products.reorder_point` | `reorder_point` | ― | ― |
| 仕入れ先 | `products.supplier`（空なら「仕入れ先：未入力」） | `supplier` | ― | ― |
| 在庫の金額 | 計算：`cost_price × stock`（画面で計算。仕入れ価格が空なら「金額：未入力」） | `cost_price`・`stock` | ― | ― |
| 在庫の金額の合計 | 計算：販売中の商品の `cost_price × stock` の和。仕入れ価格が空の商品は入れず件数を注記 | 同上 | ― | ― |
| 印「在庫なし」・「在庫なし N 件」 | 計算：`status = 'active'` かつ `stock = 0`（stockLevel.ts の isOutOfStock） | `status`・`stock` | ― | ― |
| 印「残り少ない」・タブ「未発注」 | 計算：販売中・`stock ≦ reorder_point`・`ordered_at` が空（在庫 0 は「在庫なし」の印にする） | `stock`・`reorder_point`・`ordered_at` | ― | ― |
| 印「入荷待ち」・「発注済み 12/7」 | `products.ordered_at` | `ordered_at` | ― | ― |
| 印「販売終了」 | `products.status = 'ended'` | `status` | ― | ― |
| 在庫の棒 | 計算：`stock` と `reorder_point × 3` | `stock`・`reorder_point` | ― | ― |
| 探す欄・「販売終了も表示」・タブ | 画面だけ（読み込んだ商品を画面で絞る） | ― | ― | ― |
| ［発注済みにする］ | `products.ordered_at` に今の時刻、`order_canceled_at` を空 | `PATCH /api/products/{id}/order` の `ordered: true` | ― | 販売終了の商品は不可（API 409・DB の CHECK） |
| ［発注を取り消す］ | `products.ordered_at` を空、`order_canceled_at` に今の時刻 | 同上の `ordered: false` | ― | ― |
| ［在庫を CSV で書き出す］ | `products` の全部の行 | `GET /api/exports/products.csv` | ― | ― |

## S3 商品登録（`/products/new`）

保存：`POST /api/products`。商品の行と、`stock_movements` の「登録」（`kind = 'initial'`）の行を 1 つのトランザクションで足す。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限（画面／API／DB） |
|---|---|---|---|---|
| 商品名 | `products.name` varchar(100) | `name` | 必須 | 100 文字（maxLength・画面の確かめ）／100 文字／varchar(100)・空白だけは不可 |
| 絵 | `products.icon` text | `icon` | 任意 | 6 つ（blend・decaf・hojicha・giftbox・filter・sweets）か空（ラジオで選ぶ）／同じ 6 つか空／制約なし（API が確かめる） |
| 商品コード | `products.code` varchar(32) | `code` | 必須 | 32 文字（maxLength・画面の確かめ）／32 文字／varchar(32)・お店の中で重ならない（UNIQUE） |
| 最初の在庫数 | `products.stock`、登録の記録の `stock_movements.quantity`・`stock_after` | `initial_stock` | 必須 | 0〜999,999（画面の確かめ）／0〜999,999／stock は 0 以上、quantity は 0〜999,999 |
| 発注点 | `products.reorder_point` | `reorder_point` | 必須 | 0〜999,999／0〜999,999／CHECK 0〜999,999 |
| 仕入れ先 | `products.supplier` varchar(100) | `supplier` | 任意 | 100 文字（maxLength・画面の確かめ）／100 文字／varchar(100) |
| 仕入れ価格（円・1 個あたり） | `products.cost_price` | `cost_price` | 任意 | 0〜9,999,999／0〜9,999,999／CHECK 0〜9,999,999 |
| 売値（円・1 個あたり・税込） | `products.sale_price` | `sale_price` | 任意 | 0〜9,999,999／0〜9,999,999／CHECK 0〜9,999,999 |
| （画面に欄はない）記録した人 | `stock_movements.created_by` | 通行証の sub から API が入れる | ― | ― |

- 数の欄は全角の数字・カンマも読む（productLimits.ts の parseCount）。

## S4 商品編集（`/products/:id/edit`）

保存：`PATCH /api/products/{id}`（送った項目だけ変える。`stock`・`status` は送ると 422）。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限（画面／API／DB） |
|---|---|---|---|---|
| 今の在庫（表示だけ） | `products.stock` | `stock` | ― | 編集では変えられない（R3） |
| 商品名・絵・商品コード・発注点・仕入れ先・仕入れ価格・売値 | S3 と同じ列 | S3 と同じ名前 | S3 と同じ | S3 と同じ |
| 「発注済み 12/7」・［発注済みにする］・［発注を取り消す］ | `products.ordered_at`・`order_canceled_at` | `PATCH /api/products/{id}/order` の `ordered` | ― | 販売終了の商品は不可 |
| 「12/1 に発注を取り消しました」 | `products.order_canceled_at` | `order_canceled_at` | ― | ― |
| ［販売終了にする］［販売を再開する］ | `products.status`（販売終了なら `ordered_at`・`order_canceled_at` も空） | `PATCH /api/products/{id}/status` の `status`（active・ended） | ― | ― |

## S5 入荷・出荷・破損を記録（`/moves/new`）

保存：`POST /api/stock-movements`。商品の行をロックし、在庫の確かめ → `products.stock` の更新 → `stock_movements` に 1 行を 1 つのトランザクションで行う。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限（画面／API／DB） |
|---|---|---|---|---|
| 商品 | `stock_movements.product_id`（`products.id`） | `product_id` | 必須 | 販売中の商品だけ選べる／販売終了は 409／外部キー |
| 種類 | `stock_movements.kind`（`movement_kinds.code`） | `kind`（in・out・damage） | 必須 | 3 つのボタン／3 つのどれか／外部キー |
| 日付 | `stock_movements.business_date` | `business_date` | 必須（画面）。API は任意（空なら記録した日の扱い） | 未来は選べない（max）。31 日前の下限は API が見る／今日（日本時間）から 31 日前まで・未来は不可／date |
| 数 | `stock_movements.quantity` | `quantity` | 必須 | 1 以上（画面の確かめ）。出荷・破損は在庫まで（［＋］が止まる・画面の確かめ）／1〜999,999・出荷と破損は在庫まで（409）／CHECK 0〜999,999 かつ 1 以上 |
| メモ | `stock_movements.note` varchar(200) | `note` | 任意 | 200 文字（maxLength）／200 文字／varchar(200) |
| 「在庫：4 個 → 3 個」 | 計算：`products.stock` ± 数（記録すると `stock_movements.stock_after`） | ― | ― | ― |
| （画面に欄はない）記録の値段 | `stock_movements.sale_price`・`cost_price`（出荷・破損のときだけ、`products` の今の値段を写す） | 応答の `sale_price`・`cost_price` | ― | CHECK 0〜9,999,999 |
| （画面に欄はない）発注の印 | 入荷なら `products.ordered_at` を空 | 応答の `product.ordered_at` | ― | ― |
| （画面に欄はない）記録した人・時刻 | `stock_movements.created_by`・`occurred_at`・`created_at` | API が入れる | ― | ― |

## S6 在庫の履歴（`/history`）

読み込み：`GET /api/stock-movements?limit=100`（続きは `before_id`）。API は `occurred_at` の新しい順（同じなら `id` の大きい順）で返す。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限 |
|---|---|---|---|---|
| 日の見出し（12月7日（月）） | `stock_movements.business_date`。空なら `occurred_at` の日（日本時間） | `business_date`・`occurred_at` | ― | ― |
| 日の合計（入荷 ＋N・出荷 −N・破損 −N） | 計算：その日の `kind` ごとの `quantity` の和（登録・棚卸しは入れない） | `kind`・`quantity` | ― | ― |
| 時刻 | `stock_movements.occurred_at` | `occurred_at` | ― | ― |
| 種類 | `stock_movements.kind`（呼び名は `movement_kinds.label` と同じ。画面は store.tsx の KIND_LABEL） | `kind` | ― | ― |
| 商品名 | `products.name` | `product_name`（画面は読み込んだ商品から引く） | ― | ― |
| 数（＋3 個・−2 個） | `stock_movements.quantity`（向きは `kind`） | `quantity` | ― | ― |
| 記録後の在庫 | `stock_movements.stock_after` | `stock_after` | ― | ― |
| 棚卸しの行（24 → 22（−2）） | `stocktake_items.book_stock`・`diff`、`stock_movements.stock_after` | `count_book`・`count_diff`・`stock_after` | ― | ― |
| 印「訂正の取り消し」 | `stock_movements.corrects_id` が空でない | `corrects_id` | ― | ― |
| 印「訂正後」 | `stock_movements.replaces_id` が空でない | `replaces_id` | ― | ― |
| 印「訂正済み」・［訂正］を出すか | 計算：この記録を `corrects_id` で指す行があるか | `is_corrected` | ― | ― |
| 「12/7 に記録」 | 計算：`occurred_at` の日が見出しの日と違う | `occurred_at` | ― | ― |
| メモ | `stock_movements.note` | `note` | ― | ― |
| 商品で絞り込む | 画面だけ（読み込んだ記録を絞る） | ― | ― | ― |
| ［もっと見る］ | ― | `before_id`・`limit`（1〜100） | ― | 1 回 100 件 |
| 書き出す月・［この月を CSV で書き出す］ | `stock_movements` の `created_at`（日本時間）の月 | `GET /api/exports/movements.csv?month=` | ― | 2000〜2100 年 |

## S7 まとめて入出荷（`/moves/bulk`）

保存：`POST /api/stock-movements/bulk`。全部の行を 1 つのトランザクションで足す。1 行でもだめなら何も記録しない。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限（画面／API／DB） |
|---|---|---|---|---|
| 種類 | 全部の行の `stock_movements.kind` | `kind`（in・out・damage） | 必須 | 3 つのボタン（初めは出荷（販売））／3 つのどれか／外部キー |
| 日付 | 全部の行の `stock_movements.business_date` | `business_date` | 画面は必ず入る（初めは今日）。API は任意 | 31 日前〜今日（min・max）／今日（日本時間）から 31 日前まで・未来は不可／date |
| メモ | 全部の行の `stock_movements.note` varchar(200) | `note` | 任意 | 200 文字（maxLength）／200 文字／varchar(200) |
| 探す欄・候補（10 件まで） | 画面だけ（読み込んだ販売中の商品から探す） | ― | ― | ― |
| リストの商品 | `stock_movements.product_id` | `lines[].product_id` | 1 件以上 | 同じ商品は 1 回（画面・API）。販売中だけ（画面・API）／1 回 500 行まで（API） |
| リストの数 | `stock_movements.quantity` | `lines[].quantity` | 必須 | 1 以上・出荷と破損は在庫まで（画面の確かめ）。［＋］は入荷なら 999,999 で止まる／1〜999,999・出荷と破損は在庫まで（409）／CHECK 0〜999,999 かつ 1 以上 |
| 確認の画面「在庫 24 → 21」 | 計算：`products.stock` ± 数（記録すると `stock_after`） | ― | ― | ― |
| （画面に欄はない）記録の値段・発注の印 | S5 と同じ（出荷・破損は `sale_price`・`cost_price` を写す。入荷は `products.ordered_at` を空） | 応答の `movements[]` | ― | ― |

## S8 記録の訂正（`/history/:id/correct`）

保存：`POST /api/stock-movements/{id}/correct`。取り消しの記録（`corrects_id`）と訂正後の記録（`replaces_id`）を 1 つのトランザクションで足す。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限（画面／API／DB） |
|---|---|---|---|---|
| もとの記録（日時・種類・商品・数・記録後の在庫・メモ） | `stock_movements.created_at`・`kind`・`product_id`・`quantity`・`stock_after`・`note` | 履歴で読み込んだ記録（`GET /api/stock-movements`） | ― | ― |
| 記録そのものが間違い（取り消すだけ） | DB に列はない（訂正後の行を作らない） | `cancel_only` | 必須（true・false） | ― |
| 商品 | 訂正後の行の `stock_movements.product_id` | `product_id` | 取り消すだけでなければ必須 | 販売中の商品だけ／販売終了は 409／外部キー（同じお店） |
| 種類 | 訂正後の行の `stock_movements.kind` | `kind`（in・out・damage） | 同上 | 3 つのボタン／3 つのどれか／外部キー |
| 数 | 訂正後の行の `stock_movements.quantity` | `quantity` | 同上 | 1 以上（画面の確かめ）／1〜999,999／CHECK |
| メモ | 両方の行の `stock_movements.note`（「訂正：12/7 17:10 の記録」＋入れたメモ） | `note` | 任意 | 150 文字（maxLength）／150 文字／varchar(200)（アプリが付ける文と合わせて 200 に収まる） |
| 「この内容で記録されます」の在庫 | 計算：`products.stock` に取り消し・訂正後を順に足し引き（記録すると `stock_after`） | ― | ― | 最後の在庫がマイナスなら記録しない（画面・API 409・DB の CHECK） |
| （画面に欄はない）訂正のつながり | 取り消しの行の `corrects_id`、訂正後の行の `replaces_id` | 応答の `reversal`・`replacement` | ― | 1 つの記録に 1 回（一意の索引） |
| （画面に欄はない）記録の値段 | 取り消しはもとの記録の `sale_price`・`cost_price`。訂正後が出荷・破損なら、同じ商品はもとの値段、別の商品はその商品の今の値段 | 応答の `sale_price`・`cost_price` | ― | CHECK 0〜9,999,999 |

## S9 売上・粗利（`/sales`）

読み込み：`GET /api/reports/sales?month=YYYY-MM`。全部計算した値で、DB に売上の表はない。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限 |
|---|---|---|---|---|
| 月（◀ 2026年12月 ▶） | 画面だけ（未来の月には進めない） | `month` | ― | 2000〜2100 年（API） |
| どの記録をその月に数えるか | 計算：訂正のつながり（`corrects_id`・`replaces_id`）をさかのぼった最初の記録の `business_date`、空なら `occurred_at` の日（日本時間） | ― | ― | ― |
| 商品名・商品コード | `products.name`・`code` | `items[].product_name`・`product_code` | ― | ― |
| 販売数 | 計算：`kind = 'out'` の `quantity` の和 − 出荷を取り消した記録の `quantity`。破損（damage）は入れない | `items[].quantity` | ― | ― |
| 売上 | 計算：記録ごとの `quantity × stock_movements.sale_price` の和。値段が空の記録があれば空（「―」） | `items[].sales` | ― | ― |
| 原価 | 計算：記録ごとの `quantity × stock_movements.cost_price` の和。同上 | `items[].cost` | ― | ― |
| 粗利 | 計算：売上 − 原価 | `items[].gross_profit` | ― | ― |
| 上の合計・粗利率 | 計算：売上と原価の両方がある商品だけの和。粗利率は画面で計算 | `total.sales`・`total.cost`・`total.gross_profit` | ― | ― |
| 「売れた時に売値が入っていなかった記録を含む商品が N 件」 | 計算：売上が空の商品の数 | `missing_sale_price_count`・`missing_cost_price_count` | ― | ― |
| ［この月を CSV で書き出す］ | 画面と同じ計算 | `GET /api/exports/sales.csv?month=` | ― | ― |

## S10 棚卸し（`/stocktake`）

保存：`POST /api/stocktakes`。`stocktakes` に 1 行、ズレのあった商品ごとに `stocktake_items` と `stock_movements`（`kind = 'count'`）に 1 行、`products.stock` を数えた数にする。1 つのトランザクション。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限（画面／API／DB） |
|---|---|---|---|---|
| 日付 | `stocktakes.business_date` | `business_date` | 画面は必ず入る（初めは今日）。API は任意（空なら今日） | 31 日前〜今日（min・max）／31 日前まで・未来は不可／date・NOT NULL |
| 帳簿 | `products.stock`（数え始めた時の数を `stocktake_items.book_stock` に残す） | `items[].book_stock` | ― | 0〜999,999（API）／0 以上 |
| 数えた数 | `stocktake_items.counted`、`stock_movements.quantity`・`stock_after` | `items[].counted` | 1 商品以上 | 0〜999,999（画面の確かめ）／0〜999,999／CHECK 0〜999,999 |
| ズレ（−2） | `stocktake_items.diff`（＝数えた数 − 帳簿。0 の商品は行を作らない） | API が計算 | ― | CHECK diff = counted − book_stock・0 ではない |
| 金額 | `stocktake_items.cost_price`（その時の仕入れ価格）・`diff_value`（＝ズレ × 仕入れ価格） | API が計算 | ― | CHECK |
| 原因のメモ（商品ごと） | `stocktake_items.note` varchar(100) | `items[].note` | 任意 | 100 文字（maxLength）／100 文字／varchar(100) |
| メモ（棚卸し全体。2026-12-07 に足した） | `stocktakes.note` varchar(200) | `note` | 任意 | 200 文字（maxLength）／200 文字／varchar(200) |
| ロスの合計 | `stocktakes.loss_total`（仕入れ価格がある商品だけの和） | API が計算 | ― | ― |
| 「仕入れ価格がない商品 N 件」 | `stocktakes.missing_cost_count` | API が計算 | ― | ― |
| 数えた商品・ズレの数 | `stocktakes.counted_count`・`diff_count` | API が計算 | ― | CHECK diff_count ≦ counted_count |
| 「入れた数 18 / 25」・数えていない商品の数 | 画面だけ（DB に残さない） | ― | ― | ― |

## S11 棚卸しの記録（`/stocktakes`・`/stocktakes/:id`）

読み込み：一覧は `GET /api/stocktakes`、詳細は `GET /api/stocktakes/{id}`。

| 項目 | DB の列 または 計算 | API の名前 | 必須 | 上限 |
|---|---|---|---|---|
| 日付 | `stocktakes.business_date` | `business_date` | ― | ― |
| 数えた商品・ズレの数 | `stocktakes.counted_count`・`diff_count` | `counted_count`・`diff_count` | ― | ― |
| ロスの合計・仕入れ価格がない商品の数 | `stocktakes.loss_total`・`missing_cost_count` | `loss_total`・`missing_cost_count` | ― | ― |
| メモ（詳細。2026-12-07 に出した） | `stocktakes.note` | `note` | ― | ― |
| 商品名 | `products.name` | `lines[].product_name` | ― | ― |
| 帳簿 → 数えた数・ズレ・金額・原因のメモ | `stocktake_items.book_stock`・`counted`・`diff`・`diff_value`・`note` | `lines[].book_stock`・`counted`・`diff`・`diff_value`・`note` | ― | ― |
| 一覧の並び | `stocktakes.created_at` の新しい順 | ― | ― | ― |

## 画面に出さない列と理由

| 表.列 | 理由 |
|---|---|
| `shops.name`・`created_at`・`updated_at` | 最初の版は 1 店だけで、画面にお店の名前を出す所がない。お店は運営者が SQL で作る（docs/deploy.md）。こみせレジとお店ごとに分けるときに使う。消さない |
| `shop_users.user_sub`・`shop_id`・`created_at` | API がログインした人のお店を決めるためだけに使う。画面から shop_id を送らせない（安全のため。database.md 7 章） |
| `products.barcode` | 3 つ目の版のバーコードの読み取りで使う。今は画面にも API にも出さないが、あとで表を作り直さないように先に用意した。消さない |
| `products.tax_rate` | 売上・粗利は税込みの売値で数える簡易な計算にした（業務ルール 4-4）。こみせレジで税率ごとに分けるときに使う。消さない |
| `products.created_at`・`updated_at` | 画面で使う所がない（在庫の動きは履歴で追える）。API は返す |
| `stock_movements.created_by` | 最初の版は店主 1 人なので出さない。スタッフのアカウントの版で「記録した人」として出す（要件定義 9-2）。API は返す |
| `stock_movements.sale_price`・`cost_price` | 1 行ごとには出さない（今回の設計で、履歴に値段を出す決まりは作っていない）。S9 の売上・原価の計算に使う。API は返す |
| `stock_movements.created_at` | 履歴の並びと時刻は `occurred_at` を使う。S8 の「もとの記録」の日時と、入出荷の記録の CSV の月にだけ使う |
| `movement_kinds.label`・`direction` | 画面は同じ呼び名を自分で持つ（store.tsx の KIND_LABEL。登録・入荷・出荷・破損・棚卸し）。`direction` は訂正の向きを確かめるトリガーが使う |
| `stocktakes.created_by`・`created_at` | 記録した人は `stock_movements.created_by` と同じ理由で出さない。`created_at` は一覧の並びにだけ使う |
| `stocktake_items.cost_price` | 画面にはズレの金額（`diff_value`）だけを出す。金額の計算のもとを残すための列 |
| `stocktake_items.movement_id`・`shop_id`・`stocktake_id` | 履歴の行・お店・回とつなぐための番号 |

- 0001 の SQL のコメントにある「売値（sale_price）は画面に出さない」は古い。売値は S3・S4 で入れ、S9 で使う（0006 の頭と database.md 5 章で直した）。
