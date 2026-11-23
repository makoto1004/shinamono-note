package main

// 在庫の記録（履歴）の一覧（GET /api/stock-movements）のテスト

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func listMovements(t *testing.T, query string) movementList {
	t.Helper()
	rec := doRequest(t, http.MethodGet, "/api/stock-movements"+query, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("履歴を取れませんでした：%d %s", rec.Code, rec.Body.String())
	}
	var l movementList
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	return l
}

// 入荷・出荷の記録を DB に直接入れる（記録の API はまだないため）
func addMovement(t *testing.T, productID int64, kind string, qty, after int, correctsID any) int64 {
	t.Helper()
	var id int64
	err := testDB.QueryRow(`
		INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, corrects_id, created_by)
		VALUES ($1, $2, $3, $4, $5, 'テスト', $6, $7) RETURNING id`,
		testShopID, productID, kind, qty, after, correctsID, testUserSub).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestListMovements_商品名を付けて新しい順に返す(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"CF-001","name":"ブレンドコーヒー豆 200g","initial_stock":10,"reorder_point":3}`)
	b := createProduct(t, `{"code":"TE-001","name":"ほうじ茶ティーバッグ","initial_stock":5,"reorder_point":2}`)
	out := addMovement(t, a.ID, "out", 4, 6, nil)
	fix := addMovement(t, a.ID, "in", 1, 7, out) // 出荷の数の訂正

	l := listMovements(t, "")
	if len(l.Items) != 4 || l.NextBeforeID != nil {
		t.Fatalf("4 件・続きなしのはずです：%d 件 %v", len(l.Items), l.NextBeforeID)
	}
	first := l.Items[0]
	if first.ID != fix || first.ProductName != "ブレンドコーヒー豆 200g" || first.ProductCode != "CF-001" {
		t.Errorf("一番新しい記録に商品名が付いていません：%+v", first)
	}
	if first.CorrectsID == nil || *first.CorrectsID != out {
		t.Errorf("訂正のもとが入っていません：%+v", first)
	}
	if !l.Items[1].IsCorrected || l.Items[0].IsCorrected {
		t.Errorf("訂正済みの印が違います：%+v", l.Items[:2])
	}

	only := listMovements(t, fmt.Sprintf("?product_id=%d", b.ID))
	if len(only.Items) != 1 || only.Items[0].ProductName != "ほうじ茶ティーバッグ" || only.Items[0].Kind != "initial" {
		t.Errorf("商品で絞り込めていません：%+v", only.Items)
	}
}

func TestListMovements_続きを読む(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"X","name":"A","initial_stock":0,"reorder_point":0}`)
	for i := 1; i <= 4; i++ {
		addMovement(t, p.ID, "in", 1, i, nil)
	}
	page1 := listMovements(t, "?limit=2")
	if len(page1.Items) != 2 || page1.NextBeforeID == nil {
		t.Fatalf("2 件と続きの印のはずです：%+v", page1)
	}
	page2 := listMovements(t, fmt.Sprintf("?limit=2&before_id=%d", *page1.NextBeforeID))
	page3 := listMovements(t, fmt.Sprintf("?limit=2&before_id=%d", *page2.NextBeforeID))
	if len(page2.Items) != 2 || len(page3.Items) != 1 || page3.NextBeforeID != nil {
		t.Fatalf("2 件・1 件で終わるはずです：%d %d %v", len(page2.Items), len(page3.Items), page3.NextBeforeID)
	}
	seen := map[int64]bool{}
	for _, l := range []movementList{page1, page2, page3} {
		for _, m := range l.Items {
			if seen[m.ID] {
				t.Errorf("同じ記録が 2 回出ました：%d", m.ID)
			}
			seen[m.ID] = true
		}
	}
}

func TestListMovements_となりのお店の記録は出ない(t *testing.T) {
	clearProducts(t)
	var otherProduct int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, stock, reorder_point) VALUES ($1, 'Z', 'となりの商品', 1, 0) RETURNING id`, otherShopID).Scan(&otherProduct)
	testDB.Exec(`INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by) VALUES ($1, $2, 'initial', 1, 1, $3)`, otherShopID, otherProduct, testUserSub)

	if l := listMovements(t, ""); len(l.Items) != 0 {
		t.Errorf("となりのお店の記録が出ています：%+v", l.Items)
	}
	if l := listMovements(t, fmt.Sprintf("?product_id=%d", otherProduct)); len(l.Items) != 0 {
		t.Errorf("となりのお店の商品の番号で記録が見えています：%+v", l.Items)
	}
}

func TestListMovements_指定の値が正しくなければ422(t *testing.T) {
	for _, q := range []string{"?limit=0", "?limit=101", "?limit=abc", "?product_id=0", "?product_id=x", "?before_id=-1"} {
		rec := doRequest(t, http.MethodGet, "/api/stock-movements"+q, "")
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s で 422 になりません：%d", q, rec.Code)
		}
	}
}
