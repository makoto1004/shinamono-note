package main

// 講師の指摘（3 回目・2026-12-07）：破損・入出荷の日付・記録の値段・まとめて入出荷のテスト

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func jstDay(offset int) string {
	return time.Now().In(time.FixedZone("JST", 9*3600)).AddDate(0, 0, offset).Format("2006-01-02")
}

func TestCreateDamage(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1,"cost_price":600,"sale_price":1000}`)
	rec, r := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"damage","quantity":2,"note":"落とした"}`, p.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("破損を記録できません：%d %s", rec.Code, rec.Body.String())
	}
	m := r.Movement
	if m.Kind != "damage" || m.StockAfter != 8 || stockOf(t, p.ID) != 8 {
		t.Errorf("破損で在庫が減っていません：%s", rec.Body.String())
	}
	if m.SalePrice == nil || *m.SalePrice != 1000 || m.CostPrice == nil || *m.CostPrice != 600 {
		t.Errorf("記録に商品の値段が写っていません：%s", rec.Body.String())
	}
}

func TestCreateDamageOverStock(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":1}`)
	rec, _ := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"damage","quantity":3}`, p.ID))
	if rec.Code != http.StatusConflict {
		t.Fatalf("在庫より多い破損が 409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	if stockOf(t, p.ID) != 2 {
		t.Errorf("在庫が変わっています")
	}
}

func TestCreateWithBusinessDate(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	day := jstDay(-3)
	rec, r := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":2,"business_date":"%s"}`, p.ID, day))
	if rec.Code != http.StatusCreated {
		t.Fatalf("日付つきで記録できません：%d %s", rec.Code, rec.Body.String())
	}
	if r.Movement.BusinessDate == nil || *r.Movement.BusinessDate != day {
		t.Errorf("日付が残っていません：%s", rec.Body.String())
	}
}

func TestCreateBusinessDateOutOfRange(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	for _, d := range []string{jstDay(-32), jstDay(1), "2026/12/01"} {
		rec, _ := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1,"business_date":"%s"}`, p.ID, d))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s が 422 になりません：%d", d, rec.Code)
			continue
		}
		var e errorJSON
		json.Unmarshal(rec.Body.Bytes(), &e)
		if e.Error.Fields["business_date"] == "" {
			t.Errorf("%s の理由が business_date に付いていません：%s", d, rec.Body.String())
		}
	}
	if stockOf(t, p.ID) != 10 {
		t.Errorf("エラーなのに在庫が変わっています")
	}
}

func TestCreateInHasNoPrice(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":1,"reorder_point":1,"cost_price":600,"sale_price":1000}`)
	rec, r := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":5}`, p.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("入荷を記録できません：%d %s", rec.Code, rec.Body.String())
	}
	if r.Movement.SalePrice != nil || r.Movement.CostPrice != nil {
		t.Errorf("入荷に値段が入っています：%s", rec.Body.String())
	}
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, p.ID))
	if out.Movement.SalePrice == nil || *out.Movement.SalePrice != 1000 {
		t.Errorf("出荷に売値が写っていません")
	}
}

func TestBulkIn(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":1,"reorder_point":3}`)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":0,"reorder_point":3}`)
	doRequest(t, http.MethodPatch, productPath(a.ID, "/order"), `{"ordered":true}`)
	rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk",
		fmt.Sprintf(`{"kind":"in","business_date":"%s","lines":[{"product_id":%d,"quantity":5},{"product_id":%d,"quantity":4}]}`, jstDay(-1), a.ID, b.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("まとめて入荷できません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"kind":"in"`)
	if stockOf(t, a.ID) != 6 || stockOf(t, b.ID) != 4 {
		t.Errorf("在庫が増えていません：%d %d", stockOf(t, a.ID), stockOf(t, b.ID))
	}
	var ordered *time.Time
	testDB.QueryRow(`SELECT ordered_at FROM products WHERE id = $1`, a.ID).Scan(&ordered)
	if ordered != nil {
		t.Errorf("入荷で発注済みの印が外れていません")
	}
}

func TestBulkDamage(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":5,"reorder_point":1,"cost_price":600,"sale_price":1000}`)
	rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk",
		fmt.Sprintf(`{"kind":"damage","lines":[{"product_id":%d,"quantity":2}]}`, a.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("まとめて破損を記録できません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"kind":"damage"`)
	mustContain(t, rec.Body.String(), `"cost_price":600`)
	if stockOf(t, a.ID) != 3 {
		t.Errorf("在庫が減っていません：%d", stockOf(t, a.ID))
	}
}

func TestBulkKindRequired(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":5,"reorder_point":1}`)
	for _, k := range []string{``, `"kind":"initial",`, `"kind":"count",`} {
		rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk",
			fmt.Sprintf(`{%s"lines":[{"product_id":%d,"quantity":1}]}`, k, a.ID))
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%q が 422 になりません：%d", k, rec.Code)
			continue
		}
		mustContain(t, rec.Body.String(), `"kind"`)
	}
}

func TestBulkInEndedProduct(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":1,"reorder_point":1}`)
	ended := createProduct(t, `{"code":"E","name":"終わった豆","initial_stock":1,"reorder_point":1}`)
	doRequest(t, http.MethodPatch, productPath(ended.ID, "/status"), `{"status":"ended"}`)
	before := movementCount(t)
	rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk",
		fmt.Sprintf(`{"kind":"in","lines":[{"product_id":%d,"quantity":1},{"product_id":%d,"quantity":1}]}`, a.ID, ended.ID))
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), "PRODUCT_ENDED")
	if movementCount(t) != before || stockOf(t, a.ID) != 1 {
		t.Errorf("一部が記録されています")
	}
}
