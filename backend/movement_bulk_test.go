package main

// まとめて出荷（POST /api/stock-movements/bulk、画面 S7）のテスト
// 全部記録するか、1 つも記録しないか

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func stockOf(t *testing.T, id int64) int {
	t.Helper()
	var s int
	if err := testDB.QueryRow(`SELECT stock FROM products WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func movementCount(t *testing.T) int {
	t.Helper()
	var n int
	testDB.QueryRow(`SELECT count(*) FROM stock_movements`).Scan(&n)
	return n
}

func TestBulkOut_全部を記録する(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":5,"reorder_point":1}`)
	rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk",
		fmt.Sprintf(`{"note":" 11/23 販売分 ","lines":[{"product_id":%d,"quantity":3},{"product_id":%d,"quantity":5}]}`, a.ID, b.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("記録できません：%d %s", rec.Code, rec.Body.String())
	}
	var r struct {
		Count     int            `json:"count"`
		Movements []movementJSON `json:"movements"`
	}
	json.Unmarshal(rec.Body.Bytes(), &r)
	if r.Count != 2 || len(r.Movements) != 2 || r.Movements[0].Note == nil || *r.Movements[0].Note != "11/23 販売分" {
		t.Errorf("返事が違います：%s", rec.Body.String())
	}
	if stockOf(t, a.ID) != 7 || stockOf(t, b.ID) != 0 {
		t.Errorf("在庫が違います：%d %d", stockOf(t, a.ID), stockOf(t, b.ID))
	}
}

func TestBulkOut_1行でも足りなければ何も記録しない(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":2,"reorder_point":1}`)
	before := movementCount(t)
	rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk",
		fmt.Sprintf(`{"lines":[{"product_id":%d,"quantity":3},{"product_id":%d,"quantity":5}]}`, a.ID, b.ID))
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	var e errorJSON
	json.Unmarshal(rec.Body.Bytes(), &e)
	if e.Error.Code != "INSUFFICIENT_STOCK" || e.Error.Fields[fmt.Sprint(b.ID)] == "" || e.Error.Fields[fmt.Sprint(a.ID)] != "" {
		t.Errorf("足りない行だけに理由が付いていません：%s", rec.Body.String())
	}
	if stockOf(t, a.ID) != 10 || stockOf(t, b.ID) != 2 || movementCount(t) != before {
		t.Errorf("一部が記録されています")
	}
}

func TestBulkOut_入力のエラー(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	ended := createProduct(t, `{"code":"E","name":"終わった豆","initial_stock":10,"reorder_point":1}`)
	doRequest(t, http.MethodPatch, productPath(ended.ID, "/status"), `{"status":"ended"}`)

	cases := []struct {
		name, body string
		status     int
	}{
		{"行がない", `{"lines":[]}`, http.StatusUnprocessableEntity},
		{"数が 0", fmt.Sprintf(`{"lines":[{"product_id":%d,"quantity":0}]}`, a.ID), http.StatusUnprocessableEntity},
		{"同じ商品が 2 行", fmt.Sprintf(`{"lines":[{"product_id":%d,"quantity":1},{"product_id":%d,"quantity":1}]}`, a.ID, a.ID), http.StatusUnprocessableEntity},
		{"販売終了の商品", fmt.Sprintf(`{"lines":[{"product_id":%d,"quantity":1},{"product_id":%d,"quantity":1}]}`, a.ID, ended.ID), http.StatusConflict},
		{"ない商品", fmt.Sprintf(`{"lines":[{"product_id":%d,"quantity":1}]}`, a.ID+999), http.StatusConflict},
	}
	before := movementCount(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk", c.body)
			if rec.Code != c.status {
				t.Fatalf("%d になりません：%d %s", c.status, rec.Code, rec.Body.String())
			}
		})
	}
	if movementCount(t) != before || stockOf(t, a.ID) != 10 {
		t.Errorf("エラーなのに記録されています")
	}
}
