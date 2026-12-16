package main

// 棚卸しのズレの原因を AI に聞く API（POST /api/stocktakes/{id}/advice）のテスト。にせものの AI を使う

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// 受け取った入力を覚えておく AI（中身はにせもの）
type recordingAdvisor struct {
	mu   sync.Mutex
	last adviceIn
	n    int
}

func (a *recordingAdvisor) Advise(ctx context.Context, in adviceIn) (adviceOut, aiUsage, error) {
	a.mu.Lock()
	a.last, a.n = in, a.n+1
	a.mu.Unlock()
	return newFakeAdvisor().Advise(ctx, in)
}

func adviceConfig(adv stocktakeAdvisor) config {
	c := testConfig()
	c.Advisor = adv
	c.AIModel = "claude-haiku-5-5"
	c.AILimitPerStocktake, c.AILimitPerMonth = 3, 20
	c.AIMonthlyCapYen, c.AIYenPerUSD = 500, 150
	return c
}

func doAdvice(t *testing.T, cfg config, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	newHandler(testDB, cfg, devAuth{sub: testUserSub}, devShop(testShopID)).ServeHTTP(rec, req)
	return rec
}

// 商品コードが重ならないように数える
var adviceSeq int

// ズレのある回を作る（i 番目の商品は在庫 50 から i+1 個減る・仕入れ価格は 100×(i+1)）
func makeDiffStocktake(t *testing.T, names ...string) (int64, []productJSON) {
	t.Helper()
	ps := []productJSON{}
	items := []string{}
	for i, n := range names {
		adviceSeq++
		p := createProduct(t, fmt.Sprintf(`{"code":"P%03d","name":%q,"initial_stock":50,"reorder_point":1,"cost_price":%d}`, adviceSeq, n, 100*(i+1)))
		ps = append(ps, p)
		items = append(items, fmt.Sprintf(`{"product_id":%d,"book_stock":50,"counted":%d}`, p.ID, 50-(i+1)))
	}
	code, r, body := postStocktake(t, `{"items":[`+strings.Join(items, ",")+`]}`)
	if code != http.StatusCreated {
		t.Fatalf("棚卸しを作れません：%d %s", code, body)
	}
	return r.ID, ps
}

type adviceDetail struct {
	Advices []struct {
		ID           int64  `json:"id"`
		Summary      string `json:"summary"`
		OmittedCount int    `json:"omitted_count"`
		Items        []struct {
			ProductID int64 `json:"product_id"`
			Causes    []struct {
				Title    string `json:"title"`
				Repeated bool   `json:"repeated"`
			} `json:"causes"`
		} `json:"items"`
	} `json:"advices"`
	PreviousAdvices []struct {
		ProductID   int64    `json:"product_id"`
		StocktakeID int64    `json:"stocktake_id"`
		Titles      []string `json:"titles"`
	} `json:"previous_advices"`
	AdviceRemaining struct {
		Stocktake int `json:"stocktake"`
		Month     int `json:"month"`
	} `json:"advice_remaining"`
}

func getAdviceDetail(t *testing.T, cfg config, stID int64) adviceDetail {
	t.Helper()
	rec := doAdvice(t, cfg, http.MethodGet, fmt.Sprintf("/api/stocktakes/%d", stID))
	var d adviceDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestAdvice_答えを保存して返す(t *testing.T) {
	clearProducts(t)
	cfg := adviceConfig(newFakeAdvisor())
	stID, _ := makeDiffStocktake(t, "豆", "茶")
	rec := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), "出荷の記録漏れ") {
		t.Fatalf("201 で答えが返るはず：%d %s", rec.Code, rec.Body.String())
	}
	d := getAdviceDetail(t, cfg, stID)
	if len(d.Advices) != 1 || len(d.Advices[0].Items) != 2 {
		t.Errorf("詳細に答えが出るはず：%+v", d.Advices)
	}
	if d.AdviceRemaining.Stocktake != 2 || d.AdviceRemaining.Month != 19 {
		t.Errorf("残り回数：%+v", d.AdviceRemaining)
	}
	if countRows(t, "ai_usages WHERE succeeded") != 1 {
		t.Errorf("使用量に成功の 1 行")
	}
}

func TestAdvice_上限(t *testing.T) {
	clearProducts(t)
	cfg := adviceConfig(newFakeAdvisor())
	st1, _ := makeDiffStocktake(t, "豆")
	for i := 0; i < 3; i++ {
		if rec := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", st1)); rec.Code != http.StatusCreated {
			t.Fatalf("%d 回目：%d", i+1, rec.Code)
		}
	}
	rec := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", st1))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "この棚卸しで AI に聞けるのは 3 回までです") {
		t.Errorf("4 回目は 429：%d %s", rec.Code, rec.Body.String())
	}
	cfg.AILimitPerMonth = 4
	st2, _ := makeDiffStocktake(t, "茶")
	doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", st2))
	rec = doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", st2))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "今月 AI に聞けるのは 4 回までです") {
		t.Errorf("月の上限は 429：%d %s", rec.Code, rec.Body.String())
	}
}

func TestAdvice_同時に押しても上限を超えない(t *testing.T) {
	clearProducts(t)
	cfg := adviceConfig(newFakeAdvisor())
	cfg.AILimitPerStocktake = 1
	stID, _ := makeDiffStocktake(t, "豆")
	var wg sync.WaitGroup
	codes := make([]int, 5)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID)).Code
		}(i)
	}
	wg.Wait()
	created := 0
	for _, c := range codes {
		if c == http.StatusCreated {
			created++
		}
	}
	if created != 1 || countRows(t, "stocktake_advices") != 1 {
		t.Errorf("201 は 1 本だけ：%v", codes)
	}
}

func TestAdvice_AIの失敗(t *testing.T) {
	clearProducts(t)
	cfg := adviceConfig(newFakeAdvisor())
	stID, _ := makeDiffStocktake(t, "AI失敗の豆")
	rec := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "AI が答えられませんでした。少し待ってからもう一度押してください") {
		t.Fatalf("502：%d %s", rec.Code, rec.Body.String())
	}
	if countRows(t, "stocktake_advices") != 0 || countRows(t, "ai_usages WHERE NOT succeeded") != 1 {
		t.Errorf("答えは残さず、使用量は失敗として残す")
	}
	if d := getAdviceDetail(t, cfg, stID); d.AdviceRemaining.Stocktake != 3 {
		t.Errorf("回数は減らない：%+v", d.AdviceRemaining)
	}
}

func TestAdvice_ズレのない回ほかのお店キーなし料金の上限(t *testing.T) {
	clearProducts(t)
	cfg := adviceConfig(newFakeAdvisor())
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":5,"reorder_point":1}`)
	_, zero, _ := postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":5,"counted":5}]}`, p.ID))
	if rec := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", zero.ID)); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "ズレのない棚卸しには使えません") {
		t.Errorf("ズレのない回は 422：%d %s", rec.Code, rec.Body.String())
	}
	var other int64
	testDB.QueryRow(`INSERT INTO stocktakes (shop_id, business_date, counted_count, diff_count, loss_total, missing_cost_count, created_by)
		VALUES ($1, '2026-11-30', 1, 1, 0, 0, $2) RETURNING id`, otherShopID, testUserSub).Scan(&other)
	if rec := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", other)); rec.Code != http.StatusNotFound {
		t.Errorf("ほかのお店は 404：%d", rec.Code)
	}
	stID, _ := makeDiffStocktake(t, "茶")
	noKey := adviceConfig(nil)
	if rec := doAdvice(t, noKey, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID)); rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "AI の機能は今使えません") {
		t.Errorf("キーなしは 503：%d %s", rec.Code, rec.Body.String())
	}
	testDB.Exec(`INSERT INTO ai_usages (shop_id, feature, model, input_tokens, output_tokens, cost_yen, succeeded) VALUES ($1, 'stocktake_advice', 'm', 0, 0, 500, true)`, otherShopID)
	rec := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "今月の AI の機能の上限に達しました") {
		t.Errorf("アプリ全体の料金の上限で 503：%d %s", rec.Code, rec.Body.String())
	}
}

func TestAdvice_渡すのは20商品まで(t *testing.T) {
	clearProducts(t)
	rec := &recordingAdvisor{}
	cfg := adviceConfig(rec)
	names := make([]string, 25)
	for i := range names {
		names[i] = fmt.Sprintf("品%02d", i+1)
	}
	stID, ps := makeDiffStocktake(t, names...)
	res := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	if res.Code != http.StatusCreated || len(rec.last.Lines) != 20 {
		t.Fatalf("20 商品だけ渡す：%d %d", res.Code, len(rec.last.Lines))
	}
	// ズレの金額（ズレ × 仕入れ価格）の大きい順：最後の商品（ズレ −25・単価 2500）が先頭
	if rec.last.Lines[0].ProductID != ps[24].ID {
		t.Errorf("金額の大きい順でない：%d", rec.last.Lines[0].ProductID)
	}
	if !strings.Contains(res.Body.String(), `"omitted_count":5`) {
		t.Errorf("渡さなかった数 5：%s", res.Body.String())
	}
}

func TestAdvice_前の回の答え(t *testing.T) {
	clearProducts(t)
	rec := &recordingAdvisor{}
	cfg := adviceConfig(rec)
	a := createProduct(t, `{"code":"A","name":"豆","initial_stock":20,"reorder_point":1,"cost_price":100}`)
	b := createProduct(t, `{"code":"B","name":"茶","initial_stock":20,"reorder_point":1}`)
	_, st1, _ := postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":20,"counted":18}]}`, a.ID))
	doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", st1.ID))
	// 回 2：A はズレなし（B だけズレ）
	_, st2, _ := postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":18,"counted":18},{"product_id":%d,"book_stock":20,"counted":19}]}`, a.ID, b.ID))
	doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", st2.ID))
	// 回 3：A にまたズレ → 前の答えは回 1 の A
	_, st3, _ := postStocktake(t, fmt.Sprintf(`{"items":[{"product_id":%d,"book_stock":18,"counted":16}]}`, a.ID))
	res := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", st3.ID))
	if res.Code != http.StatusCreated {
		t.Fatalf("%d %s", res.Code, res.Body.String())
	}
	if len(rec.last.Lines) != 1 || strings.Join(rec.last.Lines[0].PreviousTitles, ",") != "出荷の記録漏れ" {
		t.Errorf("AI に前の回の title を渡す：%+v", rec.last.Lines)
	}
	d := getAdviceDetail(t, cfg, st3.ID)
	if len(d.PreviousAdvices) != 1 || d.PreviousAdvices[0].StocktakeID != st1.ID || d.PreviousAdvices[0].ProductID != a.ID {
		t.Errorf("詳細の先月の答えは回 1 の A：%+v", d.PreviousAdvices)
	}
	if len(d.Advices) != 1 || !d.Advices[0].Items[0].Causes[0].Repeated {
		t.Errorf("同じ title は repeated：%+v", d.Advices)
	}
}

func TestAdvice_ほかのお店のデータを渡さない(t *testing.T) {
	clearProducts(t)
	rec := &recordingAdvisor{}
	cfg := adviceConfig(rec)
	stID, ps := makeDiffStocktake(t, "豆")
	var pid int64
	testDB.QueryRow(`INSERT INTO products (shop_id, code, name, stock, reorder_point) VALUES ($1, 'P01', 'となりの豆', 5, 1) RETURNING id`, otherShopID).Scan(&pid)
	testDB.Exec(`INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, created_by) VALUES ($1, $2, 'out', 1, 4, 'となりのメモ', $3)`, otherShopID, pid, testUserSub)
	doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	for _, l := range rec.last.Lines {
		if l.ProductID != ps[0].ID {
			t.Errorf("ほかのお店の商品が入っている：%+v", l)
		}
		for _, m := range l.Moves {
			if strings.Contains(m.Note, "となり") {
				t.Errorf("ほかのお店の記録が入っている：%+v", m)
			}
		}
	}
	if len(rec.last.Lines) == 0 || len(rec.last.Lines[0].Moves) == 0 {
		t.Errorf("この店の記録（登録・棚卸し）は渡す：%+v", rec.last.Lines)
	}
}
