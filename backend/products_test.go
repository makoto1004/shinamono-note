package main

// 商品の一覧（GET /api/products）と登録（POST /api/products）のテスト
// 本物の DB（sorosoro_test）につないで、正常の場合とエラーの場合を確かめる

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func doRequest(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	newHandler(testDB, testConfig()).ServeHTTP(rec, req)
	return rec
}

func createProduct(t *testing.T, body string) productJSON {
	t.Helper()
	rec := doRequest(t, http.MethodPost, "/api/products", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("登録できませんでした：%d %s", rec.Code, rec.Body.String())
	}
	var p productJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func listProducts(t *testing.T, query string) productList {
	t.Helper()
	rec := doRequest(t, http.MethodGet, "/api/products"+query, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("一覧を取れませんでした：%d %s", rec.Code, rec.Body.String())
	}
	var l productList
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func TestCreateProduct_登録すると一覧に出て登録の記録も残る(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"  CF-001 ","name":" ブレンドコーヒー豆 200g ","initial_stock":24,"reorder_point":10,"supplier":"みどり珈琲焙煎所","cost_price":780}`)

	if p.Code != "CF-001" || p.Name != "ブレンドコーヒー豆 200g" {
		t.Errorf("前後の空白が取れていません：%q %q", p.Code, p.Name)
	}
	if p.Stock != 24 || p.Status != "active" || p.IsLow || p.OrderState != "none" {
		t.Errorf("登録した直後の状態が違います：%+v", p)
	}
	if p.StockValue == nil || *p.StockValue != 24*780 {
		t.Errorf("在庫の金額が違います：%v", p.StockValue)
	}

	l := listProducts(t, "")
	if len(l.Items) != 1 || l.Items[0].ID != p.ID {
		t.Fatalf("一覧に出ません：%+v", l.Items)
	}

	var kind string
	var qty, after int
	var by string
	err := testDB.QueryRow(`SELECT kind, quantity, stock_after, created_by FROM stock_movements WHERE product_id = $1`, p.ID).Scan(&kind, &qty, &after, &by)
	if err != nil {
		t.Fatalf("登録の記録がありません：%v", err)
	}
	if kind != "initial" || qty != 24 || after != 24 || by != testUserSub {
		t.Errorf("登録の記録が違います：%s %d %d %s", kind, qty, after, by)
	}
}

func TestCreateProduct_同じ商品コードは409(t *testing.T) {
	clearProducts(t)
	createProduct(t, `{"code":"CF-001","name":"A","initial_stock":0,"reorder_point":0}`)
	rec := doRequest(t, http.MethodPost, "/api/products", `{"code":"CF-001","name":"B","initial_stock":0,"reorder_point":0}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("409 になりません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"code":"DUPLICATE_CODE"`)

	// 商品も記録も増えていない（両方が戻っている）
	var n int
	testDB.QueryRow(`SELECT count(*) FROM stock_movements`).Scan(&n)
	if n != 1 {
		t.Errorf("記録が %d 件あります（1 件のはず）", n)
	}
}

func TestCreateProduct_となりのお店の商品コードとは重なってよい(t *testing.T) {
	clearProducts(t)
	if _, err := testDB.Exec(`INSERT INTO products (shop_id, code, name, reorder_point) VALUES ($1, 'CF-001', 'となりの豆', 0)`, otherShopID); err != nil {
		t.Fatal(err)
	}
	createProduct(t, `{"code":"CF-001","name":"自分の豆","initial_stock":1,"reorder_point":0}`)
	l := listProducts(t, "")
	if len(l.Items) != 1 || l.Items[0].Name != "自分の豆" {
		t.Errorf("となりのお店の商品が混ざっています：%+v", l.Items)
	}
}

func TestCreateProduct_入力のエラーは422で項目ごとの理由が出る(t *testing.T) {
	clearProducts(t)
	cases := []struct {
		name  string
		body  string
		field string
	}{
		{"商品コードが空白だけ", `{"code":"   ","name":"A","initial_stock":0,"reorder_point":0}`, "code"},
		{"商品コードが33文字", `{"code":"` + strings.Repeat("a", 33) + `","name":"A","initial_stock":0,"reorder_point":0}`, "code"},
		{"商品名がない", `{"code":"X","initial_stock":0,"reorder_point":0}`, "name"},
		{"商品名が101文字", `{"code":"X","name":"` + strings.Repeat("あ", 101) + `","initial_stock":0,"reorder_point":0}`, "name"},
		{"最初の在庫がない", `{"code":"X","name":"A","reorder_point":0}`, "initial_stock"},
		{"最初の在庫がマイナス", `{"code":"X","name":"A","initial_stock":-1,"reorder_point":0}`, "initial_stock"},
		{"最初の在庫が1000000", `{"code":"X","name":"A","initial_stock":1000000,"reorder_point":0}`, "initial_stock"},
		{"発注点がマイナス", `{"code":"X","name":"A","initial_stock":0,"reorder_point":-1}`, "reorder_point"},
		{"仕入れ先が101文字", `{"code":"X","name":"A","initial_stock":0,"reorder_point":0,"supplier":"` + strings.Repeat("あ", 101) + `"}`, "supplier"},
		{"仕入れ価格が10000000", `{"code":"X","name":"A","initial_stock":0,"reorder_point":0,"cost_price":10000000}`, "cost_price"},
		{"数のところに文字", `{"code":"X","name":"A","initial_stock":"三","reorder_point":0}`, "initial_stock"},
		{"数のところに小数", `{"code":"X","name":"A","initial_stock":1.5,"reorder_point":0}`, "initial_stock"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := doRequest(t, http.MethodPost, "/api/products", c.body)
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("422 になりません：%d %s", rec.Code, rec.Body.String())
			}
			var e errorJSON
			json.Unmarshal(rec.Body.Bytes(), &e)
			if e.Error.Code != "VALIDATION" || e.Error.Fields[c.field] == "" {
				t.Errorf("%s の理由がありません：%s", c.field, rec.Body.String())
			}
		})
	}
	var n int
	testDB.QueryRow(`SELECT count(*) FROM products`).Scan(&n)
	if n != 0 {
		t.Errorf("エラーなのに商品が %d 件保存されています", n)
	}
}

func TestCreateProduct_JSONとして読めない内容は422(t *testing.T) {
	rec := doRequest(t, http.MethodPost, "/api/products", `{"code":`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("422 になりません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"code":"VALIDATION"`)
}

func TestCreateProduct_仕入れ先と仕入れ価格は空でよい(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"X","name":"A","initial_stock":3,"reorder_point":5,"supplier":"  "}`)
	if p.Supplier != nil || p.CostPrice != nil || p.StockValue != nil {
		t.Errorf("空のはずです：%+v", p)
	}
	if !p.IsLow || p.OrderState != "unordered" {
		t.Errorf("在庫 3 ≦ 発注点 5 なので残り少ない・未発注のはずです：%+v", p)
	}
}

func TestListProducts_並び順と絞り込みとまとめ(t *testing.T) {
	clearProducts(t)
	// 架空のお店の商品
	createProduct(t, `{"code":"C-3","name":"十分ある豆","initial_stock":50,"reorder_point":10,"cost_price":100}`)
	createProduct(t, `{"code":"C-2","name":"入荷待ちの豆","initial_stock":2,"reorder_point":10,"cost_price":200}`)
	createProduct(t, `{"code":"C-1","name":"残り少ない豆","initial_stock":1,"reorder_point":5}`)
	createProduct(t, `{"code":"C-0","name":"販売終了の豆","initial_stock":0,"reorder_point":5,"cost_price":300}`)
	createProduct(t, `{"code":"A_%","name":"記号の入った商品","initial_stock":9,"reorder_point":0}`)
	testDB.Exec(`UPDATE products SET ordered_at = now() WHERE code = 'C-2'`)
	testDB.Exec(`UPDATE products SET status = 'ended' WHERE code = 'C-0'`)

	l := listProducts(t, "")
	var codes []string
	for _, p := range l.Items {
		codes = append(codes, p.Code)
	}
	// 未発注 → 入荷待ち → そのほか。それぞれの中は商品コード順。販売終了は出さない
	if got := strings.Join(codes, ","); got != "C-1,C-2,A_%,C-3" {
		t.Errorf("並び順が違います：%s", got)
	}

	s := l.Summary
	if s.ActiveCount != 4 || s.LowCount != 2 || s.UnorderedCount != 1 || s.WaitingCount != 1 {
		t.Errorf("まとめの数が違います：%+v", s)
	}
	// 販売中で仕入れ価格がある商品だけ：50×100 + 2×200
	if s.StockValueTotal != 5400 || s.MissingPriceCount != 2 {
		t.Errorf("在庫の金額のまとめが違います：%+v", s)
	}

	if l := listProducts(t, "?include_ended=true"); len(l.Items) != 5 {
		t.Errorf("販売終了も表示で 5 件のはずです：%d", len(l.Items))
	}
	if l := listProducts(t, "?low_only=true"); len(l.Items) != 2 {
		t.Errorf("残り少ないだけで 2 件のはずです：%d", len(l.Items))
	}
	if l := listProducts(t, "?q=%E8%B1%86"); len(l.Items) != 3 { // 「豆」
		t.Errorf("「豆」で 3 件のはずです：%d", len(l.Items))
	}
	if l := listProducts(t, "?q=c-1"); len(l.Items) != 1 {
		t.Errorf("商品コードの一部（大文字小文字を区別しない）で 1 件のはずです：%d", len(l.Items))
	}
	// % や _ は「なんでも」の意味にせず、その文字そのものを探す
	if l := listProducts(t, "?q=%25"); len(l.Items) != 1 || l.Items[0].Code != "A_%" {
		t.Errorf("「%%」で記号の入った商品だけのはずです：%+v", l.Items)
	}
}

func TestListProducts_絞り込みの値が正しくなければ422(t *testing.T) {
	rec := doRequest(t, http.MethodGet, "/api/products?low_only=yes", "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("422 になりません：%d", rec.Code)
	}
	rec = doRequest(t, http.MethodGet, "/api/products?q="+strings.Repeat("a", 101), "")
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("101 文字の検索で 422 になりません：%d", rec.Code)
	}
}

func TestServerError_中の情報を返さない(t *testing.T) {
	// 存在しないお店（外部キーで失敗する）で登録して、500 の中身を確かめる
	cfg := testConfig()
	cfg.DevShopID = 999999
	req := httptest.NewRequest(http.MethodPost, "/api/products", strings.NewReader(`{"code":"X","name":"A","initial_stock":0,"reorder_point":0}`))
	rec := httptest.NewRecorder()
	newHandler(testDB, cfg).ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("500 になりません：%d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	mustContain(t, body, `"code":"INTERNAL"`)
	for _, leak := range []string{"pq:", "violates", "shops", "SQL"} {
		if strings.Contains(body, leak) {
			t.Errorf("中の情報（%s）が返っています：%s", leak, body)
		}
	}
}
