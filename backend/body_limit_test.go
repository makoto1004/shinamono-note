package main

// 送れる中身の大きさの上限のテスト（2026-12-24）
// 棚卸しは 2,000 件まで送れる約束（limits.go）なので、原因のメモつきの 2,000 件が通ること。
// 上限を超えたときは 413 と、何をすればよいか分かる文を返すこと

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// 商品を n 件、DB に直接入れる（HTTP で 1 件ずつ作ると時間がかかるため）。番号を小さい順に返す
func insertProducts(t *testing.T, n int) []int64 {
	t.Helper()
	rows, err := testDB.Query(`
		INSERT INTO products (shop_id, code, name, stock, reorder_point)
		SELECT $1, 'P' || lpad(g::text, 5, '0'), '商品' || g, 5, 1 FROM generate_series(1, $2) AS g
		RETURNING id`, testShopID, n)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestStocktake_上限の2000件を長いメモつきで確定できる(t *testing.T) {
	clearProducts(t)
	ids := insertProducts(t, stocktakeMaxItems)
	note := strings.Repeat("あ", maxCountNoteLen) // 原因のメモを上限いっぱいに（1 件 300 バイト）
	var b strings.Builder
	b.WriteString(`{"business_date":null,"note":"12月末","items":[`)
	for i, id := range ids {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"product_id":%d,"book_stock":5,"counted":4,"note":%q}`, id, note)
	}
	b.WriteString("]}")
	if b.Len() <= 64<<10 {
		t.Fatalf("前の上限（64KB）を超える大きさで試すこと：%d バイト", b.Len())
	}

	code, r, body := postStocktake(t, b.String())
	if code != http.StatusCreated {
		t.Fatalf("確定できません：%d %.300s", code, body)
	}
	if r.CountedCount != stocktakeMaxItems || r.DiffCount != stocktakeMaxItems {
		t.Errorf("数えた %d 件・ズレ %d 件", r.CountedCount, r.DiffCount)
	}
}

func TestStocktake_大きすぎると413と分ける案内(t *testing.T) {
	clearProducts(t)
	body := `{"items":[` + strings.Repeat(" ", stocktakeMaxBodyBytes+1) + `]}`
	rec := doRequest(t, http.MethodPost, "/api/stocktakes", body)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("413 になりません：%d %.300s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), "分けて")
}

func TestMovement_ほかの書き込みは64KBのまま(t *testing.T) {
	clearProducts(t)
	body := `{"kind":"in","quantity":1,"note":"` + strings.Repeat("a", 64<<10) + `"}`
	rec := doRequest(t, http.MethodPost, "/api/stock-movements", body)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("413 になりません：%d %.300s", rec.Code, rec.Body.String())
	}
}
