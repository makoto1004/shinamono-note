package main

// 入力の上限をまとめたところ（Issue #43）。
// 数や文字数の上限は docs/business-rules.md 3 章と、データベースの決まり（database/migrations の CHECK 制約・VARCHAR の長さ）に合わせている。
// 値を変えるときは、データベースの決まりと画面（frontend の LIMITS）も合わせて直すこと。

// 文字数の上限（文字の数で数える。バイト数ではない）
const (
	maxCodeLen        = 32  // 商品コード（products.code VARCHAR(32)）
	maxNameLen        = 100 // 商品名（products.name VARCHAR(100)）
	maxSupplierLen    = 100 // 仕入れ先（products.supplier VARCHAR(100)）
	maxNoteLen        = 200 // 入出荷・棚卸しのメモ（stock_movements.note・stocktakes.note VARCHAR(200)）
	maxCorrectNoteLen = 150 // 訂正のメモ。アプリが付ける「訂正：…の記録」と合わせて maxNoteLen に収まるようにする
	maxCountNoteLen   = 100 // 棚卸しの商品ごとの原因のメモ（stocktake_items.note VARCHAR(100)）
	maxSearchLen      = 100 // 商品一覧の検索の言葉（GET /api/products の q）
)

// 数の上限
const (
	maxQuantity = 999999  // 在庫の数・入出荷の数・発注点・棚卸しの数（products.reorder_point・stocktake_items.counted などの CHECK）
	maxPrice    = 9999999 // 仕入れ価格・売値（円。products.cost_price・sale_price などの CHECK）
	maxOrderQty = 99999   // いつもの発注数・たのんだ数（products.usual_order_qty・ordered_qty の CHECK）
)

// 1 回に送れる件数の上限
const (
	bulkMaxLines         = 500  // まとめて入出荷の行の数
	stocktakeMaxItems    = 2000 // 棚卸しの商品の数
	maxOrderBulkItems    = 200  // まとめて発注済みにする商品の数
	maxMovementsPageSize = 100  // 履歴を 1 回に返す件数（GET /api/stock-movements の limit）
)

// 1 回に送れる中身（JSON）の大きさの上限（バイト。2026-12-24）
// 棚卸しは 2,000 件 × 原因のメモ 100 文字（1 文字 最大 4 バイト）で約 1MB になるので、棚卸しだけ大きくする。
// ほかの書き込みは今までどおり 64KB（まとめて入出荷の 500 行でも 30KB ほど）
const (
	maxBodyBytes          = 64 << 10 // 64KB
	stocktakeMaxBodyBytes = 2 << 20  // 2MB
)
