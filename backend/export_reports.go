package main

// 売上（S9）と入出荷の記録（S6）の月ごとの書き出し（2026-12-02 追加）
//   GET /api/exports/sales.csv?month=YYYY-MM      … 売上の画面と同じ計算（querySales）
//   GET /api/exports/movements.csv?month=YYYY-MM  … 記録した日時（日本時間）がその月の記録。古い順

import (
	"net/http"
	"strconv"
	"strings"
)

var salesCSVHeader = []string{"月", "商品コード", "商品名", "販売数", "売上", "原価", "粗利"}

var movementCSVHeader = []string{"記録した日時", "営業日", "種類", "商品コード", "商品名", "数", "記録後の在庫", "訂正", "メモ"}

// 棚卸し（2026-12-03 追加）の「数」はズレ（例 -2）。記録後の在庫は数えた数
var kindCSVLabel = map[string]string{"initial": "登録", "in": "入荷", "out": "出荷", "damage": "破損", "count": "棚卸し"}

// 月を読んで確かめる。だめなら 422 を返して false
func monthParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	month := r.URL.Query().Get("month")
	if !validMonth(month) {
		writeValidation(w, map[string]string{"month": "月は 2026-11 の形で指定してください"})
		return "", false
	}
	return month, true
}

func (h *movementHandler) exportSalesCSV(w http.ResponseWriter, r *http.Request) {
	month, ok := monthParam(w, r)
	if !ok {
		return
	}
	rep, err := querySales(r.Context(), h.db, identityFrom(r).ShopID, month)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	out := make([][]string, 0, len(rep.Items))
	for _, it := range rep.Items {
		out = append(out, []string{
			month, safeText(it.ProductCode), safeText(it.ProductName), strconv.FormatInt(it.Quantity, 10),
			optInt(it.Sales), optInt(it.Cost), optInt(it.GrossProfit),
		})
	}
	writeCSV(w, "売上_"+monthLabel(month)+".csv", salesCSVHeader, out)
}

func (h *movementHandler) exportMovementsCSV(w http.ResponseWriter, r *http.Request) {
	month, ok := monthParam(w, r)
	if !ok {
		return
	}
	// 日本時間の月の 1 日 0:00 以上、次の月の 1 日 0:00 未満
	rows, err := h.db.QueryContext(r.Context(), movementSelect+`
		 WHERE m.shop_id = $1
		   AND (m.created_at AT TIME ZONE 'Asia/Tokyo') >= ($2 || '-01')::timestamp
		   AND (m.created_at AT TIME ZONE 'Asia/Tokyo') <  ($2 || '-01')::timestamp + interval '1 month'
		 ORDER BY m.created_at, m.id`, identityFrom(r).ShopID, month)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer rows.Close()

	out := [][]string{}
	for rows.Next() {
		m, err := scanMovement(rows)
		if err != nil {
			writeInternal(w, r, err)
			return
		}
		out = append(out, movementCSVRow(m))
	}
	if err := rows.Err(); err != nil {
		writeInternal(w, r, err)
		return
	}
	writeCSV(w, "入出荷_"+monthLabel(month)+".csv", movementCSVHeader, out)
}

func movementCSVRow(m movementJSON) []string {
	qty := m.Quantity
	if isOutgoing(m.Kind) {
		qty = -qty
	}
	if m.Kind == "count" && m.CountDiff != nil {
		qty = *m.CountDiff
	}
	business := ""
	if m.BusinessDate != nil {
		business = *m.BusinessDate
	}
	// 画面の印と同じ言葉。当てはまる印を全部「・」でつなぐ（訂正後をもう一度訂正した行は「訂正後・訂正済み」）
	marks := []string{}
	if m.CorrectsID != nil {
		marks = append(marks, "訂正の取り消し")
	}
	if m.ReplacesID != nil {
		marks = append(marks, "訂正後")
	}
	if m.IsCorrected {
		marks = append(marks, "訂正済み")
	}
	mark := strings.Join(marks, "・")
	note := ""
	if m.Note != nil {
		note = *m.Note
	}
	return []string{
		m.CreatedAt.In(jst).Format("2006-01-02 15:04"), business, kindCSVLabel[m.Kind],
		safeText(m.ProductCode), safeText(m.ProductName), strconv.Itoa(qty), strconv.Itoa(m.StockAfter),
		mark, safeText(note),
	}
}
