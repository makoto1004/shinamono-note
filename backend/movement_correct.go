package main

// 記録の訂正（POST /api/stock-movements/{id}/correct、画面 S8・F10・R7。2026-11-28 追加）
// もとの記録は直さない・消さない。1 つのトランザクションで次を足す：
//   1. 取り消しの記録：もとの商品に、もとと反対の種類・同じ数（corrects_id＝もとの記録）
//   2. 訂正後の記録：正しい商品・種類・数（replaces_id＝もとの記録）。取り消すだけのときは作らない
// どちらかで在庫がマイナスになるなら、どちらも記録しない（R1）。訂正の入荷では発注済みの印を外さない（R9）

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/lib/pq"
)

type movementCorrect struct {
	CancelOnly *bool   `json:"cancel_only"`
	ProductID  *int64  `json:"product_id"`
	Kind       *string `json:"kind"`
	Quantity   *int    `json:"quantity"`
	Note       *string `json:"note"`
}

func (in *movementCorrect) validate() map[string]string {
	f := map[string]string{}
	if in.CancelOnly == nil {
		f["cancel_only"] = "取り消すだけかどうか（true か false）を指定してください"
		return f
	}
	if !*in.CancelOnly {
		if in.ProductID == nil || *in.ProductID < 1 {
			f["product_id"] = "正しい商品を選んでください"
		}
		if in.Kind == nil || (*in.Kind != "in" && *in.Kind != "out") {
			f["kind"] = "正しい種類（入荷か出荷）を選んでください"
		}
		checkInt(f, "quantity", in.Quantity, "数", 1, 999999, true) // R6
	}
	// アプリが付ける「訂正：…の記録」と合わせて 200 文字に収まるように 150 文字まで
	checkText(f, "note", in.Note, "メモ", 150, false)
	in.Note = emptyToNil(in.Note)
	return f
}

var jst = time.FixedZone("JST", 9*60*60)

// POST /api/stock-movements/{id}/correct
func (h *movementHandler) correct(w http.ResponseWriter, r *http.Request) {
	origID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || origID < 1 {
		writeMovementNotFound(w)
		return
	}
	var in movementCorrect
	if fields, ok := decodeJSON(w, r, &in, true); !ok {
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

	// もとの記録
	var orig struct {
		productID   int64
		kind        string
		quantity    int
		isReversal  bool
		isCorrected bool
		occurredAt  time.Time
	}
	err = tx.QueryRowContext(ctx, `
		SELECT m.product_id, m.kind, m.quantity, m.corrects_id IS NOT NULL,
		       EXISTS (SELECT 1 FROM stock_movements c WHERE c.corrects_id = m.id), m.occurred_at
		  FROM stock_movements m
		 WHERE m.id = $1 AND m.shop_id = $2`, origID, h.cfg.DevShopID).Scan(
		&orig.productID, &orig.kind, &orig.quantity, &orig.isReversal, &orig.isCorrected, &orig.occurredAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeMovementNotFound(w)
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	if orig.kind == "initial" || orig.isReversal || orig.isCorrected {
		writeNotCorrectable(w)
		return
	}
	cancelOnly := *in.CancelOnly
	if !cancelOnly && *in.ProductID == orig.productID && *in.Kind == orig.kind && *in.Quantity == orig.quantity {
		writeError(w, http.StatusUnprocessableEntity, "NO_CHANGE", "直す所がありません。商品・種類・数のどれかを変えてください", nil)
		return
	}

	// 関係する商品の行を、番号の小さい順にロックする（ほかの記録と待ち合いにならないように）
	ids := []int64{orig.productID}
	if !cancelOnly && *in.ProductID != orig.productID {
		ids = append(ids, *in.ProductID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	type locked struct {
		name   string
		status string
		stock  int
	}
	products := map[int64]*locked{}
	for _, id := range ids {
		var p locked
		err := tx.QueryRowContext(ctx,
			`SELECT name, status, stock FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`,
			id, h.cfg.DevShopID).Scan(&p.name, &p.status, &p.stock)
		if errors.Is(err, sql.ErrNoRows) {
			writeValidation(w, map[string]string{"product_id": "商品が見つかりません"})
			return
		}
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		products[id] = &p
	}
	if !cancelOnly && products[*in.ProductID].status != "active" {
		writeError(w, http.StatusConflict, "PRODUCT_ENDED", "販売終了の商品には直せません。販売中の商品を選んでください",
			map[string]string{"product_id": "販売中の商品を選んでください"})
		return
	}

	// 足す記録を順に計算する（在庫がマイナスになるなら、何も記録しない）
	type plan struct {
		productID int64
		kind      string
		quantity  int
		after     int
		corrects  *int64
		replaces  *int64
	}
	before := map[int64]int{}
	for id, p := range products {
		before[id] = p.stock
	}
	apply := func(productID int64, kind string, qty int) (int, bool) {
		p := products[productID]
		next := p.stock + qty
		if kind == "out" {
			next = p.stock - qty
		}
		if next < 0 {
			return 0, false
		}
		p.stock = next
		return next, true
	}
	insufficient := func(productID int64) {
		writeError(w, http.StatusConflict, "INSUFFICIENT_STOCK",
			fmt.Sprintf("%s の在庫が足りないため訂正できません。今の在庫は %d 個です", products[productID].name, before[productID]), nil)
	}

	reverseKind := "in"
	if orig.kind == "in" {
		reverseKind = "out"
	}
	plans := []plan{}
	after, ok := apply(orig.productID, reverseKind, orig.quantity)
	if !ok {
		insufficient(orig.productID)
		return
	}
	plans = append(plans, plan{productID: orig.productID, kind: reverseKind, quantity: orig.quantity, after: after, corrects: &origID})
	if !cancelOnly {
		after, ok := apply(*in.ProductID, *in.Kind, *in.Quantity)
		if !ok {
			insufficient(*in.ProductID)
			return
		}
		plans = append(plans, plan{productID: *in.ProductID, kind: *in.Kind, quantity: *in.Quantity, after: after, replaces: &origID})
	}

	// メモ：「訂正：11/12 17:10 の記録」＋入れたメモ
	note := "訂正：" + orig.occurredAt.In(jst).Format("1/2 15:04") + " の記録"
	if in.Note != nil {
		note += "　" + *in.Note
	}

	newIDs := []int64{}
	for _, p := range plans {
		var id int64
		err := tx.QueryRowContext(ctx, `
			INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, corrects_id, replaces_id, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id`,
			h.cfg.DevShopID, p.productID, p.kind, p.quantity, p.after, note, p.corrects, p.replaces, h.cfg.DevUserSub).Scan(&id)
		if err != nil {
			// 同じ記録を同時に訂正したとき（一意の索引で後の方が止まる）
			var pqErr *pq.Error
			if errors.As(err, &pqErr) && pqErr.Code == "23505" {
				writeNotCorrectable(w)
				return
			}
			writeInternal(w, r, err)
			return
		}
		newIDs = append(newIDs, id)
	}
	// 在庫を変える（発注済みの印は変えない）
	for id, p := range products {
		if _, err := tx.ExecContext(ctx, `UPDATE products SET stock = $1 WHERE id = $2 AND shop_id = $3`,
			p.stock, id, h.cfg.DevShopID); err != nil {
			writeInternal(w, r, err)
			return
		}
	}

	// 返す記録は、変えたあとの商品の情報と一緒に読み直す
	result := map[string]any{"replacement": nil}
	for i, id := range newIDs {
		m, err := scanMovement(tx.QueryRowContext(ctx, movementSelect+` WHERE m.id = $1`, id))
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		if i == 0 {
			result["reversal"] = m
		} else {
			result["replacement"] = m
		}
	}
	if err := tx.Commit(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func writeNotCorrectable(w http.ResponseWriter) {
	writeError(w, http.StatusConflict, "NOT_CORRECTABLE",
		"この記録は訂正できません（登録の記録・訂正済みの記録・訂正の取り消しの記録は訂正できません）", nil)
}
