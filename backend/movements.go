package main

// 在庫の記録（履歴）の API：GET /api/stock-movements（画面 S6）
// stock_movements と products の 2 つの表をつないで（JOIN）、記録に商品コードと商品名を付けて返す

import (
	"database/sql"
	"net/http"
	"strconv"
	"time"
)

type movementHandler struct {
	db  *sql.DB
	cfg config
}

type movementJSON struct {
	ID          int64     `json:"id"`
	ProductID   int64     `json:"product_id"`
	ProductCode string    `json:"product_code"`
	ProductName string    `json:"product_name"`
	Kind        string    `json:"kind"`
	Quantity    int       `json:"quantity"`
	StockAfter  int       `json:"stock_after"`
	Note        *string   `json:"note"`
	CorrectsID  *int64    `json:"corrects_id"`
	IsCorrected bool      `json:"is_corrected"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

type movementList struct {
	Items        []movementJSON `json:"items"`
	NextBeforeID *int64         `json:"next_before_id"`
}

// GET /api/stock-movements?product_id=&limit=&before_id=
// 新しい順（起きた時刻 → id）。続きは next_before_id を before_id に入れて読む
func (h *movementHandler) list(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	fields := map[string]string{}
	productID, ok := parseOptionalID(query.Get("product_id"))
	if !ok {
		fields["product_id"] = "商品の番号は 1 以上の整数で指定してください"
	}
	beforeID, ok := parseOptionalID(query.Get("before_id"))
	if !ok {
		fields["before_id"] = "1 以上の整数で指定してください"
	}
	limit := 50
	if s := query.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 || n > 100 {
			fields["limit"] = "1 から 100 までの整数で指定してください"
		}
		limit = n
	}
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	// 1 件多く読み、続きがあるかを見分ける
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT m.id, m.product_id, p.code, p.name, m.kind, m.quantity, m.stock_after,
		       m.note, m.corrects_id,
		       EXISTS (SELECT 1 FROM stock_movements c WHERE c.corrects_id = m.id) AS is_corrected,
		       m.created_by, m.created_at
		  FROM stock_movements m
		  JOIN products p ON p.id = m.product_id AND p.shop_id = m.shop_id
		 WHERE m.shop_id = $1
		   AND ($2::bigint IS NULL OR m.product_id = $2)
		   AND ($3::bigint IS NULL OR (m.occurred_at, m.id) <
		        (SELECT b.occurred_at, b.id FROM stock_movements b WHERE b.id = $3 AND b.shop_id = $1))
		 ORDER BY m.occurred_at DESC, m.id DESC
		 LIMIT $4`,
		h.cfg.DevShopID, productID, beforeID, limit+1)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer rows.Close()

	list := movementList{Items: []movementJSON{}}
	for rows.Next() {
		var m movementJSON
		var note sql.NullString
		var corrects sql.NullInt64
		if err := rows.Scan(&m.ID, &m.ProductID, &m.ProductCode, &m.ProductName, &m.Kind, &m.Quantity,
			&m.StockAfter, &note, &corrects, &m.IsCorrected, &m.CreatedBy, &m.CreatedAt); err != nil {
			writeInternal(w, r, err)
			return
		}
		if note.Valid {
			m.Note = &note.String
		}
		if corrects.Valid {
			m.CorrectsID = &corrects.Int64
		}
		list.Items = append(list.Items, m)
	}
	if err := rows.Err(); err != nil {
		writeInternal(w, r, err)
		return
	}
	if len(list.Items) > limit {
		list.Items = list.Items[:limit]
		last := list.Items[limit-1].ID
		list.NextBeforeID = &last
	}
	writeJSON(w, http.StatusOK, list)
}

// 空なら「指定なし」（nil）。入っていれば 1 以上の整数か確かめる
func parseOptionalID(s string) (*int64, bool) {
	if s == "" {
		return nil, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 {
		return nil, false
	}
	return &n, true
}
