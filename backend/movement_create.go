package main

// 入荷・出荷・破損の記録（POST /api/stock-movements、画面 S5。破損と日付は 2026-12-07 追加）。訂正は movement_correct.go（2026-11-28 から）
// 商品の行をロックしてから「在庫の確認 → 在庫の更新 → 記録の追加」を 1 つのトランザクションで行う。
// 2 つの端末から同時に出荷しても、あとの方は前の方が終わるまで待つので、在庫はマイナスにならない（R1）

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
)

type movementCreate struct {
	ProductID  *int64  `json:"product_id"`
	Kind       *string `json:"kind"`
	Quantity   *int    `json:"quantity"`
	Note       *string `json:"note"`
	CorrectsID *int64  `json:"corrects_id"`
	// 実際に入荷・出荷した日（営業日。2026-12-07 追加）。空なら記録した日
	BusinessDate *string `json:"business_date"`
}

// 入出荷で選べる種類：入荷・出荷（販売）・破損（2026-12-07 に破損を追加）
func validMoveKind(k string) bool {
	return k == "in" || k == "out" || k == "damage"
}

// 在庫が減る種類（出荷・破損）。在庫の確かめと、値段の写しに使う
func isOutgoing(k string) bool {
	return k == "out" || k == "damage"
}

const moveKindMessage = "入荷・出荷・破損のどれかを選んでください"

func (in *movementCreate) validate() map[string]string {
	f := map[string]string{}
	if in.ProductID == nil || *in.ProductID < 1 {
		f["product_id"] = "商品を選んでください"
	}
	if in.Kind == nil || !validMoveKind(*in.Kind) {
		f["kind"] = moveKindMessage
	}
	checkInt(f, "quantity", in.Quantity, "数", 1, maxQuantity, true) // R6
	checkText(f, "note", in.Note, "メモ", maxNoteLen, false)
	in.Note = emptyToNil(in.Note)
	in.BusinessDate = emptyToNil(in.BusinessDate)
	checkBusinessDate(f, "business_date", in.BusinessDate)
	if in.CorrectsID != nil {
		f["corrects_id"] = "訂正は、履歴の［訂正］（記録の訂正の画面）から行ってください"
	}
	return f
}

// POST /api/stock-movements
func (h *movementHandler) create(w http.ResponseWriter, r *http.Request) {
	var in movementCreate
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

	// 商品の行をロックする（ほかの記録は、このトランザクションが終わるまで待つ）
	var stock int
	var status string
	err = tx.QueryRowContext(ctx,
		`SELECT stock, status FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`,
		*in.ProductID, identityFrom(r).ShopID).Scan(&stock, &status)
	if errors.Is(err, sql.ErrNoRows) {
		writeNotFound(w)
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	if status != "active" {
		writeError(w, http.StatusConflict, "PRODUCT_ENDED", "販売終了の商品は、入荷・出荷を記録できません。先に販売を再開してください", nil)
		return
	}

	after := stock + *in.Quantity
	if isOutgoing(*in.Kind) {
		if *in.Quantity > stock { // R1
			current := stock
			writeJSON(w, http.StatusConflict, errorJSON{Error: errorBody{
				Code:         "INSUFFICIENT_STOCK",
				Message:      fmt.Sprintf("在庫が足りません。今の在庫は %d 個です", stock),
				Fields:       map[string]string{"quantity": fmt.Sprintf("%d 個以下にしてください", stock)},
				CurrentStock: &current,
			}})
			return
		}
		after = stock - *in.Quantity
	}

	// 在庫を変える。入荷なら発注済みの印も外す（R9）
	unmark := *in.Kind == "in"
	p, err := scanProduct(tx.QueryRowContext(ctx, `
		UPDATE products
		   SET stock = $1,
		       ordered_at = CASE WHEN $2 THEN NULL ELSE ordered_at END,
		       ordered_qty = CASE WHEN $2 THEN NULL ELSE ordered_qty END
		 WHERE id = $3 AND shop_id = $4
		RETURNING `+productColumns, after, unmark, *in.ProductID, identityFrom(r).ShopID))
	if err != nil {
		writeInternal(w, r, err)
		return
	}

	m := movementJSON{
		ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name,
		Kind: *in.Kind, Quantity: *in.Quantity, StockAfter: after,
		Note: in.Note, CreatedBy: identityFrom(r).Sub, ProductStatus: p.Status, BusinessDate: in.BusinessDate,
	}
	// 出荷・破損には、記録した時の商品の値段を写す（値段を変えても過去の売上が変わらないように。2026-12-07）
	if isOutgoing(m.Kind) {
		m.SalePrice, m.CostPrice = p.SalePrice, p.CostPrice
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, business_date, created_by, sale_price, cost_price)
		VALUES ($1, $2, $3, $4, $5, $6, $7::date, $8, $9, $10)
		RETURNING id, occurred_at, created_at`,
		identityFrom(r).ShopID, p.ID, m.Kind, m.Quantity, m.StockAfter, m.Note, m.BusinessDate, m.CreatedBy, m.SalePrice, m.CostPrice).Scan(&m.ID, &m.OccurredAt, &m.CreatedAt)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"movement": m, "product": p})
}
