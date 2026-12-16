package main

// まとめて入出荷（POST /api/stock-movements/bulk、画面 S7・R10）。2026-12-07 に入荷・破損も選べるようにした
// 閉店後に売れた数・届いた荷物・破損を、1 つの種類と 1 つの日付でまとめて記録する。
// 1 行でも記録できない行があれば、どれも記録しない（1 つのトランザクション）

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"
)

const bulkMaxLines = 500

type bulkLine struct {
	ProductID *int64 `json:"product_id"`
	Quantity  *int   `json:"quantity"`
}

type bulkCreate struct {
	// 種類（in・out・damage）。1 回のまとめ登録は 1 つの種類（2026-12-07）
	Kind  *string    `json:"kind"`
	Note  *string    `json:"note"`
	Lines []bulkLine `json:"lines"`
	// 営業日（売れた日）。売上・粗利の月をこの日で決める（2026-11-29、点検の指摘 3）。空なら記録した日
	BusinessDate *string `json:"business_date"`
}

// エラーの行は、商品の番号（文字）をキーにして理由を返す（画面がその行の下に出す）
func (in *bulkCreate) validate() map[string]string {
	f := map[string]string{}
	if in.Kind == nil || !validMoveKind(*in.Kind) {
		f["kind"] = moveKindMessage
	}
	checkText(f, "note", in.Note, "メモ", 200, false)
	in.Note = emptyToNil(in.Note)
	in.BusinessDate = emptyToNil(in.BusinessDate)
	checkBusinessDate(f, "business_date", in.BusinessDate)
	switch {
	case len(in.Lines) == 0:
		f["lines"] = "数を入れた商品がありません"
		return f
	case len(in.Lines) > bulkMaxLines:
		f["lines"] = "一度に記録できるのは " + itoa(bulkMaxLines) + " 件までです"
		return f
	}
	seen := map[int64]bool{}
	for i, l := range in.Lines {
		if l.ProductID == nil || *l.ProductID < 1 {
			f["lines."+strconv.Itoa(i)] = "商品を正しく指定してください"
			continue
		}
		key := strconv.FormatInt(*l.ProductID, 10)
		if seen[*l.ProductID] {
			f[key] = "同じ商品が 2 回入っています"
			continue
		}
		seen[*l.ProductID] = true
		checkInt(f, key, l.Quantity, "数", 1, 999999, true) // R6
	}
	return f
}

// 営業日（棚卸しの日）：今日（日本時間）から 31 日前まで。未来の日は入れられない。空（nil）なら確かめない
// まとめて出荷と棚卸しで同じ決まり（2026-12-03 に切り出し）
func checkBusinessDate(f map[string]string, key string, v *string) {
	if v == nil {
		return
	}
	d, err := time.ParseInLocation("2006-01-02", *v, jst)
	y, mo, da := time.Now().In(jst).Date()
	today := time.Date(y, mo, da, 0, 0, 0, 0, jst)
	switch {
	case err != nil:
		f[key] = "日付は 2026-11-29 の形で入れてください"
	case d.After(today):
		f[key] = "未来の日付は入れられません"
	case d.Before(today.AddDate(0, 0, -31)):
		f[key] = "31 日より前の日付は入れられません"
	}
}

// POST /api/stock-movements/bulk
func (h *movementHandler) bulkMove(w http.ResponseWriter, r *http.Request) {
	var in bulkCreate
	if fields, ok := decodeJSON(w, r, &in, false); !ok {
		writeValidation(w, fields)
		return
	}
	if fields := in.validate(); len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer tx.Rollback()

	// 商品の行を、番号の小さい順にロックする（同時のまとめて出荷どうしで待ち合いにならないように）
	lines := append([]bulkLine(nil), in.Lines...)
	sort.Slice(lines, func(i, j int) bool { return *lines[i].ProductID < *lines[j].ProductID })

	type locked struct {
		stock     int
		status    string
		salePrice *int
		costPrice *int
	}
	stocks := map[int64]locked{}
	for _, l := range lines {
		var s locked
		err := tx.QueryRowContext(ctx,
			`SELECT stock, status, sale_price, cost_price FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`,
			*l.ProductID, identityFrom(r).ShopID).Scan(&s.stock, &s.status, &s.salePrice, &s.costPrice)
		if err == nil {
			stocks[*l.ProductID] = s
		} else if !isNoRows(err) {
			writeInternal(w, r, err)
			return
		}
	}

	// 全部の行を確かめてから、1 つでもだめなら何もしない
	rowErrors := map[string]string{}
	code := "INSUFFICIENT_STOCK"
	for _, l := range lines {
		key := strconv.FormatInt(*l.ProductID, 10)
		s, found := stocks[*l.ProductID]
		switch {
		case !found || s.status != "active":
			rowErrors[key] = "この商品は記録できません（販売終了か、見つかりません）"
			code = "PRODUCT_ENDED"
		case isOutgoing(*in.Kind) && *l.Quantity > s.stock: // R1
			rowErrors[key] = fmt.Sprintf("在庫が足りません。今の在庫は %d 個です", s.stock)
		}
	}
	if len(rowErrors) > 0 {
		writeError(w, http.StatusConflict, code, "記録できない商品があります。どれも記録していません", rowErrors)
		return
	}

	movements := make([]movementJSON, 0, len(in.Lines))
	for _, l := range in.Lines { // 返す順は送られた順
		s := stocks[*l.ProductID]
		after := s.stock + *l.Quantity
		if isOutgoing(*in.Kind) {
			after = s.stock - *l.Quantity
		}
		m := movementJSON{
			ProductID: *l.ProductID, Kind: *in.Kind, Quantity: *l.Quantity, StockAfter: after,
			Note: in.Note, CreatedBy: identityFrom(r).Sub, ProductStatus: "active", BusinessDate: in.BusinessDate,
		}
		// 出荷・破損には記録した時の値段を写す（2026-12-07）
		if isOutgoing(m.Kind) {
			m.SalePrice, m.CostPrice = s.salePrice, s.costPrice
		}
		// 入荷なら発注済みの印も外す（1 件ずつの入荷と同じ。R9）
		err := tx.QueryRowContext(ctx,
			`UPDATE products SET stock = $1, ordered_at = CASE WHEN $4 THEN NULL ELSE ordered_at END,
			       ordered_qty = CASE WHEN $4 THEN NULL ELSE ordered_qty END
			  WHERE id = $2 AND shop_id = $3 RETURNING code, name`,
			after, m.ProductID, identityFrom(r).ShopID, m.Kind == "in").Scan(&m.ProductCode, &m.ProductName)
		if err == nil {
			err = tx.QueryRowContext(ctx, `
				INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, business_date, created_by, sale_price, cost_price)
				VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10)
				RETURNING id, occurred_at, created_at`,
				identityFrom(r).ShopID, m.ProductID, m.Kind, m.Quantity, after, m.Note, m.BusinessDate, m.CreatedBy, m.SalePrice, m.CostPrice).Scan(&m.ID, &m.OccurredAt, &m.CreatedAt)
		}
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		movements = append(movements, m)
	}
	if err := tx.Commit(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"count": len(movements), "movements": movements})
}
