package main

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
)

func TestLoadLowStockMailPicksUnorderedLow(t *testing.T) {
	clearProducts(t)
	createProduct(t, `{"code":"A","name":"未発注で少ない","initial_stock":2,"reorder_point":5,"supplier":"山なみ茶園"}`)
	createProduct(t, `{"code":"B","name":"たくさんある","initial_stock":9,"reorder_point":5}`)
	ended := createProduct(t, `{"code":"C","name":"販売終了","initial_stock":0,"reorder_point":5}`)
	doRequest(t, http.MethodPatch, productPath(ended.ID, "/status"), `{"status":"ended"}`)
	waiting := createProduct(t, `{"code":"D","name":"発注済み","initial_stock":1,"reorder_point":5}`)
	doRequest(t, http.MethodPatch, productPath(waiting.ID, "/order"), `{"ordered":true}`)
	canceled := createProduct(t, `{"code":"E","name":"発注を取り消した","initial_stock":0,"reorder_point":3}`)
	doRequest(t, http.MethodPatch, productPath(canceled.ID, "/order"), `{"ordered":true}`)
	doRequest(t, http.MethodPatch, productPath(canceled.ID, "/order"), `{"ordered":false}`)
	// となりのお店の残り少ない商品は入らない
	if _, err := testDB.Exec(`INSERT INTO products (shop_id, code, name, stock, reorder_point) VALUES ($1, 'X', 'となり', 0, 5)`, otherShopID); err != nil {
		t.Fatal(err)
	}

	m, err := loadLowStockMail(context.Background(), testDB, testShopID)
	if err != nil {
		t.Fatal(err)
	}
	if m.ShopName != "テストの小店" {
		t.Errorf("お店の名前：%q", m.ShopName)
	}
	var codes []string
	for _, it := range m.Items {
		codes = append(codes, it.Code)
	}
	if !reflect.DeepEqual(codes, []string{"A", "E"}) {
		t.Errorf("載せる商品：%v（A と E のはず）", codes)
	}
	if m.WaitingCount != 1 {
		t.Errorf("入荷待ちの数：%d（1 のはず）", m.WaitingCount)
	}
	if len(m.Items) > 0 {
		if a := m.Items[0]; a.Name != "未発注で少ない" || a.Supplier != "山なみ茶園" || a.Stock != 2 || a.ReorderPoint != 5 {
			t.Errorf("A の中身：%+v", a)
		}
	}
}

func TestLoadLowStockMailNoShop(t *testing.T) {
	_, err := loadLowStockMail(context.Background(), testDB, 999999)
	if !errors.Is(err, errNotifyNoShop) {
		t.Errorf("お店がないときは errNotifyNoShop のはず：%v", err)
	}
}
