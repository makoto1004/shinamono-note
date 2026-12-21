package main

// 商品を 1 つ取る・編集する・販売終了／再開・発注済みの印（openapi.yaml の /api/products/{id}…）
// どれも「自分のお店の商品」だけを扱う。となりのお店の商品は 404（あるかどうかも教えない）

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/lib/pq"
)

// URL の {id} を読む。数でない・1 未満なら 404 を返して false
func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeNotFound(w)
		return 0, false
	}
	return id, true
}

// UPDATE … RETURNING の結果を返す。見つからなければ 404、商品コードの重なりは 409
func (h *productHandler) writeUpdated(w http.ResponseWriter, r *http.Request, row *sql.Row) {
	p, err := scanProduct(row)
	if errors.Is(err, sql.ErrNoRows) {
		writeNotFound(w)
		return
	}
	if err != nil {
		h.writeUpdatedErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// UPDATE の失敗を返す。商品コードの重なり・販売終了の商品への発注は 409、ほかは 500
func (h *productHandler) writeUpdatedErr(w http.ResponseWriter, r *http.Request, err error) {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		switch {
		case pqErr.Code == "23505" && pqErr.Constraint == "products_shop_code_key":
			writeError(w, http.StatusConflict, "DUPLICATE_CODE", "この商品コードはすでに使われています（販売終了の商品も含みます）",
				map[string]string{"code": "ほかの商品コードにしてください"})
			return
		case pqErr.Constraint == "products_ordered_only_active":
			writeError(w, http.StatusConflict, "PRODUCT_ENDED", "販売終了の商品は発注済みにできません", nil)
			return
		}
	}
	writeInternal(w, r, err)
}

// GET /api/products/{id}
func (h *productHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := scanProduct(h.db.QueryRowContext(r.Context(),
		`SELECT `+productColumns+` FROM products WHERE id = $1 AND shop_id = $2`, id, identityFrom(r).ShopID))
	if errors.Is(err, sql.ErrNoRows) {
		writeNotFound(w)
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

var nullJSON = []byte("null")

// PATCH /api/products/{id}：送った項目だけ変える。在庫数・状態はここでは変えない（R3）
// 仕入れ先・仕入れ価格は null を送ると空にできる（「送らない」と「null」を見分けるため、項目ごとに読む）
func (h *productHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var raw map[string]json.RawMessage
	if fields, ok := decodeJSON(w, r, &raw, false); !ok {
		writeValidation(w, fields)
		return
	}
	if len(raw) == 0 {
		writeValidation(w, map[string]string{"body": "変える項目を 1 つ以上送ってください"})
		return
	}

	f := map[string]string{}
	var sets []string
	var args []any
	set := func(column string, v any) {
		args = append(args, v)
		sets = append(sets, column+" = $"+strconv.Itoa(len(args)))
	}
	for key, val := range raw {
		isNull := bytes.Equal(bytes.TrimSpace(val), nullJSON)
		switch key {
		case "code", "name":
			label := map[string]string{"code": "商品コード", "name": "商品名"}[key]
			max := map[string]int{"code": maxCodeLen, "name": maxNameLen}[key]
			var s string
			if isNull || json.Unmarshal(val, &s) != nil {
				f[key] = label + "を入れてください"
				continue
			}
			checkText(f, key, &s, label, max, true)
			set(key, s)
		case "reorder_point":
			var n int
			if isNull || json.Unmarshal(val, &n) != nil {
				f[key] = "発注点は 0 から " + commas(maxQuantity) + " までの整数で入れてください"
				continue
			}
			checkInt(f, key, &n, "発注点", 0, maxQuantity, true)
			set(key, n)
		case "supplier":
			var s *string
			if json.Unmarshal(val, &s) != nil {
				f[key] = "仕入れ先は文字で入れてください"
				continue
			}
			checkText(f, key, s, "仕入れ先", maxSupplierLen, false)
			set(key, emptyToNil(s))
		case "cost_price":
			var n *int
			if json.Unmarshal(val, &n) != nil {
				f[key] = "仕入れ価格は 0 から " + commas(maxPrice) + " までの整数で入れてください"
				continue
			}
			checkInt(f, key, n, "仕入れ価格", 0, maxPrice, false)
			set(key, n)
		case "sale_price": // 売値（税込。2026-11-28 追加）。null で空にできる
			var n *int
			if json.Unmarshal(val, &n) != nil {
				f[key] = "売値は 0 から " + commas(maxPrice) + " までの整数で入れてください"
				continue
			}
			checkInt(f, key, n, "売値", 0, maxPrice, false)
			set(key, n)
		case "usual_order_qty": // いつもの発注数（2026-12-13 追加）。null で空にできる
			var n *int
			if json.Unmarshal(val, &n) != nil {
				f[key] = "いつもの発注数は 1 から " + commas(maxOrderQty) + " までの整数で入れてください"
				continue
			}
			checkInt(f, key, n, "いつもの発注数", 1, maxOrderQty, false)
			set(key, n)
		case "icon": // 商品の絵（2026-12-05 追加）。null・空文字で絵なしにできる
			var s *string
			if json.Unmarshal(val, &s) != nil {
				f[key] = "絵は一覧の中から選んでください"
				continue
			}
			set(key, checkIcon(f, s))
		case "stock":
			f[key] = "在庫数は、入荷・出荷の記録で変えてください"
		case "status":
			f[key] = "販売終了・再開は、専用のボタンで切り替えてください"
		default:
			f[key] = "この項目は変えられません"
		}
	}
	if len(f) > 0 {
		writeValidation(w, f)
		return
	}

	// 列の名前は上の決まった名前だけ（送られた文字を SQL に入れない）
	args = append(args, id, identityFrom(r).ShopID)
	n := len(args)
	h.writeUpdated(w, r, h.db.QueryRowContext(r.Context(),
		`UPDATE products SET `+strings.Join(sets, ", ")+
			` WHERE id = $`+strconv.Itoa(n-1)+` AND shop_id = $`+strconv.Itoa(n)+
			` RETURNING `+productColumns, args...))
}

// PATCH /api/products/{id}/status：販売終了にする・販売を再開する（R5）。販売終了にすると発注済みの印も外す（R9）
func (h *productHandler) setStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Status *string `json:"status"`
	}
	if fields, ok := decodeJSON(w, r, &in, true); !ok {
		writeValidation(w, fields)
		return
	}
	if in.Status == nil || (*in.Status != "active" && *in.Status != "ended") {
		writeValidation(w, map[string]string{"status": "active（販売中）か ended（販売終了）を指定してください"})
		return
	}
	h.writeUpdated(w, r, h.db.QueryRowContext(r.Context(), `
		UPDATE products
		   SET status = $1::varchar,
		       ordered_at = CASE WHEN $1::varchar = 'ended' THEN NULL ELSE ordered_at END,
		       ordered_qty = CASE WHEN $1::varchar = 'ended' THEN NULL ELSE ordered_qty END,
		       order_canceled_at = CASE WHEN $1::varchar = 'ended' THEN NULL ELSE order_canceled_at END
		 WHERE id = $2 AND shop_id = $3
		RETURNING `+productColumns, *in.Status, id, identityFrom(r).ShopID))
}

// PATCH /api/products/{id}/order：発注済みの印を付ける（今の日時）・発注を取り消す（R9）
// 取り消すと、取り消した日時を残す（2026-11-28）。印がないときの取り消しは何も変えない
func (h *productHandler) setOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Ordered *bool `json:"ordered"`
	}
	if fields, ok := decodeJSON(w, r, &in, true); !ok {
		writeValidation(w, fields)
		return
	}
	if in.Ordered == nil {
		writeValidation(w, map[string]string{"ordered": "true（発注済みにする）か false（発注を取り消す）を指定してください"})
		return
	}
	// 販売終了の商品に印を付けると、DB の決まり（products_ordered_only_active）で止まり 409 になる
	// もう発注済みの商品に印を付けようとしたら、何も変えずに 409（発注書で入れた「たのんだ数」が消えないように。2026-12-13）
	// 印を付けても外しても、たのんだ数は空にする（この API は数を持たない）
	if *in.Ordered {
		var already bool
		err := h.db.QueryRowContext(r.Context(),
			`SELECT ordered_at IS NOT NULL FROM products WHERE id = $1 AND shop_id = $2`, id, identityFrom(r).ShopID).Scan(&already)
		if errors.Is(err, sql.ErrNoRows) {
			writeNotFound(w)
			return
		}
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		if already {
			writeAlreadyOrdered(w)
			return
		}
	}
	row := h.db.QueryRowContext(r.Context(), `
		UPDATE products
		   SET ordered_at = CASE WHEN $1 THEN now() ELSE NULL END,
		       ordered_qty = NULL,
		       order_canceled_at = CASE
		         WHEN $1 THEN NULL
		         WHEN ordered_at IS NOT NULL THEN now()
		         ELSE order_canceled_at
		       END
		 WHERE id = $2 AND shop_id = $3 AND NOT ($1 AND ordered_at IS NOT NULL)
		RETURNING `+productColumns, *in.Ordered, id, identityFrom(r).ShopID)
	if *in.Ordered {
		// 確かめてから UPDATE までの間に、ほかの人が発注済みにしたときも 409 にする
		p, err := scanProduct(row)
		if errors.Is(err, sql.ErrNoRows) {
			writeAlreadyOrdered(w)
			return
		}
		if err != nil {
			h.writeUpdatedErr(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, p)
		return
	}
	h.writeUpdated(w, r, row)
}

func writeAlreadyOrdered(w http.ResponseWriter) {
	writeError(w, http.StatusConflict, "ALREADY_ORDERED", "この商品はもう発注済みです。画面を読み込み直してください", nil)
}
