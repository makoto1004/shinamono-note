package main

// 入荷・出荷・訂正の記録（POST /api/stock-movements）のテスト

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type movementResult struct {
	Movement movementJSON `json:"movement"`
	Product  productJSON  `json:"product"`
}

func postMovement(t *testing.T, body string) (*httptest.ResponseRecorder, movementResult) {
	t.Helper()
	rec := doRequest(t, http.MethodPost, "/api/stock-movements", body)
	var r movementResult
	if rec.Code == http.StatusCreated {
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
	}
	return rec, r
}

func TestCreateMovement_入荷と出荷で在庫が変わる(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":5,"reorder_point":3}`)
	doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)

	rec, r := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":10,"note":"  11/23 入荷 "}`, p.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("入荷できません：%d %s", rec.Code, rec.Body.String())
	}
	if r.Product.Stock != 15 || r.Movement.StockAfter != 15 || r.Movement.ProductName != "豆" {
		t.Errorf("入荷のあとが違います：%+v", r)
	}
	if r.Movement.Note == nil || *r.Movement.Note != "11/23 入荷" {
		t.Errorf("メモの前後の空白が取れていません：%v", r.Movement.Note)
	}
	if r.Product.OrderedAt != nil {
		t.Errorf("入荷で発注済みの印が外れていません（R9）")
	}

	rec, r = postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":13}`, p.ID))
	if rec.Code != http.StatusCreated || r.Product.Stock != 2 || !r.Product.IsLow || r.Movement.CreatedBy != testUserSub {
		t.Fatalf("出荷のあとが違います：%d %+v", rec.Code, r)
	}
}

func TestCreateMovement_在庫より多い出荷は409で何も変わらない(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":4,"reorder_point":1}`)
	rec, _ := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":5}`, p.ID))
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"code":"INSUFFICIENT_STOCK"`)
	mustContain(t, rec.Body.String(), `"current_stock":4`)
	var n int
	testDB.QueryRow(`SELECT count(*) FROM stock_movements WHERE product_id = $1`, p.ID).Scan(&n)
	if n != 1 {
		t.Errorf("記録が増えています：%d", n)
	}
}

func TestCreateMovement_同時に出荷してもマイナスにならない(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/stock-movements",
				strings.NewReader(fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":3}`, p.ID)))
			rec := httptest.NewRecorder()
			newHandler(testDB, testConfig()).ServeHTTP(rec, req)
			codes[i] = rec.Code
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == http.StatusCreated {
			ok++
		}
	}
	var stock int
	testDB.QueryRow(`SELECT stock FROM products WHERE id = $1`, p.ID).Scan(&stock)
	// 10 個に 3 個ずつ 5 回 → 3 回だけ通り、残り 1 個
	if ok != 3 || stock != 1 {
		t.Errorf("通った数 %d・在庫 %d（3 回・1 個のはず）：%v", ok, stock, codes)
	}
}

func TestCreateMovement_販売終了と見つからない商品(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":4,"reorder_point":1}`)
	doRequest(t, http.MethodPatch, productPath(p.ID, "/status"), `{"status":"ended"}`)
	rec, _ := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":1}`, p.ID))
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d", rec.Code)
	}
	mustContain(t, rec.Body.String(), `"code":"PRODUCT_ENDED"`)

	var other int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, stock, reorder_point) VALUES ($1, 'Z', 'となり', 5, 0) RETURNING id`, otherShopID).Scan(&other)
	for _, id := range []int64{p.ID + 999, other} {
		rec, _ := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1}`, id))
		if rec.Code != http.StatusNotFound {
			t.Errorf("商品 %d で 404 になりません：%d", id, rec.Code)
		}
	}
}

func TestCreateMovement_入力のエラー(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":4,"reorder_point":1}`)
	cases := map[string]string{
		"数が 0":        fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":0}`, p.ID),
		"数が 1000000":  fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":1000000}`, p.ID),
		"種類が initial": fmt.Sprintf(`{"product_id":%d,"kind":"initial","quantity":1}`, p.ID),
		"種類がない":       fmt.Sprintf(`{"product_id":%d,"quantity":1}`, p.ID),
		"商品がない":       `{"kind":"in","quantity":1}`,
		"メモが 201 文字":  fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":1,"note":"%s"}`, p.ID, strings.Repeat("あ", 201)),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			rec, _ := postMovement(t, body)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("422 になりません：%d %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestCreateMovement_訂正(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":10,"reorder_point":1}`)
	q := createProduct(t, `{"code":"B","name":"茶","initial_stock":10,"reorder_point":1}`)
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":8}`, p.ID))

	// 5 個のところを 8 個出荷した → 3 個の入荷で訂正
	rec, fix := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":3,"note":"訂正：出荷の入れ間違い","corrects_id":%d}`, p.ID, out.Movement.ID))
	if rec.Code != http.StatusCreated || fix.Product.Stock != 5 || fix.Movement.CorrectsID == nil || *fix.Movement.CorrectsID != out.Movement.ID {
		t.Fatalf("訂正できません：%d %s", rec.Code, rec.Body.String())
	}

	// 訂正の入荷では、発注済みの印を外さない（品物が届いたわけではないため。R9）
	doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	_, out2 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":2}`, p.ID))
	rec, fix2 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":1,"corrects_id":%d}`, p.ID, out2.Movement.ID))
	if rec.Code != http.StatusCreated || fix2.Product.OrderedAt == nil {
		t.Errorf("訂正の入荷で発注済みの印が外れています：%d %s", rec.Code, rec.Body.String())
	}

	var initialID int64
	testDB.QueryRow(`SELECT id FROM stock_movements WHERE product_id = $1 AND kind = 'initial'`, p.ID).Scan(&initialID)
	bad := map[string]string{
		"同じ向きの種類":    fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1,"corrects_id":%d}`, p.ID, out.Movement.ID),
		"登録の記録を訂正":   fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":1,"corrects_id":%d}`, p.ID, initialID),
		"別の商品の記録を訂正": fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":1,"corrects_id":%d}`, q.ID, out.Movement.ID),
		"ない記録を訂正":    fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":1,"corrects_id":%d}`, p.ID, out.Movement.ID+999),
	}
	for name, body := range bad {
		t.Run(name, func(t *testing.T) {
			rec, _ := postMovement(t, body)
			if rec.Code != http.StatusConflict {
				t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
			}
			mustContain(t, rec.Body.String(), `"code":"INVALID_CORRECTION"`)
		})
	}
}
