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

func thisMonth() string {
	return time.Now().In(time.FixedZone("JST", 9*3600)).Format("2006-01")
}

func salesItemOf(r salesReport, id int64) *salesItem {
	for i := range r.Items {
		if r.Items[i].ProductID == id {
			return &r.Items[i]
		}
	}
	return nil
}

func TestCorrectDamageToSale(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1,"cost_price":600,"sale_price":1000}`)
	_, d := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"damage","quantity":2}`, p.ID))
	if it := salesItemOf(getSales(t, thisMonth()), p.ID); it != nil {
		t.Fatalf("破損が売上に入っています：%+v", it)
	}
	rec, r := postCorrect(t, d.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":2}`, p.ID))
	if rec.Code != http.StatusCreated || r.Replacement == nil || r.Replacement.Kind != "out" {
		t.Fatalf("破損を販売に直せません：%d %s", rec.Code, rec.Body.String())
	}
	if r.Reversal.Kind != "in" {
		t.Errorf("破損の取り消しが入荷の向きになっていません：%+v", r.Reversal)
	}
	it := salesItemOf(getSales(t, thisMonth()), p.ID)
	if it == nil || it.Quantity != 2 || it.Sales == nil || *it.Sales != 2000 {
		t.Errorf("販売に直した分が売上に入っていません：%+v", it)
	}
	if stockOf(t, p.ID) != 8 {
		t.Errorf("在庫が違います：%d", stockOf(t, p.ID))
	}
}

func TestCorrectSaleToDamage(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1,"cost_price":600,"sale_price":1000}`)
	_, o := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":3}`, p.ID))
	rec, r := postCorrect(t, o.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"damage","quantity":3}`, p.ID))
	if rec.Code != http.StatusCreated || r.Replacement == nil || r.Replacement.Kind != "damage" {
		t.Fatalf("販売を破損に直せません：%d %s", rec.Code, rec.Body.String())
	}
	if it := salesItemOf(getSales(t, thisMonth()), p.ID); it != nil {
		t.Errorf("破損に直した分が売上に残っています：%+v", it)
	}
	if stockOf(t, p.ID) != 7 {
		t.Errorf("在庫が違います：%d", stockOf(t, p.ID))
	}
}

func TestCorrectCopiesPrice(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1,"cost_price":600,"sale_price":1000}`)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":10,"reorder_point":1,"cost_price":200,"sale_price":500}`)
	_, o := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":3}`, a.ID))
	// 売ったあとで値段を変える
	if rec := doRequest(t, http.MethodPatch, productPath(a.ID, ""), `{"sale_price":1500,"cost_price":900}`); rec.Code != http.StatusOK {
		t.Fatalf("値段を変えられません：%d %s", rec.Code, rec.Body.String())
	}
	// 同じ商品の数の間違い → 取り消しも訂正後も、売った時の値段（1000・600）
	_, r := postCorrect(t, o.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":2}`, a.ID))
	if r.Replacement == nil || r.Reversal.SalePrice == nil || *r.Reversal.SalePrice != 1000 || *r.Reversal.CostPrice != 600 ||
		r.Replacement.SalePrice == nil || *r.Replacement.SalePrice != 1000 || *r.Replacement.CostPrice != 600 {
		t.Fatalf("同じ商品の訂正で売った時の値段が写っていません：%+v %+v", r.Reversal, r.Replacement)
	}
	// 商品の間違い（A → B）→ 訂正後は B の今の値段
	_, r2 := postCorrect(t, r.Replacement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":2}`, b.ID))
	if r2.Replacement == nil || r2.Replacement.SalePrice == nil || *r2.Replacement.SalePrice != 500 || *r2.Replacement.CostPrice != 200 {
		t.Fatalf("別の商品の訂正後にその商品の値段が写っていません：%+v", r2.Replacement)
	}
	if r2.Reversal.SalePrice == nil || *r2.Reversal.SalePrice != 1000 {
		t.Errorf("取り消しにもとの値段が写っていません：%+v", r2.Reversal)
	}
	// 売上：B の 2 個 × 500 だけ（A は全部取り消し）
	rep := getSales(t, thisMonth())
	if it := salesItemOf(rep, b.ID); it == nil || it.Sales == nil || *it.Sales != 1000 {
		t.Errorf("B の売上が違います：%+v", it)
	}
	if it := salesItemOf(rep, a.ID); it != nil {
		t.Errorf("A が売上に残っています：%+v", it)
	}
}
func TestSalesUsesPriceAtSale(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1,"cost_price":600,"sale_price":1000}`)
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":2}`, p.ID))
	doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"sale_price":1500,"cost_price":900}`)
	it := salesItemOf(getSales(t, thisMonth()), p.ID)
	if it == nil || it.Sales == nil || *it.Sales != 2000 || it.Cost == nil || *it.Cost != 1200 {
		t.Fatalf("値段を変えたら売上が変わりました：%+v", it)
	}
	// 変えたあとの出荷は新しい値段
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, p.ID))
	it = salesItemOf(getSales(t, thisMonth()), p.ID)
	if it == nil || it.Quantity != 3 || *it.Sales != 3500 || *it.Cost != 2100 {
		t.Errorf("新しい値段の出荷が足されていません：%+v", it)
	}
}

func TestSalesDamageNotCounted(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1,"cost_price":600,"sale_price":1000}`)
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, p.ID))
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"damage","quantity":4}`, p.ID))
	rep := getSales(t, thisMonth())
	it := salesItemOf(rep, p.ID)
	if it == nil || it.Quantity != 1 || *it.Sales != 1000 || rep.Total.Sales != 1000 {
		t.Errorf("破損が売上に入っています：%+v 合計 %d", it, rep.Total.Sales)
	}
}

func TestSalesMixedMissingPrice(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	q := createProduct(t, `{"code":"B","name":"茶","initial_stock":10,"reorder_point":1,"cost_price":100,"sale_price":300}`)
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, p.ID)) // 値段なしで売れた
	doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"sale_price":1000,"cost_price":600}`)
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, p.ID)) // 値段を入れてから売れた
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":2}`, q.ID))
	rep := getSales(t, thisMonth())
	it := salesItemOf(rep, p.ID)
	if it == nil || it.Quantity != 2 || it.Sales != nil || it.Cost != nil || it.GrossProfit != nil {
		t.Errorf("値段のない記録がある商品は「―」になるはず：%+v", it)
	}
	if rep.MissingSalePrice != 1 || rep.MissingCostPrice != 1 {
		t.Errorf("値段のない商品の数が違います：%d %d", rep.MissingSalePrice, rep.MissingCostPrice)
	}
	if rep.Total.Sales != 600 || rep.Total.Cost != 200 || rep.Total.GrossProfit != 400 {
		t.Errorf("合計は値段がそろった商品だけのはず：%+v", rep.Total)
	}
}
func TestExportMovementsDamage(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"damage","quantity":2}`, p.ID))
	rec := doRequest(t, http.MethodGet, "/api/exports/movements.csv?month="+thisMonth(), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("書き出せません：%d %s", rec.Code, rec.Body.String())
	}
	found := false
	for _, row := range readCSV(t, rec)[1:] {
		if row[2] == "破損" {
			found = true
			if row[5] != "-2" {
				t.Errorf("破損の数はマイナスのはず：%q", row)
			}
		}
	}
	if !found {
		t.Errorf("CSV に「破損」の行がありません")
	}
}
