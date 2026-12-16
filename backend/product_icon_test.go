package main

// 商品の絵（icon）の登録・編集のテスト（見た目の 2 回目。2026-12-05）

import (
	"net/http"
	"testing"
)

func iconOf(p productJSON) string {
	if p.Icon == nil {
		return "<null>"
	}
	return *p.Icon
}

func TestCreateWithIcon(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"S-1","name":"焼き菓子","initial_stock":1,"reorder_point":0,"icon":"sweets"}`)
	if iconOf(p) != "sweets" {
		t.Errorf("絵が sweets になりません：%s", iconOf(p))
	}
	q := createProduct(t, `{"code":"S-2","name":"絵なし","initial_stock":1,"reorder_point":0}`)
	if q.Icon != nil {
		t.Errorf("絵を送らないと null のはず：%s", iconOf(q))
	}
	r := createProduct(t, `{"code":"S-3","name":"空の絵","initial_stock":1,"reorder_point":0,"icon":""}`)
	if r.Icon != nil {
		t.Errorf("空の絵は null のはず：%s", iconOf(r))
	}
	// 一覧でも返す
	for _, it := range listProducts(t, "").Items {
		if it.Code == "S-1" && iconOf(it) != "sweets" {
			t.Errorf("一覧で絵が返りません：%s", iconOf(it))
		}
	}
}

func TestCreateRejectsUnknownIcon(t *testing.T) {
	clearProducts(t)
	rec := doRequest(t, http.MethodPost, "/api/products", `{"code":"S-1","name":"ケーキ","initial_stock":1,"reorder_point":0,"icon":"cake"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("422 になりません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"icon":"絵は一覧の中から選んでください"`)
}

func TestUpdateIcon(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"S-1","name":"豆","initial_stock":1,"reorder_point":0}`)
	for _, c := range []struct{ body, want string }{
		{`{"icon":"filter"}`, "filter"},
		{`{"icon":""}`, "<null>"},
		{`{"icon":"decaf"}`, "decaf"},
		{`{"icon":null}`, "<null>"},
	} {
		rec := doRequest(t, http.MethodPatch, productPath(p.ID, ""), c.body)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s で 200 になりません：%d %s", c.body, rec.Code, rec.Body.String())
		}
		if got := iconOf(decodeProduct(t, rec.Body.Bytes())); got != c.want {
			t.Errorf("%s のあと絵が %s（%s のはず）", c.body, got, c.want)
		}
	}
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"icon":"cake"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("知らない絵で 422 になりません：%d", rec.Code)
	}
	mustContain(t, rec.Body.String(), `"icon":"絵は一覧の中から選んでください"`)
}

func TestUpdateKeepsIcon(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"S-1","name":"豆","initial_stock":1,"reorder_point":0,"icon":"blend"}`)
	rec := doRequest(t, http.MethodPatch, productPath(p.ID, ""), `{"name":"新しい名前"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("200 になりません：%d %s", rec.Code, rec.Body.String())
	}
	if got := iconOf(decodeProduct(t, rec.Body.Bytes())); got != "blend" {
		t.Errorf("名前だけ変えたのに絵が変わりました：%s", got)
	}
}
