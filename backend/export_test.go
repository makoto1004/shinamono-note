package main

// CSV の書き出し（GET /api/exports/*.csv。2026-12-02 追加）のテスト

import (
	"encoding/csv"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const bom = "\xEF\xBB\xBF"

// CSV の本文を BOM を外して読む
func readCSV(t *testing.T, rec *httptest.ResponseRecorder) [][]string {
	t.Helper()
	body := rec.Body.String()
	if !strings.HasPrefix(body, bom) {
		t.Fatalf("先頭に BOM がありません：%q", body[:min(len(body), 20)])
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, bom))).ReadAll()
	if err != nil {
		t.Fatalf("CSV として読めません：%v", err)
	}
	return rows
}

func TestSafeText(t *testing.T) {
	cases := map[string]string{
		"=1+1": "'=1+1",
		"+81":  "'+81",
		"-3":   "'-3",
		"@x":   "'@x",
		"\tA":  "'\tA",
		"\rA":  "'\rA",
		"深煎り":  "深煎り",
		"":     "",
	}
	for in, want := range cases {
		if got := safeText(in); got != want {
			t.Errorf("safeText(%q) = %q、ほしいのは %q", in, got, want)
		}
	}
}

func TestMonthLabel(t *testing.T) {
	if got := monthLabel("2026-11"); got != "2026年11月" {
		t.Errorf("monthLabel(2026-11) = %q", got)
	}
	if got := monthLabel("2026-03"); got != "2026年3月" {
		t.Errorf("monthLabel(2026-03) = %q", got)
	}
}

func TestExportProducts(t *testing.T) {
	clearProducts(t)
	createProduct(t, `{"code":"B-002","name":"豆, \"深煎り\"\n300g","initial_stock":2,"reorder_point":5,"supplier":"=SUM(A1)","cost_price":600,"sale_price":1200}`)
	createProduct(t, `{"code":"A-001","name":"仕入れ価格なし","initial_stock":10,"reorder_point":1,"sale_price":500}`)
	ended := createProduct(t, `{"code":"C-003","name":"終わった品","initial_stock":0,"reorder_point":0}`)
	ordered := createProduct(t, `{"code":"D-004","name":"発注した品","initial_stock":1,"reorder_point":3,"cost_price":100}`)
	if rec := doRequest(t, http.MethodPatch, productPath(ended.ID, "/status"), `{"status":"ended"}`); rec.Code != http.StatusOK {
		t.Fatalf("販売終了にできません：%d %s", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, http.MethodPatch, productPath(ordered.ID, "/order"), `{"ordered":true}`); rec.Code != http.StatusOK {
		t.Fatalf("発注済みにできません：%d %s", rec.Code, rec.Body.String())
	}

	rec := doRequest(t, http.MethodGet, "/api/exports/products.csv", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("書き出せません：%d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q", ct)
	}
	cd := rec.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "filename*=UTF-8''%E5%9C%A8%E5%BA%AB_") || !strings.HasSuffix(cd, ".csv") || !strings.HasPrefix(cd, "attachment;") {
		t.Errorf("Content-Disposition = %q", cd)
	}
	wantHead := bom + "商品コード,商品名,在庫,発注点,在庫が少ない,仕入れ先,仕入れ価格,売値,在庫の金額,状態,発注\r\n"
	if !strings.HasPrefix(rec.Body.String(), wantHead) {
		t.Errorf("見出しの行が違います：%q", rec.Body.String()[:min(rec.Body.Len(), 120)])
	}

	rows := readCSV(t, rec)
	if len(rows) != 5 {
		t.Fatalf("行の数が違います（見出し＋4）：%d %q", len(rows), rows)
	}
	codes := []string{rows[1][0], rows[2][0], rows[3][0], rows[4][0]}
	if strings.Join(codes, ",") != "A-001,B-002,C-003,D-004" {
		t.Errorf("商品コード順になっていません：%v", codes)
	}
	a, b, c, d := rows[1], rows[2], rows[3], rows[4]
	// 仕入れ価格なし → 仕入れ価格と在庫の金額は空。在庫は多いので少ない・発注は空
	if a[6] != "" || a[8] != "" || a[7] != "500" || a[4] != "" || a[10] != "" || a[9] != "販売中" {
		t.Errorf("仕入れ価格なしの行：%q", a)
	}
	// カンマ・引用符・改行の入った名前は 1 つの欄のまま。仕入れ先の式は ' を付ける
	if b[1] != "豆, \"深煎り\"\n300g" || b[5] != "'=SUM(A1)" {
		t.Errorf("名前・仕入れ先：%q", b)
	}
	if b[2] != "2" || b[3] != "5" || b[4] != "少ない" || b[6] != "600" || b[8] != "1200" || b[10] != "未発注" {
		t.Errorf("在庫の少ない行：%q", b)
	}
	if c[9] != "販売終了" || c[4] != "" || c[10] != "" {
		t.Errorf("販売終了の行：%q", c)
	}
	if !strings.HasPrefix(d[10], "発注済み（") || len(d[10]) != len("発注済み（2026-12-02）") {
		t.Errorf("発注済みの行：%q", d)
	}
}

func TestExportProducts_ほかのお店は出ない(t *testing.T) {
	clearProducts(t)
	createProduct(t, `{"code":"A","name":"うちの豆","initial_stock":1,"reorder_point":0}`)
	if _, err := testDB.Exec(`INSERT INTO products (shop_id, code, name, reorder_point) VALUES ($1, 'Z', 'となりの豆', 0)`, otherShopID); err != nil {
		t.Fatal(err)
	}
	rows := readCSV(t, doRequest(t, http.MethodGet, "/api/exports/products.csv", ""))
	if len(rows) != 2 || rows[1][0] != "A" {
		t.Errorf("うちの商品だけのはず：%q", rows)
	}
}
