package main

// まとめて発注済みにする（POST /api/products/order）と、お店の名前（GET /api/shop）のテスト（2026-12-13、発注書）

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func lowProduct(t *testing.T, code string) productJSON {
	t.Helper()
	return createProduct(t, fmt.Sprintf(`{"code":%q,"name":"品 %s","initial_stock":1,"reorder_point":5}`, code, code))
}

type orderTarget struct {
	ID         int64
	OrderedAt  bool
	OrderedQty *int
	Canceled   bool
}

func orderStateOf(t *testing.T, id int64) orderTarget {
	t.Helper()
	o := orderTarget{ID: id}
	if err := testDB.QueryRow(`SELECT ordered_at IS NOT NULL, ordered_qty, order_canceled_at IS NOT NULL FROM products WHERE id = $1`, id).
		Scan(&o.OrderedAt, &o.OrderedQty, &o.Canceled); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestOrderBulk(t *testing.T) {
	clearProducts(t)
	a, b := lowProduct(t, "A"), lowProduct(t, "B")
	// 前に取り消した印（order_canceled_at）があっても、発注済みにすると空になる
	doRequest(t, http.MethodPatch, productPath(a.ID, "/order"), `{"ordered":true}`)
	doRequest(t, http.MethodPatch, productPath(a.ID, "/order"), `{"ordered":false}`)

	rec := doRequest(t, http.MethodPost, "/api/products/order", fmt.Sprintf(`{"items":[{"id":%d,"qty":12},{"id":%d,"qty":100}]}`, a.ID, b.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("発注済みにできません：%d %s", rec.Code, rec.Body.String())
	}
	var out struct{ Items []productJSON }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Items) != 2 {
		t.Fatalf("返る商品が 2 件ではありません：%s", rec.Body.String())
	}
	for _, c := range []struct {
		id  int64
		qty int
	}{{a.ID, 12}, {b.ID, 100}} {
		o := orderStateOf(t, c.id)
		if !o.OrderedAt || o.OrderedQty == nil || *o.OrderedQty != c.qty || o.Canceled {
			t.Errorf("商品 %d の状態が違います：%+v", c.id, o)
		}
	}
	for _, p := range out.Items {
		if p.OrderState != "waiting" || p.OrderedQty == nil {
			t.Errorf("返る商品が入荷待ちになっていません：%+v", p)
		}
	}
}

func TestOrderBulkAlreadyOrdered(t *testing.T) {
	clearProducts(t)
	a, b := lowProduct(t, "A"), lowProduct(t, "B")
	markOrderedWithQty(t, a.ID, 12)
	rec := doRequest(t, http.MethodPost, "/api/products/order", fmt.Sprintf(`{"items":[{"id":%d,"qty":24},{"id":%d,"qty":5}]}`, a.ID, b.ID))
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	mustContain(t, body, `"code":"ORDER_CONFLICT"`)
	mustContain(t, body, fmt.Sprintf(`"%d":`, a.ID))
	if strings.Contains(body, fmt.Sprintf(`"%d":`, b.ID)) {
		t.Errorf("問題のない商品まで返っています：%s", body)
	}
	if o := orderStateOf(t, a.ID); o.OrderedQty == nil || *o.OrderedQty != 12 {
		t.Errorf("先の人のたのんだ数が変わりました：%+v", o)
	}
	if o := orderStateOf(t, b.ID); o.OrderedAt {
		t.Errorf("もう 1 件に印が付いています（全部か何もしないかのはず）")
	}
}

func TestOrderBulkEnded(t *testing.T) {
	clearProducts(t)
	a, b := lowProduct(t, "A"), lowProduct(t, "B")
	doRequest(t, http.MethodPatch, productPath(a.ID, "/status"), `{"status":"ended"}`)
	rec := doRequest(t, http.MethodPost, "/api/products/order", fmt.Sprintf(`{"items":[{"id":%d,"qty":1},{"id":%d,"qty":1}]}`, a.ID, b.ID))
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	if orderStateOf(t, b.ID).OrderedAt {
		t.Errorf("もう 1 件に印が付いています")
	}
}

func TestOrderBulkOtherShop(t *testing.T) {
	clearProducts(t)
	a := lowProduct(t, "A")
	var other int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, stock, reorder_point) VALUES ($1, 'Z', 'となり', 0, 5) RETURNING id`, otherShopID).Scan(&other)
	rec := doRequest(t, http.MethodPost, "/api/products/order", fmt.Sprintf(`{"items":[{"id":%d,"qty":1},{"id":%d,"qty":1}]}`, a.ID, other))
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	if orderStateOf(t, a.ID).OrderedAt || orderStateOf(t, other).OrderedAt {
		t.Errorf("印が付いています")
	}
}

func TestOrderBulkValidation(t *testing.T) {
	clearProducts(t)
	a := lowProduct(t, "A")
	many := make([]string, 201)
	for i := range many {
		many[i] = fmt.Sprintf(`{"id":%d,"qty":1}`, i+1)
	}
	for _, body := range []string{
		`{}`,
		`{"items":[]}`,
		`{"items":[` + strings.Join(many, ",") + `]}`,
		fmt.Sprintf(`{"items":[{"id":%d,"qty":1},{"id":%d,"qty":2}]}`, a.ID, a.ID),
		fmt.Sprintf(`{"items":[{"id":%d,"qty":0}]}`, a.ID),
		fmt.Sprintf(`{"items":[{"id":%d,"qty":100000}]}`, a.ID),
		fmt.Sprintf(`{"items":[{"id":%d}]}`, a.ID),
		`{"items":[{"qty":1}]}`,
	} {
		rec := doRequest(t, http.MethodPost, "/api/products/order", body)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("422 になりません：%d %.80s", rec.Code, body)
		}
	}
	if orderStateOf(t, a.ID).OrderedAt {
		t.Errorf("入力の誤りなのに印が付いています")
	}
}

func TestShopName(t *testing.T) {
	rec := doRequest(t, http.MethodGet, "/api/shop", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("取れません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"name":"テストの小店"`)
}
