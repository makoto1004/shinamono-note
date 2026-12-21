package main

// まとめて発注済みにする（POST /api/products/order）。発注書の画面から使う（2026-12-13）
// 選んだ商品の全部に、発注済みの印（今の日時）と「たのんだ数」を付ける。1 件でも付けられなければ何もしない

import (
	"net/http"
	"sort"
	"strconv"
)

type orderBulkItem struct {
	ID  *int64 `json:"id"`
	Qty *int   `json:"qty"`
}

type orderBulkCreate struct {
	Items []orderBulkItem `json:"items"`
}

func (in *orderBulkCreate) validate() map[string]string {
	f := map[string]string{}
	if len(in.Items) == 0 || len(in.Items) > maxOrderBulkItems {
		f["items"] = "発注済みにする商品を 1 件から " + itoa(maxOrderBulkItems) + " 件まで選んでください"
		return f
	}
	seen := map[int64]bool{}
	for i, it := range in.Items {
		key := "items." + strconv.Itoa(i)
		switch {
		case it.ID == nil || *it.ID < 1:
			f[key] = "商品を選んでください"
		case seen[*it.ID]:
			f[key] = "同じ商品が 2 回入っています"
		default:
			seen[*it.ID] = true
			checkInt(f, key, it.Qty, "数", 1, maxOrderQty, true)
		}
	}
	return f
}

func (h *productHandler) orderBulk(w http.ResponseWriter, r *http.Request) {
	var in orderBulkCreate
	if fields, ok := decodeJSON(w, r, &in, true); !ok {
		writeValidation(w, fields)
		return
	}
	if fields := in.validate(); len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	ctx := r.Context()
	shopID := identityFrom(r).ShopID
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer tx.Rollback()

	// 番号の小さい順にロックする（同時の操作どうしで待ち合いにならないように）
	items := append([]orderBulkItem(nil), in.Items...)
	sort.Slice(items, func(i, j int) bool { return *items[i].ID < *items[j].ID })

	// 全部を確かめてから、1 つでもだめなら何もしない（自分のお店の・販売中の・まだ発注済みでない商品だけ）
	conflicts := map[string]string{}
	for _, it := range items {
		var status string
		var ordered bool
		err := tx.QueryRowContext(ctx,
			`SELECT status, ordered_at IS NOT NULL FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`,
			*it.ID, shopID).Scan(&status, &ordered)
		key := strconv.FormatInt(*it.ID, 10)
		switch {
		case isNoRows(err):
			conflicts[key] = "見つからない商品です"
		case err != nil:
			writeInternal(w, r, err)
			return
		case status != "active":
			conflicts[key] = "販売終了の商品です"
		case ordered:
			conflicts[key] = "もう発注済みです"
		}
	}
	if len(conflicts) > 0 {
		writeError(w, http.StatusConflict, "ORDER_CONFLICT",
			"発注済みにできない商品があります。ほかの人がもう発注済みにしたかもしれません。画面を読み込み直してください", conflicts)
		return
	}

	out := make([]productJSON, 0, len(items))
	for _, it := range in.Items { // 返す順は送られた順
		p, err := scanProduct(tx.QueryRowContext(ctx, `
			UPDATE products
			   SET ordered_at = now(), ordered_qty = $1, order_canceled_at = NULL
			 WHERE id = $2 AND shop_id = $3
			RETURNING `+productColumns, *it.Qty, *it.ID, shopID))
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		out = append(out, p)
	}
	if err := tx.Commit(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}
