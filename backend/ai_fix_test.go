package main

// AI 機能の最終点検の指摘（2026-12-04）を確かめるテスト。本物の Claude は呼ばない

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// 遅いにせもの（d だけ待ってから答える。ctx が取り消されたら失敗）
type slowAdvisor struct{ d time.Duration }

func (s slowAdvisor) Advise(ctx context.Context, in adviceIn) (adviceOut, aiUsage, error) {
	select {
	case <-time.After(s.d):
		return newFakeAdvisor().Advise(ctx, in)
	case <-ctx.Done():
		return adviceOut{}, aiUsage{Model: "fake"}, fmt.Errorf("%w: canceled", errAIFailed)
	}
}

// 知らない商品の番号だけを返すにせもの
type unknownOnlyAdvisor struct{}

func (unknownOnlyAdvisor) Advise(context.Context, adviceIn) (adviceOut, aiUsage, error) {
	return adviceOut{Items: []adviceItem{{ProductID: 999999, Causes: []adviceCause{{Title: "x"}}}}}, aiUsage{Model: "fake", InputTokens: 10, OutputTokens: 5}, nil
}

// C1：サーバーの書き込みの時間切れ（本番は 10 秒）より AI が遅くても、答えが届く
func TestAdviceFix_書き込みの時間切れより遅いAI(t *testing.T) {
	clearProducts(t)
	stID, _ := makeDiffStocktake(t, "豆")
	srv := httptest.NewUnstartedServer(newHandler(testDB, adviceConfig(slowAdvisor{1500 * time.Millisecond}), devAuth{sub: testUserSub}, devShop(testShopID)))
	srv.Config.WriteTimeout = time.Second
	srv.Start()
	defer srv.Close()
	res, err := http.Post(fmt.Sprintf("%s/api/stocktakes/%d/advice", srv.URL, stID), "application/json", nil)
	if err != nil {
		t.Fatalf("応答が届かない：%v", err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusCreated || !strings.Contains(string(b), "出荷の記録漏れ") {
		t.Errorf("201 と答えが届くはず：%d %s", res.StatusCode, b)
	}
}

// I1：ブラウザが途中で接続を切っても、答えと使用量は残る
func TestAdviceFix_接続が切れても記録する(t *testing.T) {
	clearProducts(t)
	stID, _ := makeDiffStocktake(t, "豆")
	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID), nil).WithContext(ctx)
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	newHandler(testDB, adviceConfig(slowAdvisor{600 * time.Millisecond}), devAuth{sub: testUserSub}, devShop(testShopID)).ServeHTTP(httptest.NewRecorder(), req)
	if countRows(t, "stocktake_advices") != 1 || countRows(t, "ai_usages WHERE succeeded") != 1 {
		t.Errorf("接続が切れても、答えと使用量は残るはず：答え %d・使用量 %d", countRows(t, "stocktake_advices"), countRows(t, "ai_usages"))
	}
}

// I2：同じお店で AI に聞いている間の次の呼び出しは、待たずにすぐ断る
func TestAdviceFix_聞いている間はすぐ断る(t *testing.T) {
	clearProducts(t)
	stID, _ := makeDiffStocktake(t, "豆")
	cfg := adviceConfig(slowAdvisor{800 * time.Millisecond})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	}()
	time.Sleep(200 * time.Millisecond)
	start := time.Now()
	rec := doAdvice(t, cfg, http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	waited := time.Since(start)
	wg.Wait()
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "ほかの画面で AI に聞いています。少し待ってからもう一度押してください") {
		t.Errorf("409 のはず：%d %s", rec.Code, rec.Body.String())
	}
	if waited > 400*time.Millisecond {
		t.Errorf("待たずに断るはず：%v", waited)
	}
}

// I5：知らない商品の番号だけの答えは 502、使用量は失敗として残る
func TestAdviceFix_知らない番号だけ(t *testing.T) {
	clearProducts(t)
	stID, _ := makeDiffStocktake(t, "豆")
	rec := doAdvice(t, adviceConfig(unknownOnlyAdvisor{}), http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	if rec.Code != http.StatusBadGateway || countRows(t, "stocktake_advices") != 0 || countRows(t, "ai_usages WHERE NOT succeeded") != 1 {
		t.Errorf("502・答えなし・失敗の使用量：%d %s", rec.Code, rec.Body.String())
	}
}

// I5：時間切れは 502（回数は減らない）
func TestAdviceFix_時間切れ(t *testing.T) {
	clearProducts(t)
	old := adviceTimeout
	adviceTimeout = 100 * time.Millisecond
	defer func() { adviceTimeout = old }()
	stID, _ := makeDiffStocktake(t, "豆")
	rec := doAdvice(t, adviceConfig(slowAdvisor{time.Second}), http.MethodPost, fmt.Sprintf("/api/stocktakes/%d/advice", stID))
	if rec.Code != http.StatusBadGateway || countRows(t, "stocktake_advices") != 0 || countRows(t, "ai_usages WHERE NOT succeeded") != 1 {
		t.Errorf("時間切れは 502：%d %s", rec.Code, rec.Body.String())
	}
}

// 本物の部品（claudeAdvisor）を、にせの Anthropic のサーバーにつないで確かめる
func fakeAnthropic(t *testing.T, status int, stopReason, text string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status != http.StatusOK {
			w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"x"}}`))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-haiku-5-5",
			"content":     []map[string]any{{"type": "text", "text": text}},
			"stop_reason": stopReason, "usage": map[string]any{"input_tokens": 1000, "output_tokens": 200},
		})
	}))
}

func TestClaudeAdvisor_失敗の種類と使用量(t *testing.T) {
	in := adviceIn{Lines: []adviceLineIn{{ProductID: 1, Name: "豆", Diff: -2}}}
	good := `{"summary":"s","items":[{"product_id":1,"causes":[{"title":"出荷の記録漏れ","reason":"r","check":"c"}]}]}`
	cases := []struct {
		name, kind       string
		status           int
		stop, text       string
		wantErr          bool
		minInput, minOut int
	}{
		{"うまくいく", "", 200, "end_turn", good, false, 1000, 200},
		{"断った", "refusal", 200, "refusal", "", true, 1000, 200},
		{"途中で切れた", "max_tokens", 200, "max_tokens", `{"summary":`, true, 1000, 200},
		{"JSON が壊れている", "bad_json", 200, "end_turn", "これは JSON ではない", true, 1000, 200},
		// API のエラーは使用量が分からないので、多めの見積もり（入力は文字数、出力は max_tokens）を返す
		{"API のエラー", "api", 400, "", "", true, 100, 4000},
	}
	for _, c := range cases {
		srv := fakeAnthropic(t, c.status, c.stop, c.text)
		a := newClaudeAdvisorWithBaseURL("test-key", "claude-haiku-5-5", srv.URL)
		out, u, err := a.Advise(context.Background(), in)
		srv.Close()
		if (err != nil) != c.wantErr {
			t.Errorf("%s：err %v", c.name, err)
			continue
		}
		if c.wantErr && (!errors.Is(err, errAIFailed) || !strings.Contains(err.Error(), c.kind)) {
			t.Errorf("%s：失敗の種類 %q が入っていない：%v", c.name, c.kind, err)
		}
		if !c.wantErr && (len(out.Items) != 1 || out.Items[0].Causes[0].Title != "出荷の記録漏れ") {
			t.Errorf("%s：答え %+v", c.name, out)
		}
		if u.InputTokens < c.minInput || u.OutputTokens < c.minOut {
			t.Errorf("%s：使用量 %+v", c.name, u)
		}
	}
}
