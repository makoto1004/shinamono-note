package main

// 毎朝のメール通知（2026-12-13）：残り少ない商品のメールの件名と本文を作る。
// DB も送信も使わない（決まった入力から決まった文を返す）。改行は "\n"。CRLF にするのは送る所（notify_send.go）。

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// 仕入れ先が空のときの見出し（発注書の画面と同じ言葉）
const unregisteredSupplier = "仕入れ先が未登録"

// メールに載せる商品 1 つ
type lowStockItem struct {
	Code, Name, Supplier string
	Stock, ReorderPoint  int
}

// メールを作るのに要るもの
type lowStockMail struct {
	ShopName     string
	Items        []lowStockItem // まだ発注していない、残り少ない商品
	WaitingCount int            // 発注済みで入荷を待っている商品の数
	AppURL       string         // アプリの URL（末尾の / はあってもなくてもよい）
	Now          time.Time      // 送る時刻（件名の日付は日本時間）
}

// 改行が入った名前でもメールの 1 行が崩れないよう、改行を空白にする
var oneLine = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ")

func buildLowStockMail(m lowStockMail) (subject, body string) {
	day := m.Now.In(jst)
	subject = fmt.Sprintf("【しなものノート】残り少ない商品が %d 件あります（%d/%d）", len(m.Items), int(day.Month()), day.Day())

	// 仕入れ先ごとにまとめる（前後の空白を取る・空なら未登録で最後・中は商品コードの順）
	groups := map[string][]lowStockItem{}
	for _, it := range m.Items {
		s := strings.TrimSpace(oneLine.Replace(it.Supplier))
		groups[s] = append(groups[s], it)
	}
	names := make([]string, 0, len(groups))
	for s := range groups {
		if s != "" {
			names = append(names, s)
		}
	}
	sort.Strings(names)
	if _, ok := groups[""]; ok {
		names = append(names, "")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s さま\n\nまだ発注していない、残り少ない商品です。\n\n", oneLine.Replace(m.ShopName))
	for _, s := range names {
		items := groups[s]
		sort.SliceStable(items, func(i, j int) bool { return items[i].Code < items[j].Code })
		title := s
		if title == "" {
			title = unregisteredSupplier
		}
		fmt.Fprintf(&b, "■ %s\n", title)
		for _, it := range items {
			fmt.Fprintf(&b, "・%s（%s）　在庫 %d ／ 発注点 %d\n", oneLine.Replace(it.Name), oneLine.Replace(it.Code), it.Stock, it.ReorderPoint)
		}
	}
	fmt.Fprintf(&b, "\n入荷待ち（発注済み）：%d 件\n\n", m.WaitingCount)
	fmt.Fprintf(&b, "発注書を作る：%s/orders\n", strings.TrimRight(m.AppURL, "/"))
	return subject, b.String()
}
