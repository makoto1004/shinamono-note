package main

import (
	"strings"
	"testing"
	"time"
)

// 設計書（docs/superpowers/specs/2026-12-13-low-stock-mail-design.md）の見本と同じ入力
func sampleLowStockMail() lowStockMail {
	return lowStockMail{
		ShopName: "みどりの小店",
		Items: []lowStockItem{
			{Code: "GD-101", Name: "ドリップバッグ用ギフト箱", Supplier: "", Stock: 0, ReorderPoint: 5},
			{Code: "TE-012", Name: "玄米茶ティーバッグ 10包", Supplier: "山なみ茶園 ", Stock: 1, ReorderPoint: 5},
			{Code: "TE-011", Name: "煎茶ティーバッグ 10包", Supplier: "山なみ茶園", Stock: 2, ReorderPoint: 6},
		},
		WaitingCount: 2,
		AppURL:       "https://shinamono.mise-register.com/",
		Now:          time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC), // cron は世界標準時の 22:00 に動く
	}
}

func TestBuildLowStockMailMatchesSample(t *testing.T) {
	subject, body := buildLowStockMail(sampleLowStockMail())
	if want := "【しなものノート】残り少ない商品が 3 件あります（12/14）"; subject != want {
		t.Errorf("件名：\n got %q\nwant %q", subject, want)
	}
	want := strings.Join([]string{
		"みどりの小店 さま",
		"",
		"まだ発注していない、残り少ない商品です。",
		"",
		"■ 山なみ茶園",
		"・煎茶ティーバッグ 10包（TE-011）　在庫 2 ／ 発注点 6",
		"・玄米茶ティーバッグ 10包（TE-012）　在庫 1 ／ 発注点 5",
		"■ 仕入れ先が未登録",
		"・ドリップバッグ用ギフト箱（GD-101）　在庫 0 ／ 発注点 5",
		"",
		"入荷待ち（発注済み）：2 件",
		"",
		"発注書を作る：https://shinamono.mise-register.com/orders",
		"",
	}, "\n")
	if body != want {
		t.Errorf("本文：\n got %q\nwant %q", body, want)
	}
}

func TestBuildLowStockMailBlankSupplierGoesLast(t *testing.T) {
	m := sampleLowStockMail()
	m.Items = []lowStockItem{
		{Code: "A", Name: "空白だけ", Supplier: "  ", Stock: 0, ReorderPoint: 1},
		{Code: "B", Name: "茶", Supplier: "B社", Stock: 0, ReorderPoint: 1},
	}
	_, body := buildLowStockMail(m)
	b, u := strings.Index(body, "■ B社"), strings.Index(body, "■ "+unregisteredSupplier)
	if b < 0 || u < 0 || u < b {
		t.Errorf("空白だけの仕入れ先は未登録として最後に来るはず：\n%s", body)
	}
}

func TestBuildLowStockMailOrder(t *testing.T) {
	m := sampleLowStockMail()
	m.Items = []lowStockItem{
		{Code: "Z-2", Name: "B の 2", Supplier: "B社", Stock: 0, ReorderPoint: 1},
		{Code: "Z-1", Name: "B の 1", Supplier: "B社", Stock: 0, ReorderPoint: 1},
		{Code: "Y-1", Name: "A の 1", Supplier: "A社", Stock: 0, ReorderPoint: 1},
	}
	_, body := buildLowStockMail(m)
	order := []string{"■ A社", "A の 1", "■ B社", "B の 1", "B の 2"}
	last := -1
	for _, s := range order {
		i := strings.Index(body, s)
		if i <= last {
			t.Fatalf("%q の位置がおかしい：\n%s", s, body)
		}
		last = i
	}
}

func TestBuildLowStockMailNewlineInName(t *testing.T) {
	m := sampleLowStockMail()
	m.Items = []lowStockItem{{Code: "A", Name: "豆\r\n深煎り", Supplier: "A\n社", Stock: 0, ReorderPoint: 1}}
	_, body := buildLowStockMail(m)
	if !strings.Contains(body, "・豆 深煎り（A）") || !strings.Contains(body, "■ A 社") {
		t.Errorf("改行は空白にするはず：\n%q", body)
	}
	if strings.Contains(body, "\r") {
		t.Errorf("本文に \\r が残っている：%q", body)
	}
}
