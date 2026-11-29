package main

// 売上・粗利（GET /api/reports/sales、R11・F9）と、発注の取り消し・売値（2026-11-28 追加）のテスト

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

type salesItem struct {
	ProductID   int64  `json:"product_id"`
	ProductCode string `json:"product_code"`
	Quantity    int    `json:"quantity"`
	Sales       *int64 `json:"sales"`
	Cost        *int64 `json:"cost"`
	GrossProfit *int64 `json:"gross_profit"`
}

type salesReport struct {
	Month string      `json:"month"`
	Items []salesItem `json:"items"`
	Total struct {
		Sales       int64 `json:"sales"`
		Cost        int64 `json:"cost"`
		GrossProfit int64 `json:"gross_profit"`
	} `json:"total"`
	MissingSalePrice int `json:"missing_sale_price_count"`
	MissingCostPrice int `json:"missing_cost_price_count"`
}

func getSales(t *testing.T, month string) salesReport {
	t.Helper()
	rec := doRequest(t, http.MethodGet, "/api/reports/sales?month="+month, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("売上を取れません：%d %s", rec.Code, rec.Body.String())
	}
	var r salesReport
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// 記録の起きた時刻を、日本時間の決まった日時にずらす（テストのためだけ。トリガーを一時的に止める）
func setOccurred(t *testing.T, id int64, jst string) {
	t.Helper()
	tx, _ := testDB.Begin()
	defer tx.Rollback()
	tx.Exec(`ALTER TABLE stock_movements DISABLE TRIGGER stock_movements_no_update_delete`)
	if _, err := tx.Exec(`UPDATE stock_movements SET occurred_at = ($1::timestamp AT TIME ZONE 'Asia/Tokyo') WHERE id = $2`, jst, id); err != nil {
		t.Fatal(err)
	}
	tx.Exec(`ALTER TABLE stock_movements ENABLE TRIGGER stock_movements_no_update_delete`)
	tx.Commit()
}

func i64(p *int64) string {
	if p == nil {
		return "null"
	}
	return fmt.Sprint(*p)
}

func TestSales_月ごとの売上と粗利(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":50,"reorder_point":1,"cost_price":600,"sale_price":1200}`)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":50,"reorder_point":1,"cost_price":300}`)  // 売値なし
	c := createProduct(t, `{"code":"C","name":"菓子","initial_stock":50,"reorder_point":1,"sale_price":500}`) // 仕入れ価格なし

	_, m1 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":6}`, a.ID))
	_, m2 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":4}`, b.ID))
	_, m3 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":2}`, c.ID))
	_, m4 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":9}`, a.ID)) // 入荷は数えない
	_, old := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":3}`, a.ID))
	for _, id := range []int64{m1.Movement.ID, m2.Movement.ID, m3.Movement.ID, m4.Movement.ID} {
		setOccurred(t, id, "2026-11-10 12:00")
	}
	// 10/31 23:30（日本時間）の出荷は 10 月。11/28 に訂正して 1 個にしても、10 月で数える
	setOccurred(t, old.Movement.ID, "2026-10-31 23:30")
	postCorrect(t, old.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":1}`, a.ID))

	nov := getSales(t, "2026-11")
	if len(nov.Items) != 3 {
		t.Fatalf("11 月の商品の数が違います：%+v", nov.Items)
	}
	first := nov.Items[0]
	if first.ProductCode != "A" || first.Quantity != 6 || i64(first.Sales) != "7200" || i64(first.Cost) != "3600" || i64(first.GrossProfit) != "3600" {
		t.Errorf("A が違います：%+v", first)
	}
	for _, it := range nov.Items[1:] {
		switch it.ProductCode {
		case "B":
			if it.Sales != nil || i64(it.Cost) != "1200" || it.GrossProfit != nil {
				t.Errorf("売値のない B が違います：%+v", it)
			}
		case "C":
			if i64(it.Sales) != "1000" || it.Cost != nil || it.GrossProfit != nil {
				t.Errorf("仕入れ価格のない C が違います：%+v", it)
			}
		}
	}
	// 合計は、売値と仕入れ価格の両方がある商品（A）だけでそろえる（売上 − 原価 ＝ 粗利 になるように。点検の指摘 4）
	if nov.Total.Sales != 7200 || nov.Total.Cost != 3600 || nov.Total.GrossProfit != 3600 {
		t.Errorf("合計が違います：%+v", nov.Total)
	}
	if nov.MissingSalePrice != 1 || nov.MissingCostPrice != 1 {
		t.Errorf("未入力の数が違います：%d %d", nov.MissingSalePrice, nov.MissingCostPrice)
	}
	if nov.Items[len(nov.Items)-1].ProductCode != "B" {
		t.Error("売上のない商品が最後になっていません")
	}

	oct := getSales(t, "2026-10")
	if len(oct.Items) != 1 || oct.Items[0].Quantity != 1 || oct.Total.Sales != 1200 {
		t.Errorf("10 月（訂正で 3 → 1）が違います：%+v %+v", oct.Items, oct.Total)
	}
	if dec := getSales(t, "2026-12"); len(dec.Items) != 0 || dec.Total.Sales != 0 {
		t.Errorf("出荷のない月が空になりません：%+v", dec)
	}
}

func TestSales_となりのお店と月の指定(t *testing.T) {
	clearProducts(t)
	var pid, mid int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, stock, reorder_point, sale_price) VALUES ($1, 'X', 'となり', 5, 1, 100) RETURNING id`, otherShopID).Scan(&pid)
	testDB.QueryRow(`INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by) VALUES ($1, $2, 'out', 1, 4, $3) RETURNING id`, otherShopID, pid, testUserSub).Scan(&mid)
	now := time.Now().In(time.FixedZone("JST", 9*3600)).Format("2006-01")
	if r := getSales(t, now); len(r.Items) != 0 {
		t.Errorf("となりのお店の出荷が出ています：%+v", r.Items)
	}
	for _, q := range []string{"", "?month=2026-13", "?month=2026-1", "?month=abc", "?month=0000-01", "?month=1999-12"} {
		if rec := doRequest(t, http.MethodGet, "/api/reports/sales"+q, ""); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q が 422 になりません：%d", q, rec.Code)
		}
	}
}

func TestSetOrder_発注を取り消すと日時が残る(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":1,"reorder_point":5}`)

	// 印がないときの取り消しは何も変えない
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":false}`)
	var u productJSON
	json.Unmarshal(rec.Body.Bytes(), &u)
	if rec.Code != http.StatusOK || u.OrderCanceledAt != nil {
		t.Fatalf("印がないのに取り消しの日時が入りました：%d %s", rec.Code, rec.Body.String())
	}

	doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	rec = doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":false}`)
	json.Unmarshal(rec.Body.Bytes(), &u)
	if u.OrderedAt != nil || u.OrderCanceledAt == nil || u.OrderState != "unordered" {
		t.Fatalf("取り消しが違います：%s", rec.Body.String())
	}

	// もう一度発注すると、取り消しの日時は空に戻る
	rec = doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	u = productJSON{}
	json.Unmarshal(rec.Body.Bytes(), &u)
	if u.OrderedAt == nil || u.OrderCanceledAt != nil {
		t.Fatalf("発注し直しで取り消しの日時が残っています：%s", rec.Body.String())
	}

	// 入荷で印が外れるときは、取り消しの日時を入れない
	_, r := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":3}`, p.ID))
	if r.Product.OrderedAt != nil || r.Product.OrderCanceledAt != nil {
		t.Errorf("入荷のあとが違います：%+v", r.Product)
	}

	// 取り消したあと販売終了にすると、取り消しの日時も空になる
	doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":false}`)
	rec = doRequest(t, http.MethodPatch, productPath(p.ID, "/status"), `{"status":"ended"}`)
	u = productJSON{}
	json.Unmarshal(rec.Body.Bytes(), &u)
	if rec.Code != http.StatusOK || u.OrderCanceledAt != nil {
		t.Errorf("販売終了で取り消しの日時が残っています：%d %s", rec.Code, rec.Body.String())
	}
}

func TestSalePrice_登録と編集(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":1,"reorder_point":5,"sale_price":1404}`)
	if p.SalePrice == nil || *p.SalePrice != 1404 {
		t.Fatalf("売値が入っていません：%+v", p)
	}
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"sale_price":null}`)
	var u productJSON
	json.Unmarshal(rec.Body.Bytes(), &u)
	if rec.Code != http.StatusOK || u.SalePrice != nil {
		t.Fatalf("売値を空にできません：%d %s", rec.Code, rec.Body.String())
	}
	for _, body := range []string{`{"sale_price":-1}`, `{"sale_price":10000000}`, `{"sale_price":"千円"}`} {
		if rec := doRequest(t, http.MethodPatch, productPath(p.ID, ""), body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s が 422 になりません：%d", body, rec.Code)
		}
	}
	if rec := doRequest(t, http.MethodPost, "/api/products", `{"code":"B","name":"茶","initial_stock":1,"reorder_point":1,"sale_price":-5}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("登録で売値 -5 が 422 になりません：%d", rec.Code)
	}
}

// 点検の指摘 1：訂正後の記録をもう一度訂正しても、いちばん最初の記録の月で数える
func TestSales_2回訂正しても最初の月で数える(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":50,"reorder_point":1,"cost_price":600,"sale_price":1200}`)
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":5}`, a.ID))
	setOccurred(t, out.Movement.ID, "2026-10-31 20:00")
	_, r1 := postCorrect(t, out.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":3}`, a.ID))
	setOccurred(t, r1.Reversal.ID, "2026-11-02 10:00")
	setOccurred(t, r1.Replacement.ID, "2026-11-02 10:00")
	_, r2 := postCorrect(t, r1.Replacement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":2}`, a.ID))
	setOccurred(t, r2.Reversal.ID, "2026-11-03 10:00")
	setOccurred(t, r2.Replacement.ID, "2026-11-03 10:00")

	if oct := getSales(t, "2026-10"); len(oct.Items) != 1 || oct.Items[0].Quantity != 2 {
		t.Fatalf("10 月は 2 個のはず：%+v", oct.Items)
	}
	if nov := getSales(t, "2026-11"); len(nov.Items) != 0 {
		t.Fatalf("11 月には出ないはず：%+v", nov.Items)
	}
	// 訂正後の記録を「取り消すだけ」にすると、10 月は 0 個（行が出ない）
	_, r3 := postCorrect(t, r2.Replacement.ID, `{"cancel_only":true}`)
	setOccurred(t, r3.Reversal.ID, "2026-11-04 10:00")
	if oct := getSales(t, "2026-10"); len(oct.Items) != 0 {
		t.Fatalf("取り消したので 10 月は出ないはず：%+v", oct.Items)
	}
	if nov := getSales(t, "2026-11"); len(nov.Items) != 0 {
		t.Fatalf("11 月には出ないはず：%+v", nov.Items)
	}
}

// 点検の指摘 3：まとめて出荷で選んだ日（営業日）の月で数える
func TestSales_まとめて出荷は営業日の月で数える(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":50,"reorder_point":1,"cost_price":600,"sale_price":1200}`)
	var id int64
	// 10/31 の売上を、11/1 の朝に記録した（起きた時刻は 11/1、営業日は 10/31）
	testDB.QueryRow(`INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, business_date, created_by, occurred_at)
		VALUES ($1, $2, 'out', 4, 46, '2026-10-31', $3, '2026-11-01 08:00+09') RETURNING id`, testShopID, a.ID, testUserSub).Scan(&id)
	if oct := getSales(t, "2026-10"); len(oct.Items) != 1 || oct.Items[0].Quantity != 4 {
		t.Fatalf("10 月に 4 個のはず：%+v", oct.Items)
	}
	// 営業日のある記録を訂正しても、営業日の月で数える
	_, r := postCorrect(t, id, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":3}`, a.ID))
	if r.Replacement == nil {
		t.Fatal("訂正できません")
	}
	if oct := getSales(t, "2026-10"); len(oct.Items) != 1 || oct.Items[0].Quantity != 3 {
		t.Fatalf("訂正後も 10 月に 3 個のはず：%+v", oct.Items)
	}
}
