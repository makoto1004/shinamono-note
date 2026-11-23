package main

// 商品を 1 つ取る・編集・販売終了・発注済みの印のテスト

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func productPath(id int64, suffix string) string {
	return fmt.Sprintf("/api/products/%d%s", id, suffix)
}

func decodeProduct(t *testing.T, body []byte) productJSON {
	t.Helper()
	var p productJSON
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGetProduct(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"CF-001","name":"豆","initial_stock":3,"reorder_point":1}`)
	rec := doRequest(t, http.MethodGet, productPath(p.ID, ""), "")
	if rec.Code != http.StatusOK || decodeProduct(t, rec.Body.Bytes()).Code != "CF-001" {
		t.Fatalf("取れません：%d %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{productPath(p.ID+999, ""), "/api/products/abc", "/api/products/0"} {
		rec := doRequest(t, http.MethodGet, path, "")
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s で 404 になりません：%d", path, rec.Code)
		}
		mustContain(t, rec.Body.String(), `"code":"NOT_FOUND"`)
	}
}

func TestGetProduct_となりのお店の商品は404(t *testing.T) {
	clearProducts(t)
	var other int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, reorder_point) VALUES ($1, 'Z', 'となり', 0) RETURNING id`, otherShopID).Scan(&other)
	for _, c := range []struct{ method, suffix, body string }{
		{http.MethodGet, "", ""},
		{http.MethodPatch, "", `{"name":"乗っ取り"}`},
		{http.MethodPatch, "/status", `{"status":"ended"}`},
		{http.MethodPatch, "/order", `{"ordered":true}`},
	} {
		rec := doRequest(t, c.method, productPath(other, c.suffix), c.body)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s で 404 になりません：%d", c.method, c.suffix, rec.Code)
		}
	}
	var name string
	testDB.QueryRow(`SELECT name FROM products WHERE id = $1`, other).Scan(&name)
	if name != "となり" {
		t.Errorf("となりのお店の商品が変わっています：%s", name)
	}
}

func TestUpdateProduct_送った項目だけ変わる(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"CF-001","name":"豆","initial_stock":3,"reorder_point":1,"supplier":"みどり","cost_price":500}`)

	rec := doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"name":"  新しい豆 ","reorder_point":5}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存できません：%d %s", rec.Code, rec.Body.String())
	}
	u := decodeProduct(t, rec.Body.Bytes())
	if u.Name != "新しい豆" || u.ReorderPoint != 5 || u.Code != "CF-001" || u.Supplier == nil || *u.Supplier != "みどり" || u.Stock != 3 {
		t.Errorf("変わり方が違います：%+v", u)
	}
	if !u.IsLow {
		t.Errorf("在庫 3 ≦ 発注点 5 で残り少ないのはずです")
	}

	// null を送ると空にできる
	rec = doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"supplier":null,"cost_price":null}`)
	u = decodeProduct(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || u.Supplier != nil || u.CostPrice != nil || u.StockValue != nil {
		t.Errorf("空にできません：%d %+v", rec.Code, u)
	}
}

func TestUpdateProduct_エラー(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"A","initial_stock":3,"reorder_point":1}`)
	createProduct(t, `{"code":"B","name":"B","initial_stock":3,"reorder_point":1}`)

	cases := []struct {
		name, body string
		status     int
		code       string
	}{
		{"ほかの商品と同じコード", `{"code":"B"}`, http.StatusConflict, "DUPLICATE_CODE"},
		{"在庫数は変えられない", `{"stock":99}`, http.StatusUnprocessableEntity, "VALIDATION"},
		{"何も送らない", `{}`, http.StatusUnprocessableEntity, "VALIDATION"},
		{"名前を空にする", `{"name":" "}`, http.StatusUnprocessableEntity, "VALIDATION"},
		{"名前に null", `{"name":null}`, http.StatusUnprocessableEntity, "VALIDATION"},
		{"発注点がマイナス", `{"reorder_point":-1}`, http.StatusUnprocessableEntity, "VALIDATION"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := doRequest(t, http.MethodPatch, productPath(a.ID, ""), c.body)
			if rec.Code != c.status {
				t.Fatalf("%d になりません：%d %s", c.status, rec.Code, rec.Body.String())
			}
			mustContain(t, rec.Body.String(), `"code":"`+c.code+`"`)
		})
	}
	var stock int
	testDB.QueryRow(`SELECT stock FROM products WHERE id = $1`, a.ID).Scan(&stock)
	if stock != 3 {
		t.Errorf("在庫数が変わっています：%d", stock)
	}
}

func TestSetStatus_販売終了で発注済みの印も外れる(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"A","initial_stock":0,"reorder_point":1}`)
	doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)

	rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/status"), `{"status":"ended"}`)
	u := decodeProduct(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || u.Status != "ended" || u.OrderedAt != nil || u.IsLow {
		t.Fatalf("販売終了の状態が違います：%d %+v", rec.Code, u)
	}
	rec = doRequest(t, http.MethodPatch, productPath(p.ID, "/status"), `{"status":"active"}`)
	if u := decodeProduct(t, rec.Body.Bytes()); rec.Code != http.StatusOK || u.Status != "active" {
		t.Fatalf("再開できません：%d %+v", rec.Code, u)
	}
	for _, body := range []string{`{"status":"sold"}`, `{}`, `{"status":null}`} {
		rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/status"), body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s で 422 になりません：%d", body, rec.Code)
		}
	}
}

func TestSetOrder_印を付ける外す_販売終了は409(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"A","initial_stock":0,"reorder_point":1}`)

	rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	u := decodeProduct(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || u.OrderedAt == nil || u.OrderState != "waiting" {
		t.Fatalf("印が付きません：%d %+v", rec.Code, u)
	}
	rec = doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":false}`)
	u = decodeProduct(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || u.OrderedAt != nil || u.OrderState != "unordered" {
		t.Fatalf("印が外れません：%d %+v", rec.Code, u)
	}

	doRequest(t, http.MethodPatch, productPath(p.ID, "/status"), `{"status":"ended"}`)
	rec = doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"code":"PRODUCT_ENDED"`)

	for _, body := range []string{`{}`, `{"ordered":"yes"}`, `{"ordered":true,"note":"x"}`} {
		rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s で 422 になりません：%d", body, rec.Code)
		}
	}
}
