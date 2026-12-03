package main

// CSV の書き出し（GET /api/exports/*.csv。2026-12-02 追加）のテスト

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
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

// 記録した日時を、日本時間の決まった日時にずらす（テストのためだけ）
func setCreated(t *testing.T, id int64, jst string) {
	t.Helper()
	tx, _ := testDB.Begin()
	defer tx.Rollback()
	tx.Exec(`ALTER TABLE stock_movements DISABLE TRIGGER stock_movements_no_update_delete`)
	if _, err := tx.Exec(`UPDATE stock_movements SET created_at = ($1::timestamp AT TIME ZONE 'Asia/Tokyo'), occurred_at = ($1::timestamp AT TIME ZONE 'Asia/Tokyo') WHERE id = $2`, jst, id); err != nil {
		t.Fatal(err)
	}
	tx.Exec(`ALTER TABLE stock_movements ENABLE TRIGGER stock_movements_no_update_delete`)
	tx.Commit()
}

func TestExportSales_画面と同じ数字(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":50,"reorder_point":1,"cost_price":600,"sale_price":1200}`)
	b := createProduct(t, `{"code":"B","name":"茶, 緑","initial_stock":50,"reorder_point":1,"cost_price":300}`) // 売値なし
	_, m1 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":6}`, a.ID))
	_, m2 := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":4}`, b.ID))
	setOccurred(t, m1.Movement.ID, "2026-11-10 12:00")
	setOccurred(t, m2.Movement.ID, "2026-11-11 12:00")

	want := getSales(t, "2026-11")
	rec := doRequest(t, http.MethodGet, "/api/exports/sales.csv?month=2026-11", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("書き出せません：%d %s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "filename*=UTF-8''"+url.PathEscape("売上_2026年11月.csv")) {
		t.Errorf("Content-Disposition = %q", cd)
	}
	rows := readCSV(t, rec)
	if strings.Join(rows[0], ",") != "月,商品コード,商品名,販売数,売上,仕入れの合計,粗利" {
		t.Errorf("見出し：%q", rows[0])
	}
	if len(rows) != len(want.Items)+1 || len(want.Items) != 2 {
		t.Fatalf("行の数：%d、画面は %d", len(rows), len(want.Items))
	}
	for i, it := range want.Items {
		row := rows[i+1]
		got := strings.Join(row[1:], "|")
		exp := strings.Join([]string{it.ProductCode, row[2], fmt.Sprint(it.Quantity), opt(it.Sales), opt(it.Cost), opt(it.GrossProfit)}, "|")
		if row[0] != "2026-11" || got != exp {
			t.Errorf("%d 行目が画面と違います：%q、画面 %+v", i+1, row, it)
		}
	}
	if rows[2][2] != "茶, 緑" || rows[2][4] != "" || rows[2][6] != "" || rows[2][5] != "1200" {
		t.Errorf("売値なしの行：%q", rows[2])
	}
}

func opt(p *int64) string {
	if p == nil {
		return ""
	}
	return fmt.Sprint(*p)
}

func TestExportMovements(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":20,"reorder_point":1}`)
	_, in := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":5,"note":"=1+1"}`, a.ID))
	_, out := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":3}`, a.ID))
	_, wrong := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":9}`, a.ID))
	_, fix := postCorrect(t, wrong.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":2}`, a.ID))
	_, edge := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":1}`, a.ID))
	_, dec := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"in","quantity":1}`, a.ID))
	setCreated(t, in.Movement.ID, "2026-11-12 18:30")
	setCreated(t, out.Movement.ID, "2026-11-13 09:00")
	setCreated(t, wrong.Movement.ID, "2026-11-14 10:00")
	setCreated(t, fix.Reversal.ID, "2026-11-14 10:05")
	setCreated(t, fix.Replacement.ID, "2026-11-14 10:05")
	setCreated(t, edge.Movement.ID, "2026-11-30 23:59")
	setCreated(t, dec.Movement.ID, "2026-12-01 00:30")

	rec := doRequest(t, http.MethodGet, "/api/exports/movements.csv?month=2026-11", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("書き出せません：%d %s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "filename*=UTF-8''"+url.PathEscape("入出荷_2026年11月.csv")) {
		t.Errorf("Content-Disposition = %q", cd)
	}
	rows := readCSV(t, rec)
	if strings.Join(rows[0], ",") != "記録した日時,営業日,種類,商品コード,商品名,数,記録後の在庫,訂正,メモ" {
		t.Errorf("見出し：%q", rows[0])
	}
	// 登録（今日）と 12/1 0:30 の記録は 11 月に入らない
	if len(rows) != 7 {
		t.Fatalf("行の数（見出し＋6）：%d %q", len(rows), rows)
	}
	r := rows[1:]
	if strings.Join(r[0], "|") != "2026-11-12 18:30||入荷|A|豆|5|25||'=1+1" {
		t.Errorf("入荷の行：%q", r[0])
	}
	if r[1][2] != "出荷" || r[1][5] != "-3" || r[1][6] != "22" {
		t.Errorf("出荷の行：%q", r[1])
	}
	if r[2][5] != "-9" || r[2][7] != "訂正済み" {
		t.Errorf("訂正された行：%q", r[2])
	}
	marks := r[3][7] + "/" + r[4][7]
	if marks != "訂正の取り消し/訂正後" && marks != "訂正後/訂正の取り消し" {
		t.Errorf("訂正の印：%q %q", r[3], r[4])
	}
	if r[5][0] != "2026-11-30 23:59" {
		t.Errorf("月の終わりの行：%q", r[5])
	}
}

func TestExport_記録のない月は見出しだけ(t *testing.T) {
	clearProducts(t)
	for _, path := range []string{"/api/exports/sales.csv?month=2001-01", "/api/exports/movements.csv?month=2001-01"} {
		rec := doRequest(t, http.MethodGet, path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s：%d %s", path, rec.Code, rec.Body.String())
		}
		if rows := readCSV(t, rec); len(rows) != 1 {
			t.Errorf("%s：見出しだけのはず %q", path, rows)
		}
	}
}

func TestExport_月の形がちがう(t *testing.T) {
	for _, base := range []string{"/api/exports/sales.csv", "/api/exports/movements.csv"} {
		for _, q := range []string{"", "?month=", "?month=2026-13", "?month=1999-12"} {
			rec := doRequest(t, http.MethodGet, base+q, "")
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "月は 2026-11 の形で指定してください") {
				t.Errorf("%s%s：%d %s", base, q, rec.Code, rec.Body.String())
			}
		}
	}
}

func TestExportMovements_ほかのお店は出ない(t *testing.T) {
	clearProducts(t)
	var pid, mid int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, stock, reorder_point) VALUES ($1, 'X', 'となり', 5, 1) RETURNING id`, otherShopID).Scan(&pid)
	testDB.QueryRow(`INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by) VALUES ($1, $2, 'out', 1, 4, $3) RETURNING id`, otherShopID, pid, testUserSub).Scan(&mid)
	setCreated(t, mid, "2026-11-05 12:00")
	rows := readCSV(t, doRequest(t, http.MethodGet, "/api/exports/movements.csv?month=2026-11", ""))
	if len(rows) != 1 {
		t.Errorf("となりのお店の記録が出ています：%q", rows)
	}
}

// 訂正後の記録をもう一度訂正すると、その行は「訂正後」と「訂正済み」の両方（画面と同じ。全体の点検の指摘）
func TestExportMovements_印が2つの行(t *testing.T) {
	clearProducts(t)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":20,"reorder_point":1}`)
	_, wrong := postMovement(t, fmt.Sprintf(`{"product_id":%d,"kind":"out","quantity":9}`, a.ID))
	_, fix1 := postCorrect(t, wrong.Movement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":5}`, a.ID))
	rec, fix2 := postCorrect(t, fix1.Replacement.ID, fmt.Sprintf(`{"cancel_only":false,"product_id":%d,"kind":"out","quantity":2}`, a.ID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("訂正後をもう一度訂正できません：%d %s", rec.Code, rec.Body.String())
	}
	for _, id := range []int64{wrong.Movement.ID, fix1.Reversal.ID, fix1.Replacement.ID, fix2.Reversal.ID, fix2.Replacement.ID} {
		setCreated(t, id, "2026-11-20 10:00")
	}
	rows := readCSV(t, doRequest(t, http.MethodGet, "/api/exports/movements.csv?month=2026-11", ""))
	found := false
	for _, r := range rows[1:] {
		if r[5] == "-5" {
			found = true
			if r[7] != "訂正後・訂正済み" {
				t.Errorf("訂正後をもう一度訂正した行の印：%q", r[7])
			}
		}
	}
	if !found {
		t.Fatalf("数 -5 の行がありません：%q", rows)
	}
}
