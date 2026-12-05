package main

// 商品の絵（見た目の 2 回目。2026-12-05）
// 画面の frontend/src/productIcons.ts と同じ値。絵を足すときは両方と frontend/public/icons/products/ に足す

import "strings"

var productIcons = []string{"blend", "decaf", "hojicha", "giftbox", "filter", "sweets"}

// 絵の値を確かめる。前後の空白を取り、空は nil（絵なし）。決まった値でなければ f に理由を入れる
func checkIcon(f map[string]string, v *string) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil
	}
	for _, k := range productIcons {
		if s == k {
			return &s
		}
	}
	f["icon"] = "絵は一覧の中から選んでください"
	return nil
}
