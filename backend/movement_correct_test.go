package main

// 記録の訂正（POST /api/stock-movements/{id}/correct）と、記録を 1 件取る（GET /api/stock-movements/{id}）のテスト（R7・F10）

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

type correctResult struct {
	Reversal    movementJSON  `json:"reversal"`
	Replacement *movementJSON `json:"replacement"`
}

func postCorrect(t *testing.T, id int64, body string) (*httptest.ResponseRecorder, correctResult) {
	t.Helper()
	rec := doRequest(t, http.MethodPost, fmt.Sprintf("/api/stock-movements/%d/correct", id), body)
	var r correctResult
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
	}
	return rec, r
}

func TestCorrect_数の間違い(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":8}`, p.ID))

	// 8 個のところ 5 個 → 入荷 8（取り消し）＋ 出荷 5（訂正後）。在庫は 10 − 5 = 5
	rec, r := postCorrect(t, out.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":5,"note":"日報の見間違い"}`, p.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("訂正できません：%d %s", rec.Code, rec.Body.String())
	}
	if r.Reversal.Kind != "in" || r.Reversal.Quantity != 8 || r.Reversal.CorrectsID == nil || *r.Reversal.CorrectsID != out.Movement.ID || r.Reversal.StockAfter != 10 {
		t.Errorf("取り消しの記録が違います：%+v", r.Reversal)
	}
	if r.Replacement == nil || r.Replacement.Kind != "out" || r.Replacement.Quantity != 5 || r.Replacement.ReplacesID == nil || *r.Replacement.ReplacesID != out.Movement.ID || r.Replacement.StockAfter != 5 {
		t.Errorf("訂正後の記録が違います：%+v", r.Replacement)
	}
	if r.Replacement != nil {
		mustContain(t, *r.Replacement.Note, "訂正：")
		mustContain(t, *r.Replacement.Note, "日報の見間違い")
	}
	if s := stockOf(t, p.ID); s != 5 {
		t.Errorf("在庫が %d です（5 のはず）", s)
	}

	// 履歴：もとは訂正済み、取り消しと訂正後の印が分かる
	l := listMovements(t, fmt.Sprintf("?product_id=%d", p.ID))
	byID := map[int64]movementJSON{}
	for _, m := range l.Items {
		byID[m.ID] = m
	}
	if !byID[out.Movement.ID].IsCorrected {
		t.Error("もとの記録が訂正済みになっていません")
	}
	if byID[r.Replacement.ID].ReplacesID == nil {
		t.Error("履歴に replaces_id が出ていません")
	}
}

func TestCorrect_商品の間違いと種類の間違い(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":10,"reorder_point":1}`)
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":3}`, a.ID))

	// A に出荷 3 → 本当は B
	rec, r := postCorrect(t, out.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":3}`, b.ID))
	if rec.Code != http.StatusCreated || r.Replacement == nil || r.Replacement.ProductID != b.ID {
		t.Fatalf("商品を直せません：%d %s", rec.Code, rec.Body.String())
	}
	if stockOf(t, a.ID) != 10 || stockOf(t, b.ID) != 7 {
		t.Errorf("在庫が違います：A %d・B %d", stockOf(t, a.ID), stockOf(t, b.ID))
	}

	// 種類の間違い：B に出荷 2 → 本当は入荷 2（在庫 7 → 5 → 取り消し 7 → 入荷 9）
	_, out2 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":2}`, b.ID))
	rec, _ = postCorrect(t, out2.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"in","quantity":2}`, b.ID))
	if rec.Code != http.StatusCreated || stockOf(t, b.ID) != 9 {
		t.Fatalf("種類を直せません：%d %s 在庫 %d", rec.Code, rec.Body.String(), stockOf(t, b.ID))
	}
}

func TestCorrect_取り消すだけと発注済みの印(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":4}`, p.ID))
	doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)

	rec, r := postCorrect(t, out.Movement.ID, `{"cancel_only":true}`)
	if rec.Code != http.StatusCreated || r.Replacement != nil || stockOf(t, p.ID) != 10 {
		t.Fatalf("取り消すだけができません：%d %s", rec.Code, rec.Body.String())
	}
	// 訂正の入荷では、発注済みの印を外さない（R9）
	var ordered bool
	testDB.QueryRow(`SELECT ordered_at IS NOT NULL FROM products WHERE id = $1`, p.ID).Scan(&ordered)
	if !ordered {
		t.Error("訂正の入荷で発注済みの印が外れています")
	}
}

func TestCorrect_できないとき(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	ended := createProduct(t, `{"code":"Z","name":"終わった商品","initial_stock":5,"reorder_point":1}`)
	doRequest(t, http.MethodPatch, productPath(ended.ID, "/status"), `{"status":"ended"}`)

	_, in := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":5}`, p.ID))    // 15
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":12}`, p.ID)) // 3
	_, done := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, p.ID)) // 2
	_, rv := postCorrect(t, done.Movement.ID, `{"cancel_only":true}`)                            // 3
	var initialID int64
	testDB.QueryRow(`SELECT id FROM stock_movements WHERE product_id = $1 AND kind = 'initial'`, p.ID).Scan(&initialID)

	cases := []struct {
		name   string
		id     int64
		body   string
		status int
		code   string
	}{
		{"直す所がない", out.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":12}`, p.ID), 422, "NO_CHANGE"},
		{"入荷を取り消すと在庫がマイナス", in.Movement.ID, `{"cancel_only":true}`, 409, "INSUFFICIENT_STOCK"},
		{"入荷の訂正で最後の在庫がマイナス", in.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"in","quantity":1}`, p.ID), 409, "INSUFFICIENT_STOCK"},
		{"訂正後の出荷で在庫が足りない", out.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":99}`, p.ID), 409, "INSUFFICIENT_STOCK"},
		{"訂正済みの記録", done.Movement.ID, `{"cancel_only":true}`, 409, "NOT_CORRECTABLE"},
		{"取り消しの記録", rv.Reversal.ID, `{"cancel_only":true}`, 409, "NOT_CORRECTABLE"},
		{"登録の記録", initialID, `{"cancel_only":true}`, 409, "NOT_CORRECTABLE"},
		{"販売終了の商品に直す", out.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":1}`, ended.ID), 409, "PRODUCT_ENDED"},
		{"正しい内容が足りない", out.Movement.ID, `{"cancel_only":false,"kind":"out"}`, 422, "VALIDATION"},
		{"数が 0", out.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":0}`, p.ID), 422, "VALIDATION"},
		{"ない記録", out.Movement.ID + 999, `{"cancel_only":true}`, 404, "NOT_FOUND"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := stockOf(t, p.ID)
			rec, _ := postCorrect(t, c.id, c.body)
			if rec.Code != c.status {
				t.Fatalf("%d になりません：%d %s", c.status, rec.Code, rec.Body.String())
			}
			mustContain(t, rec.Body.String(), `"code":"`+c.code+`"`)
			if stockOf(t, p.ID) != before {
				t.Error("エラーなのに在庫が変わりました")
			}
		})
	}
}

func TestCorrect_となりのお店の記録は404(t *testing.T) {
	clearProducts(t)
	var pid, mid int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, stock, reorder_point) VALUES ($1, 'X', 'となり', 5, 1) RETURNING id`, otherShopID).Scan(&pid)
	testDB.QueryRow(`INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by) VALUES ($1, $2, 'out', 1, 5, $3) RETURNING id`, otherShopID, pid, testUserSub).Scan(&mid)
	if rec, _ := postCorrect(t, mid, `{"cancel_only":true}`); rec.Code != http.StatusNotFound {
		t.Fatalf("404 になりません：%d %s", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, http.MethodGet, fmt.Sprintf("/api/stock-movements/%d", mid), ""); rec.Code != http.StatusNotFound {
		t.Fatalf("1 件取るで 404 になりません：%d", rec.Code)
	}
}

func TestGetMovement(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":2}`, p.ID))
	rec := doRequest(t, http.MethodGet, fmt.Sprintf("/api/stock-movements/%d", out.Movement.ID), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("取れません：%d %s", rec.Code, rec.Body.String())
	}
	var m movementJSON
	json.Unmarshal(rec.Body.Bytes(), &m)
	if m.ProductName != "豆" || m.Quantity != 2 || m.ProductStatus != "active" || m.OccurredAt.IsZero() {
		t.Errorf("中身が違います：%+v", m)
	}
}

// 点検の指摘 2：入荷のあと少し売れても、最後の在庫がマイナスにならなければ入荷の数を直せる
func TestCorrect_売れたあとでも入荷の数を直せる(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":0,"reorder_point":1}`)
	_, in := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":12}`, p.ID)) // 12
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":5}`, p.ID))          // 7
	rec, r := postCorrect(t, in.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"in","quantity":10}`, p.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("直せません：%d %s", rec.Code, rec.Body.String())
	}
	if s := stockOf(t, p.ID); s != 5 {
		t.Errorf("在庫が %d（5 のはず）", s)
	}
	// 訂正後を先に足すので、どちらの記録の「記録後の在庫」もマイナスにならない
	if r.Replacement == nil || r.Replacement.StockAfter != 17 || r.Reversal.StockAfter != 5 {
		t.Errorf("記録後の在庫が違います：訂正後 %+v／取り消し %+v", r.Replacement, r.Reversal)
	}
}
