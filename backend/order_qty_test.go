package main

// いつもの発注数・たのんだ数（2026-12-13、発注書）のテスト
// 商品の登録・編集で「いつもの発注数」を保存できること、発注済みの印を外す所で「たのんだ数」も消えること

import (
	"fmt"
	"net/http"
	"testing"
)

// DB で直接、発注済みの印とたのんだ数を付ける（まとめて発注済みにする API の代わり）
func markOrderedWithQty(t *testing.T, id int64, qty int) {
	t.Helper()
	if _, err := testDB.Exec(`UPDATE products SET ordered_at = now(), ordered_qty = $1 WHERE id = $2`, qty, id); err != nil {
		t.Fatal(err)
	}
}

func orderedQtyOf(t *testing.T, id int64) *int {
	t.Helper()
	var q *int
	if err := testDB.QueryRow(`SELECT ordered_qty FROM products WHERE id = $1`, id).Scan(&q); err != nil {
		t.Fatal(err)
	}
	return q
}

func TestCreateUsualOrderQty(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5,"usual_order_qty":12}`)
	if p.UsualOrderQty == nil || *p.UsualOrderQty != 12 {
		t.Fatalf("いつもの発注数が保存されません：%v", p.UsualOrderQty)
	}
	if p.OrderedQty != nil {
		t.Errorf("たのんだ数が空ではありません：%v", p.OrderedQty)
	}
	q := createProduct(t, `{"code":"B","name":"紙","initial_stock":2,"reorder_point":5}`)
	if q.UsualOrderQty != nil {
		t.Errorf("送らなければ空のはず：%v", q.UsualOrderQty)
	}
}

func TestUpdateUsualOrderQtyClear(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5,"usual_order_qty":12}`)
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"usual_order_qty":24}`)
	if u := decodeProduct(t, rec.Body.Bytes()); rec.Code != http.StatusOK || u.UsualOrderQty == nil || *u.UsualOrderQty != 24 {
		t.Fatalf("変えられません：%d %s", rec.Code, rec.Body.String())
	}
	rec = doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"usual_order_qty":null}`)
	if u := decodeProduct(t, rec.Body.Bytes()); rec.Code != http.StatusOK || u.UsualOrderQty != nil {
		t.Fatalf("null で消えません：%d %s", rec.Code, rec.Body.String())
	}
}

func TestUsualOrderQtyOutOfRange(t *testing.T) {
	clearProducts(t)
	for _, v := range []string{"0", "100000"} {
		rec := doRequest(t, http.MethodPost, "/api/products", `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5,"usual_order_qty":`+v+`}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("登録で %s が 422 になりません：%d", v, rec.Code)
		}
		mustContain(t, rec.Body.String(), `"usual_order_qty"`)
	}
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5}`)
	for _, v := range []string{"0", "100000", "1.5", `"12"`} {
		rec := doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"usual_order_qty":`+v+`}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("編集で %s が 422 になりません：%d", v, rec.Code)
		}
		mustContain(t, rec.Body.String(), `"usual_order_qty"`)
	}
}

func TestSetOrderAlreadyOrdered(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5}`)
	markOrderedWithQty(t, p.ID, 12)
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"code":"ALREADY_ORDERED"`)
	if q := orderedQtyOf(t, p.ID); q == nil || *q != 12 {
		t.Errorf("たのんだ数が変わりました：%v", q)
	}
}

func TestSetOrderTrueNoQty(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5}`)
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	if u := decodeProduct(t, rec.Body.Bytes()); rec.Code != http.StatusOK || u.OrderedAt == nil || u.OrderedQty != nil {
		t.Fatalf("印だけが付くはず：%d %s", rec.Code, rec.Body.String())
	}
}

func TestSetOrderClearsQty(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5}`)
	markOrderedWithQty(t, p.ID, 12)
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":false}`)
	if u := decodeProduct(t, rec.Body.Bytes()); rec.Code != http.StatusOK || u.OrderedAt != nil || u.OrderedQty != nil {
		t.Fatalf("取り消しで数が消えません：%d %s", rec.Code, rec.Body.String())
	}
}

func TestEndClearsOrderedQty(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5}`)
	markOrderedWithQty(t, p.ID, 12)
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, "/status"), `{"status":"ended"}`)
	if u := decodeProduct(t, rec.Body.Bytes()); rec.Code != http.StatusOK || u.OrderedQty != nil {
		t.Fatalf("販売終了で数が消えません：%d %s", rec.Code, rec.Body.String())
	}
}

func TestMoveInClearsOrderedQty(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5}`)
	markOrderedWithQty(t, p.ID, 12)
	rec, r := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":12}`, p.ID))
	if rec.Code != http.StatusCreated || r.Product.OrderedQty != nil {
		t.Fatalf("入荷で数が消えません：%d %s", rec.Code, rec.Body.String())
	}
}

func TestBulkInClearsOrderedQty(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":2,"reorder_point":5}`)
	markOrderedWithQty(t, p.ID, 12)
	rec := doRequest(t, http.MethodPost, "/api/stock-movements/bulk",
		fmt.Sprintf(`{"kind":"in","lines":[{"product_id":%d,"quantity":12}]}`, p.ID))
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("まとめて入荷できません：%d %s", rec.Code, rec.Body.String())
	}
	if q := orderedQtyOf(t, p.ID); q != nil {
		t.Errorf("まとめて入荷で数が消えません：%v", *q)
	}
}
