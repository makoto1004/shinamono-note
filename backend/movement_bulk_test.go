package main

// まとめて出荷（POST /api/stock-movements/bulk、画面 S7）のテスト
// 全部記録するか、1 つも記録しないか

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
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
		fmt.Sprintf(`{"kind":"out","note":" 11/23 販売分 ","lines":[{"product_id":%d,"quantity":3},{"product_id":%d,"quantity":5}]}`, a.ID, b.ID))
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
		fmt.Sprintf(`{"kind":"out","lines":[{"product_id":%d,"quantity":3},{"product_id":%d,"quantity":5}]}`, a.ID, b.ID))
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
		{"行がない", `{"kind":"out","lines":[]}`, http.StatusUnprocessableEntity},
		{"数が 0", fmt.Sprintf(`{"kind":"out","lines":[{"product_id":%d,"quantity":0}]}`, a.ID), http.StatusUnprocessableEntity},
		{"同じ商品が 2 行", fmt.Sprintf(`{"kind":"out","lines":[{"product_id":%d,"quantity":1},{"product_id":%d,"quantity":1}]}`, a.ID, a.ID), http.StatusUnprocessableEntity},
		{"販売終了の商品", fmt.Sprintf(`{"kind":"out","lines":[{"product_id":%d,"quantity":1},{"product_id":%d,"quantity":1}]}`, a.ID, ended.ID), http.StatusConflict},
		{"ない商品", fmt.Sprintf(`{"kind":"out","lines":[{"product_id":%d,"quantity":1}]}`, a.ID+999), http.StatusConflict},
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

// 点検の指摘 3：まとめて出荷の日付（営業日）を記録に残す。未来・31 日より前は受け付けない
func TestBulkOut_営業日(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	jst := time.FixedZone("JST", 9*3600)
	yesterday := time.Now().In(jst).AddDate(0, 0, -1).Format("2006-01-02")
	rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk", fmt.Sprintf(`{"kind":"out","business_date":"%s","lines":[{"product_id":%d,"quantity":2}]}`, yesterday, p.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("記録できません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"business_date":"`+yesterday+`"`)
	for _, d := range []string{time.Now().In(jst).AddDate(0, 0, 1).Format("2006-01-02"), time.Now().In(jst).AddDate(0, 0, -32).Format("2006-01-02"), "2026/11/01"} {
		rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk", fmt.Sprintf(`{"kind":"out","business_date":"%s","lines":[{"product_id":%d,"quantity":1}]}`, d, p.ID))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s が 422 になりません：%d", d, rec.Code)
		}
	}
}
