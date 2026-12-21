package main

// 棚卸し（画面 S10・S11。2026-12-03 追加。設計書 docs/superpowers/specs/2026-12-03-stocktake-design.md）
//   POST /api/stocktakes       … 数えた数を確定する（1 つのトランザクション）
//   GET  /api/stocktakes       … 回の一覧（新しい順）
//   GET  /api/stocktakes/{id}  … 回の詳細（ズレのあった商品）
// ズレ ＝ 数えた数 − 見ていた帳簿の数。ズレ 0 の商品は記録しない・帳簿も確かめない。
// ズレのある商品で、見ていた帳簿が今の在庫と違えば（数えている間に動いた）何も記録せず 409

import (
	"database/sql"
	"net/http"
	"sort"
	"strconv"
	"time"
)

type stocktakeItemIn struct {
	ProductID *int64  `json:"product_id"`
	BookStock *int    `json:"book_stock"`
	Counted   *int    `json:"counted"`
	Note      *string `json:"note"`
}

type stocktakeCreate struct {
	BusinessDate *string           `json:"business_date"`
	Note         *string           `json:"note"`
	Items        []stocktakeItemIn `json:"items"`
}

type stocktakeLineJSON struct {
	ProductID   int64   `json:"product_id"`
	ProductCode string  `json:"product_code"`
	ProductName string  `json:"product_name"`
	BookStock   int     `json:"book_stock"`
	Counted     int     `json:"counted"`
	Diff        int     `json:"diff"`
	CostPrice   *int    `json:"cost_price"`
	DiffValue   *int64  `json:"diff_value"`
	Note        *string `json:"note"`
	MovementID  int64   `json:"movement_id"`
}

type stocktakeJSON struct {
	ID               int64               `json:"id"`
	BusinessDate     string              `json:"business_date"`
	CountedCount     int                 `json:"counted_count"`
	DiffCount        int                 `json:"diff_count"`
	LossTotal        int64               `json:"loss_total"`
	MissingCostCount int                 `json:"missing_cost_count"`
	Note             *string             `json:"note"`
	CreatedAt        time.Time           `json:"created_at"`
	Lines            []stocktakeLineJSON `json:"lines,omitempty"`
	// 詳細だけ：AI の答え（2026-12-04）
	Advices         []adviceJSON         `json:"advices,omitempty"`
	PreviousAdvices []previousAdviceJSON `json:"previous_advices,omitempty"`
	AdviceRemaining *adviceRemainingJSON `json:"advice_remaining,omitempty"`
}

func (in *stocktakeCreate) validate() map[string]string {
	f := map[string]string{}
	checkText(f, "note", in.Note, "メモ", maxNoteLen, false)
	in.Note = emptyToNil(in.Note)
	in.BusinessDate = emptyToNil(in.BusinessDate)
	checkBusinessDate(f, "business_date", in.BusinessDate)
	switch {
	case len(in.Items) == 0:
		f["items"] = "数えた数を入れてください"
		return f
	case len(in.Items) > stocktakeMaxItems:
		f["items"] = "一度に記録できるのは " + itoa(stocktakeMaxItems) + " 件までです"
		return f
	}
	seen := map[int64]bool{}
	for i, it := range in.Items {
		key := "items." + strconv.Itoa(i)
		if it.ProductID == nil || *it.ProductID < 1 {
			f[key+".product_id"] = "商品を正しく指定してください"
			continue
		}
		if seen[*it.ProductID] {
			f[key+".product_id"] = "同じ商品が 2 回入っています"
		}
		seen[*it.ProductID] = true
		checkInt(f, key+".book_stock", it.BookStock, "帳簿の数", 0, maxQuantity, true)
		checkInt(f, key+".counted", it.Counted, "数えた数", 0, maxQuantity, true)
		checkText(f, key+".note", it.Note, "原因のメモ", maxCountNoteLen, false)
		in.Items[i].Note = emptyToNil(it.Note)
	}
	return f
}

// POST /api/stocktakes
func (h *movementHandler) createStocktake(w http.ResponseWriter, r *http.Request) {
	var in stocktakeCreate
	if fields, ok := decodeJSON(w, r, &in, false); !ok {
		writeValidation(w, fields)
		return
	}
	if fields := in.validate(); len(fields) > 0 {
		writeValidation(w, fields)
		return
	}
	who := identityFrom(r) // 利用者（お店とだれか）
	if in.BusinessDate == nil {
		today := time.Now().In(jst).Format("2006-01-02")
		in.BusinessDate = &today
	}

	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer tx.Rollback()

	// 商品の行を、番号の小さい順にロックする（まとめて出荷と同じ。待ち合いにならないように）
	order := make([]int, len(in.Items))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return *in.Items[order[a]].ProductID < *in.Items[order[b]].ProductID })

	type locked struct {
		stock  int
		status string
		cost   sql.NullInt64
	}
	stocks := map[int64]locked{}
	for _, i := range order {
		pid := *in.Items[i].ProductID
		var s locked
		err := tx.QueryRowContext(ctx,
			`SELECT stock, status, cost_price FROM products WHERE id = $1 AND shop_id = $2 FOR UPDATE`,
			pid, who.ShopID).Scan(&s.stock, &s.status, &s.cost)
		if err == nil {
			stocks[pid] = s
		} else if !isNoRows(err) {
			writeInternal(w, r, err)
			return
		}
	}

	// 販売終了・見つからない（ほかのお店を含む）は 422。全部確かめてから止める
	bad := map[string]string{}
	for i, it := range in.Items {
		if s, ok := stocks[*it.ProductID]; !ok || s.status != "active" {
			bad["items."+strconv.Itoa(i)+".product_id"] = "この商品は棚卸しできません（販売終了か、見つかりません）"
		}
	}
	if len(bad) > 0 {
		writeValidation(w, bad)
		return
	}
	// ズレのある商品で、帳簿が動いていれば 409（今の在庫を知らせる）
	changed := map[string]string{}
	for _, it := range in.Items {
		s := stocks[*it.ProductID]
		if *it.Counted != *it.BookStock && s.stock != *it.BookStock {
			changed[strconv.FormatInt(*it.ProductID, 10)] = strconv.Itoa(s.stock)
		}
	}
	if len(changed) > 0 {
		writeError(w, http.StatusConflict, "STOCK_CHANGED", "数えている間に在庫が変わった商品があります。どれも記録していません", changed)
		return
	}

	// 回のまとめ
	st := stocktakeJSON{BusinessDate: *in.BusinessDate, CountedCount: len(in.Items), Note: in.Note}
	for _, it := range in.Items {
		if *it.Counted == *it.BookStock {
			continue
		}
		st.DiffCount++
		if c := stocks[*it.ProductID].cost; c.Valid {
			st.LossTotal += int64(*it.Counted-*it.BookStock) * c.Int64
		} else {
			st.MissingCostCount++
		}
	}
	err = tx.QueryRowContext(ctx, `
		INSERT INTO stocktakes (shop_id, business_date, counted_count, diff_count, loss_total, missing_cost_count, note, created_by)
		VALUES ($1, $2::date, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at`,
		who.ShopID, st.BusinessDate, st.CountedCount, st.DiffCount, st.LossTotal, st.MissingCostCount, st.Note, who.Sub).
		Scan(&st.ID, &st.CreatedAt)
	if err != nil {
		writeInternal(w, r, err)
		return
	}

	// ズレのある商品：在庫を数えた数にし、履歴（棚卸し）と商品ごとのズレを足す
	for _, i := range order {
		it := in.Items[i]
		if *it.Counted == *it.BookStock {
			continue
		}
		var mvID int64
		err := tx.QueryRowContext(ctx, `
			INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, business_date, created_by)
			VALUES ($1, $2, 'count', $3, $3, $4, $5::date, $6)
			RETURNING id`,
			who.ShopID, *it.ProductID, *it.Counted, it.Note, st.BusinessDate, who.Sub).Scan(&mvID)
		if err == nil {
			_, err = tx.ExecContext(ctx,
				`UPDATE products SET stock = $1, updated_at = now() WHERE id = $2 AND shop_id = $3`,
				*it.Counted, *it.ProductID, who.ShopID)
		}
		if err == nil {
			var cost, value *int64
			if c := stocks[*it.ProductID].cost; c.Valid {
				v := int64(*it.Counted-*it.BookStock) * c.Int64
				cost, value = &c.Int64, &v
			}
			_, err = tx.ExecContext(ctx, `
				INSERT INTO stocktake_items (stocktake_id, shop_id, product_id, book_stock, counted, diff, cost_price, diff_value, note, movement_id)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
				st.ID, who.ShopID, *it.ProductID, *it.BookStock, *it.Counted, *it.Counted-*it.BookStock, cost, value, it.Note, mvID)
		}
		if err != nil {
			writeInternal(w, r, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeInternal(w, r, err)
		return
	}

	out, err := h.loadStocktake(r, st.ID)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

const stocktakeColumns = `id, business_date::text, counted_count, diff_count, loss_total, missing_cost_count, note, created_at`

func scanStocktake(s scanner) (stocktakeJSON, error) {
	var st stocktakeJSON
	var note sql.NullString
	err := s.Scan(&st.ID, &st.BusinessDate, &st.CountedCount, &st.DiffCount, &st.LossTotal, &st.MissingCostCount, &note, &st.CreatedAt)
	if note.Valid {
		st.Note = &note.String
	}
	return st, err
}

// 回と、ズレのあった商品（商品コード順）を読む。ない・ほかのお店なら sql.ErrNoRows
func (h *movementHandler) loadStocktake(r *http.Request, stID int64) (stocktakeJSON, error) {
	ctx := r.Context()
	shop := identityFrom(r).ShopID
	st, err := scanStocktake(h.db.QueryRowContext(ctx,
		`SELECT `+stocktakeColumns+` FROM stocktakes WHERE id = $1 AND shop_id = $2`, stID, shop))
	if err != nil {
		return st, err
	}
	rows, err := h.db.QueryContext(ctx, `
		SELECT i.product_id, p.code, p.name, i.book_stock, i.counted, i.diff, i.cost_price, i.diff_value, i.note, i.movement_id
		  FROM stocktake_items i
		  JOIN products p ON p.id = i.product_id AND p.shop_id = i.shop_id
		 WHERE i.stocktake_id = $1 AND i.shop_id = $2
		 ORDER BY p.code`, stID, shop)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	st.Lines = []stocktakeLineJSON{}
	for rows.Next() {
		var l stocktakeLineJSON
		var cost, value sql.NullInt64
		var note sql.NullString
		if err := rows.Scan(&l.ProductID, &l.ProductCode, &l.ProductName, &l.BookStock, &l.Counted, &l.Diff, &cost, &value, &note, &l.MovementID); err != nil {
			return st, err
		}
		if cost.Valid {
			c := int(cost.Int64)
			l.CostPrice = &c
		}
		if value.Valid {
			l.DiffValue = &value.Int64
		}
		if note.Valid {
			l.Note = &note.String
		}
		st.Lines = append(st.Lines, l)
	}
	return st, rows.Err()
}

// GET /api/stocktakes
func (h *movementHandler) listStocktakes(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(),
		`SELECT `+stocktakeColumns+` FROM stocktakes WHERE shop_id = $1 ORDER BY created_at DESC, id DESC`,
		identityFrom(r).ShopID)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer rows.Close()
	list := []stocktakeJSON{}
	for rows.Next() {
		st, err := scanStocktake(rows)
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		list = append(list, st)
	}
	if err := rows.Err(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

// GET /api/stocktakes/{id}
func (h *movementHandler) getStocktake(w http.ResponseWriter, r *http.Request) {
	stID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || stID < 1 {
		writeStocktakeNotFound(w)
		return
	}
	st, err := h.loadStocktake(r, stID)
	if isNoRows(err) {
		writeStocktakeNotFound(w)
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	advices, prev, remaining, err := h.loadAdvices(r.Context(), identityFrom(r).ShopID, st)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	st.Advices, st.PreviousAdvices, st.AdviceRemaining = advices, prev, &remaining
	writeJSON(w, http.StatusOK, st)
}

func writeStocktakeNotFound(w http.ResponseWriter) {
	writeError(w, http.StatusNotFound, "NOT_FOUND", "棚卸しの記録が見つかりません", nil)
}
