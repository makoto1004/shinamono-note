package main

// 入荷・出荷・訂正の記録（POST /api/stock-movements、画面 S5）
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
}

func (in *movementCreate) validate() map[string]string {
	f := map[string]string{}
	if in.ProductID == nil || *in.ProductID < 1 {
		f["product_id"] = "商品を選んでください"
	}
	if in.Kind == nil || (*in.Kind != "in" && *in.Kind != "out") {
		f["kind"] = "入荷（in）か出荷（out）を選んでください"
	}
	checkInt(f, "quantity", in.Quantity, "数", 1, 999999, true) // R6
	checkText(f, "note", in.Note, "メモ", 200, false)
	in.Note = emptyToNil(in.Note)
	if in.CorrectsID != nil && *in.CorrectsID < 1 {
		f["corrects_id"] = "訂正のもとの記録を正しく指定してください"
	}
	return f
}

func writeInvalidCorrection(w http.ResponseWriter) {
	writeError(w, http.StatusConflict, "INVALID_CORRECTION",
		"訂正は、同じ商品の入荷・出荷の記録に、反対の種類で記録してください（登録の記録は訂正できません）", nil)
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
		*in.ProductID, h.cfg.DevShopID).Scan(&stock, &status)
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

	// 訂正（R7）：もとの記録が同じお店・同じ商品で、入荷・出荷の反対の種類か
	if in.CorrectsID != nil {
		var origProduct int64
		var origKind string
		err := tx.QueryRowContext(ctx,
			`SELECT product_id, kind FROM stock_movements WHERE id = $1 AND shop_id = $2`,
			*in.CorrectsID, h.cfg.DevShopID).Scan(&origProduct, &origKind)
		if errors.Is(err, sql.ErrNoRows) {
			writeInvalidCorrection(w)
			return
		}
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		if origProduct != *in.ProductID || origKind == "initial" || origKind == *in.Kind {
			writeInvalidCorrection(w)
			return
		}
	}

	after := stock + *in.Quantity
	if *in.Kind == "out" {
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

	// 在庫を変える。入荷なら発注済みの印も外す（R9）。
	// ただし訂正の入荷は、品物が届いたわけではないので外さない
	unmark := *in.Kind == "in" && in.CorrectsID == nil
	p, err := scanProduct(tx.QueryRowContext(ctx, `
		UPDATE products
		   SET stock = $1,
		       ordered_at = CASE WHEN $2 THEN NULL ELSE ordered_at END
		 WHERE id = $3 AND shop_id = $4
		RETURNING `+productColumns, after, unmark, *in.ProductID, h.cfg.DevShopID))
	if err != nil {
		writeInternal(w, r, err)
		return
	}

	m := movementJSON{
		ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name,
		Kind: *in.Kind, Quantity: *in.Quantity, StockAfter: after,
		Note: in.Note, CorrectsID: in.CorrectsID, CreatedBy: h.cfg.DevUserSub,
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, corrects_id, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at`,
		h.cfg.DevShopID, p.ID, m.Kind, m.Quantity, m.StockAfter, m.Note, m.CorrectsID, m.CreatedBy).Scan(&m.ID, &m.CreatedAt)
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
