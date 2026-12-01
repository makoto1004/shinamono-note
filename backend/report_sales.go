package main

// 売上・粗利（GET /api/reports/sales?month=2026-11、画面 S9・F9・R11。2026-11-28 追加）
// 表は足さず、出荷の記録と商品の今の売値・仕入れ価格から計算する（business-rules.md 4-4）

import (
	"database/sql"
	"net/http"
	"regexp"
	"time"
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
// 月は、訂正のつながり（取り消し・訂正後 → もとの記録 → …）をいちばん最初の記録までさかのぼり、
// その記録の営業日（まとめて出荷で選んだ日）か、なければ起きた日（日本時間）で決める（点検の指摘 1・3）
const salesSQL = `
	WITH RECURSIVE chain AS (
		SELECT id, id AS root_id
		  FROM stock_movements
		 WHERE shop_id = $1 AND corrects_id IS NULL AND replaces_id IS NULL
		UNION ALL
		SELECT c.id, chain.root_id
		  FROM stock_movements c
		  JOIN chain ON COALESCE(c.corrects_id, c.replaces_id) = chain.id
		 WHERE c.shop_id = $1
	), moves AS (
		SELECT m.product_id,
		       CASE WHEN m.kind = 'out' THEN m.quantity ELSE -m.quantity END AS qty,
		       COALESCE(r.business_date, (r.occurred_at AT TIME ZONE 'Asia/Tokyo')::date) AS counted_on
		  FROM stock_movements m
		  JOIN chain ON chain.id = m.id
		  JOIN stock_movements r ON r.id = chain.root_id
		  LEFT JOIN stock_movements o ON o.id = m.corrects_id
		 WHERE m.shop_id = $1
		   AND ((m.kind = 'out' AND m.corrects_id IS NULL)
		        OR (m.corrects_id IS NOT NULL AND o.kind = 'out'))
	), sold AS (
		SELECT product_id, sum(qty) AS qty
		  FROM moves
		 WHERE counted_on >= ($2 || '-01')::date
		   AND counted_on <  (($2 || '-01')::date + interval '1 month')::date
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
	// 形と、年の範囲（2000〜2100 年）を確かめる（点検の指摘 5）
	if t, err := time.Parse("2006-01", month); !monthPattern.MatchString(month) || err != nil || t.Year() < 2000 || t.Year() > 2100 {
		writeValidation(w, map[string]string{"month": "月は 2026-11 の形で指定してください"})
		return
	}
	rows, err := h.db.QueryContext(r.Context(), salesSQL, identityFrom(r).ShopID, month)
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
		} else {
			rep.MissingSalePrice++
		}
		if cost.Valid {
			it.Cost = &cost.Int64
		} else {
			rep.MissingCostPrice++
		}
		// 合計は、売値と仕入れ価格の両方がある商品だけでそろえる（売上 − 原価 ＝ 粗利。点検の指摘 4）
		if sales.Valid && cost.Valid {
			g := sales.Int64 - cost.Int64
			it.GrossProfit = &g
			rep.Total.Sales += sales.Int64
			rep.Total.Cost += cost.Int64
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
