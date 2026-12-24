package main

// 商品の API：一覧（GET /api/products）と登録（POST /api/products）
// 入力のルールは docs/business-rules.md 3 章、返す形は docs/openapi.yaml の Product・ProductSummary

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

type productHandler struct {
	db *sql.DB
}

type productJSON struct {
	ID           int64      `json:"id"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	Stock        int        `json:"stock"`
	ReorderPoint int        `json:"reorder_point"`
	Supplier     *string    `json:"supplier"`
	CostPrice    *int       `json:"cost_price"`
	SalePrice    *int       `json:"sale_price"`
	Icon         *string    `json:"icon"` // 商品の絵（2026-12-05 追加）。null は絵なし
	StockValue   *int64     `json:"stock_value"`
	Status       string     `json:"status"`
	IsLow        bool       `json:"is_low"`
	OrderedAt    *time.Time `json:"ordered_at"`
	// 発注を取り消した日時（R9。2026-11-28 追加）
	OrderCanceledAt *time.Time `json:"order_canceled_at"`
	// いつもの発注数・たのんだ数（2026-12-13 追加。発注書）。null は未登録・数の記録なし
	UsualOrderQty *int      `json:"usual_order_qty"`
	OrderedQty    *int      `json:"ordered_qty"`
	OrderState    string    `json:"order_state"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type productSummary struct {
	LowCount          int   `json:"low_count"`
	UnorderedCount    int   `json:"unordered_count"`
	WaitingCount      int   `json:"waiting_count"`
	ActiveCount       int   `json:"active_count"`
	StockValueTotal   int64 `json:"stock_value_total"`
	MissingPriceCount int   `json:"missing_price_count"`
}

type productList struct {
	Items   []productJSON  `json:"items"`
	Summary productSummary `json:"summary"`
}

// 商品の 1 行を読む SELECT の列（is_low・order_state・stock_value は DB で計算する）
// R4：販売中で 在庫 ≦ 発注点 なら残り少ない。R9：発注済みの印があれば入荷待ち
const productColumns = `
	id, code, name, stock, reorder_point, supplier, cost_price, sale_price, icon,
	cost_price::bigint * stock AS stock_value,
	status,
	(status = 'active' AND stock <= reorder_point) AS is_low,
	ordered_at, order_canceled_at, usual_order_qty, ordered_qty,
	CASE
		WHEN ordered_at IS NOT NULL THEN 'waiting'
		WHEN status = 'active' AND stock <= reorder_point THEN 'unordered'
		ELSE 'none'
	END AS order_state,
	created_at, updated_at`

type scanner interface{ Scan(dest ...any) error }

func scanProduct(s scanner) (productJSON, error) {
	var p productJSON
	var supplier, icon sql.NullString
	var cost, sale sql.NullInt64
	var value sql.NullInt64
	var ordered, canceled sql.NullTime
	var usualQty, orderedQty sql.NullInt64
	err := s.Scan(&p.ID, &p.Code, &p.Name, &p.Stock, &p.ReorderPoint, &supplier, &cost, &sale, &icon,
		&value, &p.Status, &p.IsLow, &ordered, &canceled, &usualQty, &orderedQty, &p.OrderState, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return p, err
	}
	if supplier.Valid {
		p.Supplier = &supplier.String
	}
	if icon.Valid {
		p.Icon = &icon.String
	}
	if cost.Valid {
		c := int(cost.Int64)
		p.CostPrice = &c
	}
	if sale.Valid {
		s := int(sale.Int64)
		p.SalePrice = &s
	}
	if canceled.Valid {
		p.OrderCanceledAt = &canceled.Time
	}
	if value.Valid {
		p.StockValue = &value.Int64
	}
	if ordered.Valid {
		p.OrderedAt = &ordered.Time
	}
	if usualQty.Valid {
		n := int(usualQty.Int64)
		p.UsualOrderQty = &n
	}
	if orderedQty.Valid {
		n := int(orderedQty.Int64)
		p.OrderedQty = &n
	}
	return p, nil
}

// GET /api/products?q=&low_only=&include_ended=
func (h *productHandler) list(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	fields := map[string]string{}
	q := strings.TrimSpace(query.Get("q"))
	if utf8.RuneCountInString(q) > maxSearchLen {
		fields["q"] = "検索の言葉は " + itoa(maxSearchLen) + " 文字までにしてください"
	}
	lowOnly, ok := parseBool(query.Get("low_only"))
	if !ok {
		fields["low_only"] = "true か false で指定してください"
	}
	includeEnded, ok := parseBool(query.Get("include_ended"))
	if !ok {
		fields["include_ended"] = "true か false で指定してください"
	}
	if len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	// 検索の言葉の % と _ は「なんでも」の意味にせず、その文字として探す
	pattern := "%" + escapeLike(q) + "%"
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT `+productColumns+`
		  FROM products
		 WHERE shop_id = $1
		   AND ($2 OR status = 'active')
		   AND (NOT $3 OR (status = 'active' AND stock <= reorder_point))
		   AND ($4 = '' OR name ILIKE $5 ESCAPE '\' OR code ILIKE $5 ESCAPE '\')
		 ORDER BY
		   CASE
		     WHEN ordered_at IS NULL AND status = 'active' AND stock <= reorder_point THEN 0
		     WHEN ordered_at IS NOT NULL THEN 1
		     ELSE 2
		   END,
		   code`,
		identityFrom(r).ShopID, includeEnded, lowOnly, q, pattern)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer rows.Close()

	list := productList{Items: []productJSON{}}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		list.Items = append(list.Items, p)
	}
	if err := rows.Err(); err != nil {
		writeInternal(w, r, err)
		return
	}

	// 上のまとめは、絞り込みに関係なく、お店の販売中の商品全部で数える
	err = h.db.QueryRowContext(r.Context(), `
		SELECT
		  count(*) FILTER (WHERE stock <= reorder_point),
		  count(*) FILTER (WHERE stock <= reorder_point AND ordered_at IS NULL),
		  count(*) FILTER (WHERE ordered_at IS NOT NULL),
		  count(*),
		  COALESCE(sum(cost_price::bigint * stock), 0),
		  count(*) FILTER (WHERE cost_price IS NULL)
		  FROM products
		 WHERE shop_id = $1 AND status = 'active'`, identityFrom(r).ShopID).Scan(
		&list.Summary.LowCount, &list.Summary.UnorderedCount, &list.Summary.WaitingCount,
		&list.Summary.ActiveCount, &list.Summary.StockValueTotal, &list.Summary.MissingPriceCount)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func parseBool(s string) (bool, bool) {
	switch s {
	case "", "false":
		return false, true
	case "true":
		return true, true
	}
	return false, false
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// 登録で受け取る内容。送られなかった項目を見分けるため、ポインタにする
type productCreate struct {
	Code          *string `json:"code"`
	Name          *string `json:"name"`
	InitialStock  *int    `json:"initial_stock"`
	ReorderPoint  *int    `json:"reorder_point"`
	Supplier      *string `json:"supplier"`
	CostPrice     *int    `json:"cost_price"`
	SalePrice     *int    `json:"sale_price"`
	Icon          *string `json:"icon"`
	UsualOrderQty *int    `json:"usual_order_qty"` // いつもの発注数（任意。2026-12-13）
}

// 文字の項目を確かめる。前後の空白を取り、空・長すぎるときは f に理由を入れる
func checkText(f map[string]string, key string, v *string, label string, max int, required bool) {
	if v != nil {
		*v = strings.TrimSpace(*v)
	}
	switch {
	case v == nil || *v == "":
		if required {
			f[key] = label + "を入れてください"
		}
	case utf8.RuneCountInString(*v) > max:
		f[key] = label + "は " + itoa(max) + " 文字までにしてください"
	}
}

// 数の項目を確かめる（min〜max の整数）
func checkInt(f map[string]string, key string, v *int, label string, min, max int, required bool) {
	switch {
	case v == nil:
		if required {
			f[key] = label + "を入れてください"
		}
	case *v < min || *v > max:
		f[key] = label + "は " + commas(min) + " から " + commas(max) + " までの整数で入れてください"
	}
}

// 空白だけの文字は「なし」（nil）にする
func emptyToNil(v *string) *string {
	if v != nil && *v == "" {
		return nil
	}
	return v
}

// 入力を確かめ、前後の空白を取る。だめな項目には理由を入れて返す
func (in *productCreate) validate() map[string]string {
	f := map[string]string{}
	checkText(f, "code", in.Code, "商品コード", maxCodeLen, true)
	checkText(f, "name", in.Name, "商品名", maxNameLen, true)
	checkInt(f, "initial_stock", in.InitialStock, "最初の在庫数", 0, maxQuantity, true)
	checkInt(f, "reorder_point", in.ReorderPoint, "発注点", 0, maxQuantity, true)
	checkText(f, "supplier", in.Supplier, "仕入れ先", maxSupplierLen, false)
	checkInt(f, "cost_price", in.CostPrice, "仕入れ価格", 0, maxPrice, false)
	checkInt(f, "sale_price", in.SalePrice, "売値", 0, maxPrice, false)
	checkInt(f, "usual_order_qty", in.UsualOrderQty, "いつもの発注数", 1, maxOrderQty, false)
	in.Supplier = emptyToNil(in.Supplier)
	in.Icon = checkIcon(f, in.Icon)
	return f
}

// POST /api/products
func (h *productHandler) create(w http.ResponseWriter, r *http.Request) {
	var in productCreate
	if !readJSON(w, r, &in, false) {
		return
	}
	if fields := in.validate(); len(fields) > 0 {
		writeValidation(w, fields)
		return
	}

	// 商品と「登録」の記録は 1 つのトランザクションで入れる（どちらかが失敗したら両方を戻す）
	tx, err := h.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer tx.Rollback()

	p, err := scanProduct(tx.QueryRowContext(r.Context(), `
		INSERT INTO products (shop_id, code, name, stock, reorder_point, supplier, cost_price, sale_price, icon, usual_order_qty)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+productColumns,
		identityFrom(r).ShopID, *in.Code, *in.Name, *in.InitialStock, *in.ReorderPoint, in.Supplier, in.CostPrice, in.SalePrice, in.Icon, in.UsualOrderQty))
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" && pqErr.Constraint == "products_shop_code_key" {
			writeError(w, http.StatusConflict, "DUPLICATE_CODE", "この商品コードはすでに使われています（販売終了の商品も含みます）",
				map[string]string{"code": "ほかの商品コードにしてください"})
			return
		}
		writeInternal(w, r, err)
		return
	}

	_, err = tx.ExecContext(r.Context(), `
		INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, created_by)
		VALUES ($1, $2, 'initial', $3, $3, '登録時の在庫', $4)`,
		identityFrom(r).ShopID, p.ID, p.Stock, identityFrom(r).Sub)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// 送られた JSON を読む（中身は maxBodyBytes まで）。読めないときは返事を書いて false を返す
// strict が true なら、決まっていない項目が送られたらエラーにする
func readJSON(w http.ResponseWriter, r *http.Request, v any, strict bool) bool {
	return readJSONLimit(w, r, v, strict, maxBodyBytes)
}

// 中身の大きさの上限を決めて読む（棚卸しは件数が多いので大きくする。2026-12-24）
// 上限を超えたら 413 と分けて送る案内、形がちがえば 422 と項目ごとの理由を返す
func readJSONLimit(w http.ResponseWriter, r *http.Request, v any, strict bool, limit int64) bool {
	fields, tooLarge := decodeJSON(w, r, v, strict, limit)
	if tooLarge {
		writeError(w, http.StatusRequestEntityTooLarge, "TOO_LARGE", "送る内容が大きすぎます。商品を分けて、何回かに分けて記録してください", nil)
		return false
	}
	if fields != nil {
		writeValidation(w, fields)
		return false
	}
	return true
}

// 読めたら (nil, false)。上限を超えたら (nil, true)。形がちがえば項目ごとの理由を返す
func decodeJSON(w http.ResponseWriter, r *http.Request, v any, strict bool, limit int64) (map[string]string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	if strict {
		dec.DisallowUnknownFields()
	}
	err := dec.Decode(v)
	if err == nil {
		return nil, false
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, true
	}
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) && typeErr.Field != "" {
		return map[string]string{typeErr.Field: "形が正しくありません（数は整数で入れてください）"}, false
	}
	// 決まっていない項目（例：json: unknown field "note"）
	if name, found := strings.CutPrefix(err.Error(), "json: unknown field "); found {
		return map[string]string{strings.Trim(name, `"`): "この項目は送れません"}, false
	}
	return map[string]string{"body": "送られた内容を読めませんでした"}, false
}
