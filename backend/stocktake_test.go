package main

// 棚卸し（POST/GET /api/stocktakes。2026-12-03 追加）のテスト

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type stocktakeResult struct {
	ID               int64  `json:"id"`
	BusinessDate     string `json:"business_date"`
	CountedCount     int    `json:"counted_count"`
	DiffCount        int    `json:"diff_count"`
	LossTotal        int64  `json:"loss_total"`
	MissingCostCount int    `json:"missing_cost_count"`
	Lines            []struct {
		ProductID  int64   `json:"product_id"`
		BookStock  int     `json:"book_stock"`
		Counted    int     `json:"counted"`
		Diff       int     `json:"diff"`
		CostPrice  *int    `json:"cost_price"`
		DiffValue  *int64  `json:"diff_value"`
		Note       *string `json:"note"`
		MovementID int64   `json:"movement_id"`
	} `json:"lines"`
}

func postStocktake(t *testing.T, body string) (int, stocktakeResult, string) {
	t.Helper()
	rec := doRequest(t, http.MethodPost, "/api/stocktakes", body)
	var r stocktakeResult
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, r, rec.Body.String()
}

func countRows(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := testDB.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStocktake_ズレのある商品だけ記録(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":24,"reorder_point":1,"cost_price":600}`)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":4,"reorder_point":1}`)
	c := createProduct(t, `{"code":"C","name":"箱","initial_stock":9,"reorder_point":1}`)
	moves := countRows(t, "stock_movements")

	code, r, body := postStocktake(t, fmt.Sprintf(`{"business_date":null,"note":"11月末","items":[
		{"product_id":%d,"book_stock":24,"counted":22,"note":"破損"},
		{"product_id":%d,"book_stock":4,"counted":4,"note":null},
		{"product_id":%d,"book_stock":9,"counted":10,"note":""}]}`, a.ID, b.ID, c.ID))
	if code != http.StatusCreated {
		t.Fatalf("確定できません：%d %s", code, body)
	}
	if stockOf(t, a.ID) != 22 || stockOf(t, b.ID) != 4 || stockOf(t, c.ID) != 10 {
		t.Errorf("在庫：A %d B %d C %d", stockOf(t, a.ID), stockOf(t, b.ID), stockOf(t, c.ID))
	}
	if r.CountedCount != 3 || r.DiffCount != 2 || r.LossTotal != -1200 || r.MissingCostCount != 1 {
		t.Errorf("回のまとめ：%+v", r)
	}
	today := time.Now().In(jst).Format("2006-01-02")
	if r.BusinessDate != today {
		t.Errorf("日付が空なら今日：%q", r.BusinessDate)
	}
	if got := countRows(t, "stock_movements") - moves; got != 2 {
		t.Errorf("履歴に足された行は 2 のはず：%d", got)
	}
	if len(r.Lines) != 2 || r.Lines[0].ProductID != a.ID || r.Lines[1].ProductID != c.ID {
		t.Fatalf("行（商品コード順・ズレのある商品だけ）：%+v", r.Lines)
	}
	la, lc := r.Lines[0], r.Lines[1]
	if la.Diff != -2 || la.DiffValue == nil || *la.DiffValue != -1200 || la.Note == nil || *la.Note != "破損" {
		t.Errorf("A の行：%+v", la)
	}
	if lc.Diff != 1 || lc.CostPrice != nil || lc.DiffValue != nil || lc.Note != nil {
		t.Errorf("C の行（仕入れ価格なし・空のメモ）：%+v", lc)
	}

	// 履歴：種類 count・数は数えた数・count_book と count_diff
	rec := doRequest(t, http.MethodGet, fmt.Sprintf("/api/stock-movements/%d", la.MovementID), "")
	var m map[string]any
	json.Unmarshal(rec.Body.Bytes(), &m)
	if m["kind"] != "count" || m["quantity"] != float64(22) || m["count_book"] != float64(24) || m["count_diff"] != float64(-2) {
		t.Errorf("履歴の行：%v", m)
	}
	// 詳細も同じ
	rec = doRequest(t, http.MethodGet, fmt.Sprintf("/api/stocktakes/%d", r.ID), "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"loss_total":-1200`) {
		t.Errorf("詳細：%d %s", rec.Code, rec.Body.String())
	}
}

func TestStocktake_ズレがある商品の帳簿が変わったら409(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":24,"reorder_point":1}`)
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, a.ID)) // 数えている間に出荷
	moves := countRows(t, "stock_movements")

	code, _, body := postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":24,"counted":22}]}`, a.ID))
	if code != http.StatusConflict || !strings.Contains(body, `"STOCK_CHANGED"`) || !strings.Contains(body, fmt.Sprintf(`"%d":"23"`, a.ID)) {
		t.Fatalf("409 になりません：%d %s", code, body)
	}
	if stockOf(t, a.ID) != 23 || countRows(t, "stock_movements") != moves || countRows(t, "stocktakes") != 0 {
		t.Errorf("何も記録しないはず")
	}
}

func TestStocktake_ズレのない商品は動いても止めない(t *testing.T) {
	clearProducts(t)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":4,"reorder_point":1}`)
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, b.ID))
	code, r, body := postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":4,"counted":4}]}`, b.ID))
	if code != http.StatusCreated {
		t.Fatalf("止めないはず：%d %s", code, body)
	}
	if stockOf(t, b.ID) != 3 || r.CountedCount != 1 || r.DiffCount != 0 || len(r.Lines) != 0 {
		t.Errorf("在庫は 3 のまま・ズレなし：%d %+v", stockOf(t, b.ID), r)
	}
}

func TestStocktake_入力の誤り(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":5,"reorder_point":1}`)
	e := createProduct(t, `{"code":"E","name":"終わった品","initial_stock":5,"reorder_point":1}`)
	doRequest(t, http.MethodPatch, productPath(e.ID, "/status"), `{"status":"ended"}`)
	var other int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, stock, reorder_point) VALUES ($1, 'Z', 'となり', 5, 0) RETURNING id`, otherShopID).Scan(&other)
	future := time.Now().In(jst).AddDate(0, 0, 1).Format("2006-01-02")
	old := time.Now().In(jst).AddDate(0, 0, -32).Format("2006-01-02")
	cases := map[string]string{
		"空":        `{"items":[]}`,
		"販売終了":     fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":4}]}`, e.ID),
		"ほかのお店":    fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":4}]}`, other),
		"同じ商品 2 回": fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":4},{"product_id":%d,"book_stock":5,"counted":3}]}`, a.ID, a.ID),
		"数が負":      fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":-1}]}`, a.ID),
		"数が文字":     fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":"abc"}]}`, a.ID),
		"未来の日付":    fmt.Sprintf(`{"business_date":%q,"items":[{"product_id":%d,"book_stock":5,"counted":4}]}`, future, a.ID),
		"32 日前":    fmt.Sprintf(`{"business_date":%q,"items":[{"product_id":%d,"book_stock":5,"counted":4}]}`, old, a.ID),
		"原因のメモが長い": fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":4,"note":%q}]}`, a.ID, strings.Repeat("あ", 101)),
	}
	for name, body := range cases {
		if code, _, b := postStocktake(t, body); code != http.StatusUnprocessableEntity {
			t.Errorf("%s：422 のはず %d %s", name, code, b)
		}
	}
	if stockOf(t, a.ID) != 5 || countRows(t, "stocktakes") != 0 {
		t.Errorf("何も記録しないはず")
	}
}

func TestStocktake_発注済みの印と売上は変わらない(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":5,"reorder_point":10,"cost_price":100,"sale_price":200}`)
	doRequest(t, http.MethodPatch, productPath(a.ID, "/order"), `{"ordered":true}`)
	month := time.Now().In(jst).Format("2006-01")
	before := getSales(t, month)
	if code, _, body := postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":2}]}`, a.ID)); code != http.StatusCreated {
		t.Fatalf("確定できません：%d %s", code, body)
	}
	var ordered *time.Time
	testDB.QueryRow(`SELECT ordered_at FROM products WHERE id = $1`, a.ID).Scan(&ordered)
	if ordered == nil {
		t.Errorf("発注済みの印が外れました")
	}
	if after := getSales(t, month); len(after.Items) != len(before.Items) || after.Total != before.Total {
		t.Errorf("売上が変わりました：%+v → %+v", before, after)
	}
}

func TestStocktake_一覧と詳細はお店の分だけ(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":5,"reorder_point":1}`)
	postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":4}]}`, a.ID))
	var otherST int64
	testDB.QueryRow(`INSERT INTO stocktakes (shop_id, business_date, counted_count, diff_count, loss_total, missing_cost_count, created_by)
		VALUES ($1, '2026-11-30', 1, 0, 0, 0, $2) RETURNING id`, otherShopID, testUserSub).Scan(&otherST)

	rec := doRequest(t, http.MethodGet, "/api/stocktakes", "")
	var list struct {
		Items []stocktakeResult `json:"items"`
	}
	json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != http.StatusOK || len(list.Items) != 1 || list.Items[0].DiffCount != 1 {
		t.Errorf("一覧：%d %s", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, http.MethodGet, fmt.Sprintf("/api/stocktakes/%d", otherST), ""); rec.Code != http.StatusNotFound {
		t.Errorf("ほかのお店の詳細は 404：%d", rec.Code)
	}
}

func TestCorrect_棚卸しの記録は訂正できない(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":5,"reorder_point":1}`)
	_, r, _ := postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":4}]}`, a.ID))
	rec, _ := postCorrect(t, r.Lines[0].MovementID, `{"cancel_only":true}`)
	if rec.Code == http.StatusCreated || !strings.Contains(rec.Body.String(), "この記録は訂正できません") {
		t.Errorf("訂正できてしまう：%d %s", rec.Code, rec.Body.String())
	}
}

func TestExportMovements_棚卸しの行(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":24,"reorder_point":1}`)
	postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":24,"counted":22}]}`, a.ID))
	month := time.Now().In(jst).Format("2006-01")
	rows := readCSV(t, doRequest(t, http.MethodGet, "/api/exports/movements.csv?month="+month, ""))
	last := rows[len(rows)-1]
	if last[2] != "棚卸し" || last[5] != "-2" || last[6] != "22" || last[7] != "" {
		t.Errorf("棚卸しの行：%q", last)
	}
}
