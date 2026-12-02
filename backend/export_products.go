package main

// 在庫の書き出し（GET /api/exports/products.csv、画面 S2。2026-12-02 追加）
// 1 行 1 商品。販売終了も含め、商品コード順。合計の行・バーコードの列は入れない

import (
	"net/http"
	"strconv"
	"time"
)

var productCSVHeader = []string{"商品コード", "商品名", "在庫", "発注点", "在庫が少ない", "仕入れ先", "仕入れ価格", "売値", "在庫の金額", "状態", "発注"}

func (h *productHandler) exportCSV(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT `+productColumns+`
		  FROM products
		 WHERE shop_id = $1
		 ORDER BY code`, identityFrom(r).ShopID)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer rows.Close()

	out := [][]string{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		out = append(out, productCSVRow(p))
	}
	if err := rows.Err(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeCSV(w, "在庫_"+time.Now().In(jst).Format("2006-01-02")+".csv", productCSVHeader, out)
}

func productCSVRow(p productJSON) []string {
	low := ""
	if p.IsLow {
		low = "少ない"
	}
	supplier := ""
	if p.Supplier != nil {
		supplier = *p.Supplier
	}
	status := "販売中"
	if p.Status == "ended" {
		status = "販売終了"
	}
	order := ""
	switch p.OrderState {
	case "waiting":
		if p.OrderedAt != nil {
			order = "発注済み（" + p.OrderedAt.In(jst).Format("2006-01-02") + "）"
		} else {
			order = "発注済み"
		}
	case "unordered":
		order = "未発注"
	}
	return []string{
		safeText(p.Code), safeText(p.Name), strconv.Itoa(p.Stock), strconv.Itoa(p.ReorderPoint), low,
		safeText(supplier), optInt(p.CostPrice), optInt(p.SalePrice), optInt(p.StockValue), status, order,
	}
}
