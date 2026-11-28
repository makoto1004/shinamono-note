package main

// 売上・粗利（GET /api/reports/sales?month=2026-11、画面 S9・F9・R11。2026-11-28 追加）
// 表は足さず、出荷の記録と商品の今の売値・仕入れ価格から計算する（business-rules.md 4-4）

import (
	"database/sql"
	"net/http"
	"regexp"
)

type salesItemJSON struct {
	ProductID   int64  `json:"product_id"`
	ProductCode string `json:"product_code"`
	ProductName string `json:"product_name"`
	Quantity    int64  `json:"quantity"`
	Sales       *int64 `json:"sales"`
	Cost        *int64 `json:"cost"`
	GrossProfit *int64 `json:"gross_profit"`
}

type salesTotalJSON struct {
	Sales       int64 `json:"sales"`
	Cost        int64 `json:"cost"`
	GrossProfit int64 `json:"gross_profit"`
}

type salesReportJSON struct {
	Month            string          `json:"month"`
	Items            []salesItemJSON `json:"items"`
	Total            salesTotalJSON  `json:"total"`
	MissingSalePrice int             `json:"missing_sale_price_count"`
	MissingCostPrice int             `json:"missing_cost_price_count"`
}

var monthPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

// 販売数：ふつうの出荷と訂正後の出荷は足し、出荷を取り消した記録（入荷）は引く。
// 入荷を取り消した記録（出荷）は販売ではないので数えない。
// 月は、取り消し・訂正後なら もとの記録の起きた時刻、そのほかは自分の起きた時刻で決める（日本時間）
const salesSQL = `
	WITH moves AS (
		SELECT m.product_id,
		       CASE WHEN m.kind = 'out' THEN m.quantity ELSE -m.quantity END AS qty,
		       COALESCE(o.occurred_at, m.occurred_at) AS counted_at
		  FROM stock_movements m
		  LEFT JOIN stock_movements o ON o.id = COALESCE(m.corrects_id, m.replaces_id)
		 WHERE m.shop_id = $1
		   AND ((m.kind = 'out' AND m.corrects_id IS NULL)
		        OR (m.corrects_id IS NOT NULL AND o.kind = 'out'))
	), sold AS (
		SELECT product_id, sum(qty) AS qty
		  FROM moves
		 WHERE counted_at >= (($2 || '-01')::timestamp AT TIME ZONE 'Asia/Tokyo')
		   AND counted_at <  ((($2 || '-01')::date + interval '1 month')::timestamp AT TIME ZONE 'Asia/Tokyo')
		 GROUP BY product_id
		HAVING sum(qty) > 0
	)
	SELECT p.id, p.code, p.name, s.qty,
	       s.qty * p.sale_price::bigint AS sales,
	       s.qty * p.cost_price::bigint AS cost
	  FROM sold s
	  JOIN products p ON p.id = s.product_id AND p.shop_id = $1
	 ORDER BY sales DESC NULLS LAST, p.code`

// GET /api/reports/sales?month=YYYY-MM
func (h *movementHandler) sales(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	if !monthPattern.MatchString(month) {
		writeValidation(w, map[string]string{"month": "月は 2026-11 の形で指定してください"})
		return
	}
	rows, err := h.db.QueryContext(r.Context(), salesSQL, h.cfg.DevShopID, month)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer rows.Close()

	rep := salesReportJSON{Month: month, Items: []salesItemJSON{}}
	for rows.Next() {
		var it salesItemJSON
		var sales, cost sql.NullInt64
		if err := rows.Scan(&it.ProductID, &it.ProductCode, &it.ProductName, &it.Quantity, &sales, &cost); err != nil {
			writeInternal(w, r, err)
			return
		}
		if sales.Valid {
			it.Sales = &sales.Int64
			rep.Total.Sales += sales.Int64
		} else {
			rep.MissingSalePrice++
		}
		if cost.Valid {
			it.Cost = &cost.Int64
			rep.Total.Cost += cost.Int64
		} else {
			rep.MissingCostPrice++
		}
		// 粗利は、売値と仕入れ価格の両方がある商品だけ
		if sales.Valid && cost.Valid {
			g := sales.Int64 - cost.Int64
			it.GrossProfit = &g
			rep.Total.GrossProfit += g
		}
		rep.Items = append(rep.Items, it)
	}
	if err := rows.Err(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
