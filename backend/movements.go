package main

// 在庫の記録（履歴）の API：GET /api/stock-movements（画面 S6）・GET /api/stock-movements/{id}（画面 S8）
// stock_movements と products の 2 つの表をつないで（JOIN）、記録に商品コードと商品名を付けて返す

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"
)

type movementHandler struct {
	db  *sql.DB
	cfg config
}

type movementJSON struct {
	ID          int64  `json:"id"`
	ProductID   int64  `json:"product_id"`
	ProductCode string `json:"product_code"`
	ProductName string `json:"product_name"`
	// 商品の今の状態（販売中・販売終了）。履歴の［訂正］を出すかに使う（2026-11-28 追加）
	ProductStatus string  `json:"product_status"`
	Kind          string  `json:"kind"`
	Quantity      int     `json:"quantity"`
	StockAfter    int     `json:"stock_after"`
	Note          *string `json:"note"`
	CorrectsID    *int64  `json:"corrects_id"`
	// 訂正後の記録なら、もとの記録（2026-11-28 追加）
	ReplacesID  *int64    `json:"replaces_id"`
	IsCorrected bool      `json:"is_corrected"`
	CreatedBy   string    `json:"created_by"`
	OccurredAt  time.Time `json:"occurred_at"`
	// 営業日（まとめて出荷で選んだ日。2026-11-29 追加）。なければ null
	BusinessDate *string   `json:"business_date"`
	CreatedAt    time.Time `json:"created_at"`
	// 棚卸しの記録なら、数えたときの帳簿の数とズレ（2026-12-03 追加）。ほかは null
	CountBook *int `json:"count_book"`
	CountDiff *int `json:"count_diff"`
	// 記録した時の 1 個あたりの売値・仕入れ価格（出荷・破損とその訂正だけ。2026-12-07 追加）。ほかは null
	SalePrice *int `json:"sale_price"`
	CostPrice *int `json:"cost_price"`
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
		if err != nil || n < 1 || n > maxMovementsPageSize {
			fields["limit"] = "1 から " + itoa(maxMovementsPageSize) + " までの整数で指定してください"
		}
		limit = n
	}
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	// 1 件多く読み、続きがあるかを見分ける
	rows, err := h.db.QueryContext(r.Context(), movementSelect+`
		 WHERE m.shop_id = $1
		   AND ($2::bigint IS NULL OR m.product_id = $2)
		   AND ($3::bigint IS NULL OR (m.occurred_at, m.id) <
		        (SELECT b.occurred_at, b.id FROM stock_movements b WHERE b.id = $3 AND b.shop_id = $1))
		 ORDER BY m.occurred_at DESC, m.id DESC
		 LIMIT $4`,
		identityFrom(r).ShopID, productID, beforeID, limit+1)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer rows.Close()

	list := movementList{Items: []movementJSON{}}
	for rows.Next() {
		m, err := scanMovement(rows)
		if err != nil {
			writeInternal(w, r, err)
			return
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

// 記録の 1 行を読む SELECT（商品と JOIN して、商品コード・商品名・状態を付ける）
// is_corrected：この記録が取り消されていれば true（履歴に「訂正済み」）
const movementSelect = `
	SELECT m.id, m.product_id, p.code, p.name, p.status, m.kind, m.quantity, m.stock_after,
	       m.note, m.corrects_id, m.replaces_id,
	       EXISTS (SELECT 1 FROM stock_movements c WHERE c.corrects_id = m.id) AS is_corrected,
	       m.created_by, m.occurred_at, m.created_at, m.business_date::text,
	       si.book_stock, si.diff, m.sale_price, m.cost_price
	  FROM stock_movements m
	  JOIN products p ON p.id = m.product_id AND p.shop_id = m.shop_id
	  LEFT JOIN stocktake_items si ON si.movement_id = m.id`

func scanMovement(s scanner) (movementJSON, error) {
	var m movementJSON
	var note sql.NullString
	var corrects, replaces sql.NullInt64
	var business sql.NullString
	var countBook, countDiff sql.NullInt64
	var salePrice, costPrice sql.NullInt64
	err := s.Scan(&m.ID, &m.ProductID, &m.ProductCode, &m.ProductName, &m.ProductStatus, &m.Kind, &m.Quantity,
		&m.StockAfter, &note, &corrects, &replaces, &m.IsCorrected, &m.CreatedBy, &m.OccurredAt, &m.CreatedAt, &business,
		&countBook, &countDiff, &salePrice, &costPrice)
	if err != nil {
		return m, err
	}
	if note.Valid {
		m.Note = &note.String
	}
	if corrects.Valid {
		m.CorrectsID = &corrects.Int64
	}
	if replaces.Valid {
		m.ReplacesID = &replaces.Int64
	}
	if business.Valid {
		m.BusinessDate = &business.String
	}
	if countBook.Valid && countDiff.Valid {
		b, d := int(countBook.Int64), int(countDiff.Int64)
		m.CountBook, m.CountDiff = &b, &d
	}
	m.SalePrice, m.CostPrice = nullIntPtr(salePrice), nullIntPtr(costPrice)
	return m, nil
}

// NULL なら nil、あれば int のポインター
func nullIntPtr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}

// 記録が見つからないとき（404）。となりのお店の記録も「見つからない」にする
func writeMovementNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "記録が見つかりません", nil)
}

// GET /api/stock-movements/{id}
func (h *movementHandler) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeMovementNotFound(w)
		return
	}
	m, err := scanMovement(h.db.QueryRowContext(r.Context(),
		movementSelect+` WHERE m.id = $1 AND m.shop_id = $2`, id, identityFrom(r).ShopID))
	if errors.Is(err, sql.ErrNoRows) {
		writeMovementNotFound(w)
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}
