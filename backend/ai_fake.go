package main

// にせものの AI（テストと e2e で使う。本物の Claude を呼ばず、お金もかからない）
// AUTH_MODE=dev で AI_FAKE=1 のときだけ使う（本番では使えない）

import (
	"context"
	"strings"
)

type fakeAdvisor struct{}

func newFakeAdvisor() stocktakeAdvisor { return fakeAdvisor{} }

func (fakeAdvisor) Advise(_ context.Context, in adviceIn) (adviceOut, aiUsage, error) {
	u := aiUsage{Model: "fake", InputTokens: 100 * len(in.Lines), OutputTokens: 50 * len(in.Lines)}
	out := adviceOut{Summary: "記録の漏れがないかを先に確かめてください（にせものの AI の答え）", Items: []adviceItem{}}
	for _, l := range in.Lines {
		// 商品名に「AI失敗」が入っていたら、失敗したことにする（失敗の流れを確かめるため）
		if strings.Contains(l.Name, "AI失敗") {
			return adviceOut{}, u, errAIFailed
		}
		title := "出荷の記録漏れ"
		if l.Diff > 0 {
			title = "入荷の数え間違い"
		}
		out.Items = append(out.Items, adviceItem{ProductID: l.ProductID, Causes: []adviceCause{{
			Title:  title,
			Reason: l.Name + "のズレ（" + signedText(l.Diff) + "）に近い数の記録が見当たりません。",
			Check:  "棚卸しの前の 1 週間の、レジの日報と入出荷の記録を見比べてください。",
		}}})
	}
	return out, u, nil
}

func signedText(n int) string {
	if n > 0 {
		return "+" + itoa(n)
	}
	return itoa(n)
}
