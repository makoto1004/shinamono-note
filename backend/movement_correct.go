package main

// 記録の訂正（POST /api/stock-movements/{id}/correct、画面 S8・F10・R7。2026-11-28 追加）
// もとの記録は直さない・消さない。1 つのトランザクションで次を足す：
//   1. 取り消しの記録：もとの商品に、もとと反対の種類・同じ数（corrects_id＝もとの記録）
//   2. 訂正後の記録：正しい商品・種類・数（replaces_id＝もとの記録）。取り消すだけのときは作らない
// 途中の在庫がマイナスにならない順で足す。最後の在庫がマイナスなら、どちらも記録しない（R1）。訂正の入荷では発注済みの印を外さない（R9）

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
		if in.Kind == nil || !validMoveKind(*in.Kind) {
			f["kind"] = moveKindMessage
		}
		checkInt(f, "quantity", in.Quantity, "数", 1, maxQuantity, true) // R6
	}
	// アプリが付ける「訂正：…の記録」と合わせて maxNoteLen（200 文字）に収まるように、maxCorrectNoteLen（150 文字）まで
	checkText(f, "note", in.Note, "メモ", maxCorrectNoteLen, false)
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
		salePrice   *int
		costPrice   *int
	}
	err = tx.QueryRowContext(ctx, `
		SELECT m.product_id, m.kind, m.quantity, m.corrects_id IS NOT NULL,
		       EXISTS (SELECT 1 FROM stock_movements c WHERE c.corrects_id = m.id), m.occurred_at,
		       m.sale_price, m.cost_price
		  FROM stock_movements m
		 WHERE m.id = $1 AND m.shop_id = $2`, origID, identityFrom(r).ShopID).Scan(
		&orig.productID, &orig.kind, &orig.quantity, &orig.isReversal, &orig.isCorrected, &orig.occurredAt, &orig.salePrice, &orig.costPrice)
	if errors.Is(err, sql.ErrNoRows) {
		writeMovementNotFound(w)
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	if orig.kind == "initial" || orig.kind == "count" || orig.isReversal || orig.isCorrected {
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
		name      string
		status    string
		stock     int
		salePrice *int
		costPrice *int
	}
	products := map[int64]*locked{}
	for _, id := range ids {
		var p locked
		err := tx.QueryRowContext(ctx,
			`SELECT name, status, stock, sale_price, cost_price FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`,
			id, identityFrom(r).ShopID).Scan(&p.name, &p.status, &p.stock, &p.salePrice, &p.costPrice)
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

	// 足す記録を計算する。「取り消し → 訂正後」の順で途中の在庫がマイナスになるときは、
	// 「訂正後 → 取り消し」の順を試す（入荷の数を直すとき、少し売れたあとでも直せるように。点検の指摘 2）。
	// どちらの順でもマイナスになる（＝最後の在庫がマイナス）なら、何も記録しない（R1）
	type plan struct {
		productID int64
		kind      string
		quantity  int
		after     int
		corrects  *int64
		replaces  *int64
		salePrice *int
		costPrice *int
	}
	// 取り消しは反対の向き：入荷 → 出荷、出荷・破損 → 入荷（2026-12-07 に破損を追加）
	reverseKind := "in"
	if orig.kind == "in" {
		reverseKind = "out"
	}
	// 値段の写し（2026-12-07）：取り消しはもとの記録の値段。訂正後は、出荷・破損なら
	// もとと同じ商品はもとの値段、別の商品（商品の間違い）はその商品の今の値段
	steps := []plan{{productID: orig.productID, kind: reverseKind, quantity: orig.quantity, corrects: &origID,
		salePrice: orig.salePrice, costPrice: orig.costPrice}}
	if !cancelOnly {
		rp := plan{productID: *in.ProductID, kind: *in.Kind, quantity: *in.Quantity, replaces: &origID}
		if isOutgoing(rp.kind) {
			if rp.productID == orig.productID && isOutgoing(orig.kind) {
				rp.salePrice, rp.costPrice = orig.salePrice, orig.costPrice
			} else {
				rp.salePrice, rp.costPrice = products[rp.productID].salePrice, products[rp.productID].costPrice
			}
		}
		steps = append(steps, rp)
	}
	// 決めた順に在庫を計算する。マイナスになった商品を返す（なければ 0）
	try := func(order []plan) ([]plan, map[int64]int, int64) {
		stock := map[int64]int{}
		for id, p := range products {
			stock[id] = p.stock
		}
		out := make([]plan, 0, len(order))
		for _, p := range order {
			if isOutgoing(p.kind) {
				stock[p.productID] -= p.quantity
			} else {
				stock[p.productID] += p.quantity
			}
			if stock[p.productID] < 0 {
				return nil, nil, p.productID
			}
			p.after = stock[p.productID]
			out = append(out, p)
		}
		return out, stock, 0
	}
	plans, finalStock, bad := try(steps)
	if bad != 0 && len(steps) == 2 {
		plans, finalStock, bad = try([]plan{steps[1], steps[0]})
	}
	if bad != 0 {
		writeError(w, http.StatusConflict, "INSUFFICIENT_STOCK",
			fmt.Sprintf("%s の在庫が足りないため訂正できません。今の在庫は %d 個です", products[bad].name, products[bad].stock), nil)
		return
	}
	for id, s := range finalStock {
		products[id].stock = s
	}
	// メモ：「訂正：11/12 17:10 の記録」＋入れたメモ
	note := "訂正：" + orig.occurredAt.In(jst).Format("1/2 15:04") + " の記録"
	if in.Note != nil {
		note += "　" + *in.Note
	}

	type added struct {
		id       int64
		reversal bool
	}
	newIDs := []added{}
	for _, p := range plans {
		var id int64
		err := tx.QueryRowContext(ctx, `
			INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, corrects_id, replaces_id, created_by, sale_price, cost_price)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			RETURNING id`,
			identityFrom(r).ShopID, p.productID, p.kind, p.quantity, p.after, note, p.corrects, p.replaces, identityFrom(r).Sub, p.salePrice, p.costPrice).Scan(&id)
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
		newIDs = append(newIDs, added{id, p.corrects != nil})
	}
	// 在庫を変える（発注済みの印は変えない）
	for id, p := range products {
		if _, err := tx.ExecContext(ctx, `UPDATE products SET stock = $1 WHERE id = $2 AND shop_id = $3`,
			p.stock, id, identityFrom(r).ShopID); err != nil {
			writeInternal(w, r, err)
			return
		}
	}

	// 返す記録は、変えたあとの商品の情報と一緒に読み直す
	result := map[string]any{"replacement": nil}
	for _, a := range newIDs {
		m, err := scanMovement(tx.QueryRowContext(ctx, movementSelect+` WHERE m.id = $1`, a.id))
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		if a.reversal {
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
		"この記録は訂正できません（登録の記録・棚卸しの記録・訂正済みの記録・訂正の取り消しの記録は訂正できません）", nil)
}
