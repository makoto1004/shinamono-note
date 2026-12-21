package main

// 棚卸しのズレの原因を AI に聞く（POST /api/stocktakes/{id}/advice。2026-12-04。Issue #1）
// 順番：回を読む → ズレなしは 422 → AI がなければ 503 → 今月のアプリ全体の料金が上限なら 503
// → お店ごとのロックを取って回数を数える（上限は 429）→ AI に聞く（60 秒まで）→ 使用量を記録 → 答えを確かめて保存

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"
)

const (
	adviceMaxLines = 20   // 1 回に渡す商品の数
	adviceMoveDays = 60   // 渡す入出荷の記録の日数（棚卸しの日の前）
	adviceMoveMax  = 50   // 1 商品あたりの記録の数
	adviceLockKey  = 4242 // お店ごとのロック（pg_try_advisory_xact_lock の 1 つ目の数）
)

// やり直しを含めた AI の全体の時間（テストで短くするため変数にしている）
var adviceTimeout = 60 * time.Second

// 保存する答え（確かめたあと）
type storedAdvice struct {
	Summary      string       `json:"summary"`
	Items        []adviceItem `json:"items"`
	OmittedCount int          `json:"omitted_count"`
}

type adviceCauseJSON struct {
	Title    string `json:"title"`
	Reason   string `json:"reason"`
	Check    string `json:"check"`
	Repeated bool   `json:"repeated"` // 前の回の同じ商品の答えに、同じ title があった
}

type adviceItemJSON struct {
	ProductID   int64             `json:"product_id"`
	ProductCode string            `json:"product_code"`
	ProductName string            `json:"product_name"`
	Causes      []adviceCauseJSON `json:"causes"`
}

type adviceJSON struct {
	ID           int64            `json:"id"`
	Model        string           `json:"model"`
	CreatedAt    time.Time        `json:"created_at"`
	Summary      string           `json:"summary"`
	Items        []adviceItemJSON `json:"items"`
	OmittedCount int              `json:"omitted_count"`
}

type previousAdviceJSON struct {
	ProductID    int64     `json:"product_id"`
	StocktakeID  int64     `json:"stocktake_id"`
	BusinessDate string    `json:"business_date"`
	CreatedAt    time.Time `json:"created_at"`
	Titles       []string  `json:"titles"`
}

type adviceRemainingJSON struct {
	Stocktake int `json:"stocktake"`
	Month     int `json:"month"`
}

// 日本時間の今月の 1 日 0:00
func jstMonthStart(now time.Time) time.Time {
	y, m, _ := now.In(jst).Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, jst)
}

// 商品ごとに、この回より前の棚卸しで、その商品に AI の答えがあるいちばん新しい回の、いちばん新しい答え
func previousAdvices(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, shopID int64, before time.Time, productIDs map[int64]bool) (map[int64]previousAdviceJSON, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.stocktake_id, s.business_date::text, a.created_at, a.advice
		  FROM stocktake_advices a
		  JOIN stocktakes s ON s.id = a.stocktake_id AND s.shop_id = a.shop_id
		 WHERE a.shop_id = $1 AND s.created_at < $2
		 ORDER BY s.created_at DESC, s.id DESC, a.created_at DESC, a.id DESC
		 LIMIT 200`, shopID, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := map[int64]previousAdviceJSON{}
	for rows.Next() {
		var p previousAdviceJSON
		var raw []byte
		if err := rows.Scan(&p.StocktakeID, &p.BusinessDate, &p.CreatedAt, &raw); err != nil {
			return nil, err
		}
		var st storedAdvice
		if err := json.Unmarshal(raw, &st); err != nil {
			continue
		}
		for _, it := range st.Items {
			if !productIDs[it.ProductID] {
				continue
			}
			if _, done := res[it.ProductID]; done {
				continue
			}
			titles := []string{}
			for _, c := range it.Causes {
				titles = append(titles, c.Title)
			}
			// 引数の q（DB）と重ならない名前にする。p（その回の情報）を写して商品ごとに埋める
			found := p
			found.ProductID, found.Titles = it.ProductID, titles
			res[it.ProductID] = found
		}
	}
	return res, rows.Err()
}

// 画面に出す商品の名札（商品コードと商品名）
type productLabel struct{ Code, Name string }

// 保存した答えを、画面に出す形にする（商品コード・名前、先月と同じ title の印）
func toAdviceJSON(id int64, model string, at time.Time, st storedAdvice, names map[int64]productLabel, prev map[int64]previousAdviceJSON) adviceJSON {
	out := adviceJSON{ID: id, Model: model, CreatedAt: at, Summary: st.Summary, OmittedCount: st.OmittedCount, Items: []adviceItemJSON{}}
	for _, it := range st.Items {
		before := map[string]bool{}
		for _, t := range prev[it.ProductID].Titles {
			before[t] = true
		}
		item := adviceItemJSON{ProductID: it.ProductID, ProductCode: names[it.ProductID].Code, ProductName: names[it.ProductID].Name, Causes: []adviceCauseJSON{}}
		for _, c := range it.Causes {
			item.Causes = append(item.Causes, adviceCauseJSON{Title: c.Title, Reason: c.Reason, Check: c.Check, Repeated: before[c.Title]})
		}
		out.Items = append(out.Items, item)
	}
	return out
}

// 詳細に足す：その回の答え（新しい順）・前の回の答え・残りの回数
func (h *movementHandler) loadAdvices(ctx context.Context, shopID int64, st stocktakeJSON) ([]adviceJSON, []previousAdviceJSON, adviceRemainingJSON, error) {
	names := map[int64]productLabel{}
	ids := map[int64]bool{}
	for _, l := range st.Lines {
		names[l.ProductID] = productLabel{Code: l.ProductCode, Name: l.ProductName}
		ids[l.ProductID] = true
	}
	prev, err := previousAdvices(ctx, h.db, shopID, st.CreatedAt, ids)
	if err != nil {
		return nil, nil, adviceRemainingJSON{}, err
	}
	rows, err := h.db.QueryContext(ctx, `
		SELECT id, model, created_at, advice FROM stocktake_advices
		 WHERE stocktake_id = $1 AND shop_id = $2 ORDER BY created_at DESC, id DESC`, st.ID, shopID)
	if err != nil {
		return nil, nil, adviceRemainingJSON{}, err
	}
	defer rows.Close()
	advices := []adviceJSON{}
	for rows.Next() {
		var id int64
		var model string
		var at time.Time
		var raw []byte
		if err := rows.Scan(&id, &model, &at, &raw); err != nil {
			return nil, nil, adviceRemainingJSON{}, err
		}
		var s storedAdvice
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, nil, adviceRemainingJSON{}, err
		}
		advices = append(advices, toAdviceJSON(id, model, at, s, names, prev))
	}
	if err := rows.Err(); err != nil {
		return nil, nil, adviceRemainingJSON{}, err
	}
	var month int
	if err := h.db.QueryRowContext(ctx, `SELECT count(*) FROM stocktake_advices WHERE shop_id = $1 AND created_at >= $2`,
		shopID, jstMonthStart(time.Now())).Scan(&month); err != nil {
		return nil, nil, adviceRemainingJSON{}, err
	}
	prevList := []previousAdviceJSON{}
	for _, l := range st.Lines {
		if p, ok := prev[l.ProductID]; ok {
			prevList = append(prevList, p)
		}
	}
	remaining := adviceRemainingJSON{
		Stocktake: max(0, h.cfg.AILimitPerStocktake-len(advices)),
		Month:     max(0, h.cfg.AILimitPerMonth-month),
	}
	return advices, prevList, remaining, nil
}

// POST /api/stocktakes/{id}/advice
func (h *movementHandler) createAdvice(w http.ResponseWriter, r *http.Request) {
	stID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || stID < 1 {
		writeStocktakeNotFound(w)
		return
	}
	who := identityFrom(r) // 利用者（お店とだれか）
	ctx := r.Context()
	// AI は 30 秒ほどかかるので、この URL だけ書き込みの期限を延ばす（サーバー全体は 10 秒。最終点検の指摘）
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(adviceTimeout + 30*time.Second))
	st, err := h.loadStocktake(r, stID)
	if isNoRows(err) {
		writeStocktakeNotFound(w)
		return
	}
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	if st.DiffCount == 0 || len(st.Lines) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "NO_DIFF", "ズレのない棚卸しには使えません", nil)
		return
	}
	if h.cfg.Advisor == nil {
		writeError(w, http.StatusServiceUnavailable, "AI_UNAVAILABLE", "AI の機能は今使えません", nil)
		return
	}
	// アプリ全体の今月の料金（失敗した呼び出しも含む）
	var spent float64
	if err := h.db.QueryRowContext(ctx, `SELECT COALESCE(sum(cost_yen), 0)::float8 FROM ai_usages WHERE created_at >= $1`,
		jstMonthStart(time.Now())).Scan(&spent); err != nil {
		writeInternal(w, r, err)
		return
	}
	if spent >= h.cfg.AIMonthlyCapYen {
		writeError(w, http.StatusServiceUnavailable, "AI_CAP_REACHED", "今月の AI の機能の上限に達しました", nil)
		return
	}
	// 上限なら、ロックを取る前に断る（つながりを使って待たせない）
	if msg, err := h.adviceLimitMessage(ctx, h.db, who.ShopID, stID); err != nil {
		writeInternal(w, r, err)
		return
	} else if msg != "" {
		writeError(w, http.StatusTooManyRequests, "AI_LIMIT", msg, nil)
		return
	}

	// ここから先は、ブラウザが接続を切っても止めない（料金を払った答えと使用量を必ず残すため）
	ctx = context.WithoutCancel(ctx)
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	defer tx.Rollback()
	// お店ごとに 1 つずつ（同時に押しても上限を超えないように）。ほかの画面で聞いている間は、待たずにすぐ断る
	var locked bool
	if err := tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock($1, $2)`, adviceLockKey, int32(who.ShopID)).Scan(&locked); err != nil {
		writeInternal(w, r, err)
		return
	}
	if !locked {
		writeError(w, http.StatusConflict, "AI_BUSY", "ほかの画面で AI に聞いています。少し待ってからもう一度押してください", nil)
		return
	}
	// ロックを取ってから、もう一度数える（同時に押した分を数えるため）
	if msg, err := h.adviceLimitMessage(ctx, tx, who.ShopID, stID); err != nil {
		writeInternal(w, r, err)
		return
	} else if msg != "" {
		writeError(w, http.StatusTooManyRequests, "AI_LIMIT", msg, nil)
		return
	}

	in, omitted, err := h.buildAdviceInput(ctx, tx, who.ShopID, st)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	actx, cancel := context.WithTimeout(ctx, adviceTimeout)
	started := time.Now()
	out, usage, aerr := h.cfg.Advisor.Advise(actx, in)
	cancel()
	took := time.Since(started)
	allowed := map[int64]bool{}
	for _, l := range in.Lines {
		allowed[l.ProductID] = true
	}
	clean, ok := sanitizeAdvice(out, allowed)
	succeeded := aerr == nil && ok
	if usage.Model == "" {
		usage.Model = h.cfg.AIModel
	}
	// ログには結果の種類・トークン数・時間だけを出す（答えの中身・メモ・エラーの本文は出さない）
	result := "ok"
	switch {
	case aerr != nil:
		result = aerr.Error()
	case !ok:
		result = "ai failed: no_known_items"
	}
	log.Printf("AI 棚卸しの原因：shop=%d result=%s model=%s in=%d out=%d took=%s", who.ShopID, result, usage.Model, usage.InputTokens, usage.OutputTokens, took.Round(time.Millisecond))
	// 使用量は、成功も失敗も記録する（ログには数だけ。答えの中身・メモは出さない）
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ai_usages (shop_id, feature, model, input_tokens, output_tokens, cost_yen, succeeded)
		VALUES ($1, 'stocktake_advice', $2, $3, $4, $5, $6)`,
		who.ShopID, usage.Model, usage.InputTokens, usage.OutputTokens, math.Round(costYen(usage, h.cfg.AIYenPerUSD)*10000)/10000, succeeded); err != nil {
		writeInternal(w, r, err)
		return
	}
	if !succeeded {
		if err := tx.Commit(); err != nil {
			writeInternal(w, r, err)
			return
		}
		writeError(w, http.StatusBadGateway, "AI_FAILED", "AI が答えられませんでした。少し待ってからもう一度押してください", nil)
		return
	}
	stored := storedAdvice{Summary: clean.Summary, Items: clean.Items, OmittedCount: omitted}
	raw, err := json.Marshal(stored)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	var advID int64
	var at time.Time
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO stocktake_advices (shop_id, stocktake_id, model, advice, input_tokens, output_tokens, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, created_at`,
		who.ShopID, stID, usage.Model, raw, usage.InputTokens, usage.OutputTokens, who.Sub).Scan(&advID, &at); err != nil {
		writeInternal(w, r, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeInternal(w, r, err)
		return
	}
	names := map[int64]productLabel{}
	ids := map[int64]bool{}
	for _, l := range st.Lines {
		names[l.ProductID] = productLabel{Code: l.ProductCode, Name: l.ProductName}
		ids[l.ProductID] = true
	}
	prev, err := previousAdvices(ctx, h.db, who.ShopID, st.CreatedAt, ids)
	if err != nil {
		writeInternal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAdviceJSON(advID, usage.Model, at, stored, names, prev))
}

// AI に渡すものを作る（お店の分だけ。20 商品まで、ズレの金額の大きい順）
func (h *movementHandler) buildAdviceInput(ctx context.Context, tx *sql.Tx, shopID int64, st stocktakeJSON) (adviceIn, int, error) {
	lines := append([]stocktakeLineJSON(nil), st.Lines...)
	abs := func(n int64) int64 {
		if n < 0 {
			return -n
		}
		return n
	}
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		if (a.DiffValue != nil) != (b.DiffValue != nil) {
			return a.DiffValue != nil // 金額のある商品を先に
		}
		if a.DiffValue != nil && abs(*a.DiffValue) != abs(*b.DiffValue) {
			return abs(*a.DiffValue) > abs(*b.DiffValue)
		}
		return abs(int64(a.Diff)) > abs(int64(b.Diff))
	})
	omitted := 0
	if len(lines) > adviceMaxLines {
		omitted = len(lines) - adviceMaxLines
		lines = lines[:adviceMaxLines]
	}
	ids := map[int64]bool{}
	for _, l := range lines {
		ids[l.ProductID] = true
	}
	prev, err := previousAdvices(ctx, tx, shopID, st.CreatedAt, ids)
	if err != nil {
		return adviceIn{}, 0, err
	}
	from := st.CreatedAt.AddDate(0, 0, -adviceMoveDays)
	in := adviceIn{BusinessDate: st.BusinessDate}
	for _, l := range lines {
		note := ""
		if l.Note != nil {
			note = *l.Note
		}
		line := adviceLineIn{ProductID: l.ProductID, Code: l.ProductCode, Name: l.ProductName, Book: l.BookStock, Counted: l.Counted, Diff: l.Diff, CostPrice: l.CostPrice, Note: note, PreviousTitles: prev[l.ProductID].Titles}
		rows, err := tx.QueryContext(ctx, movementSelect+`
			 WHERE m.shop_id = $1 AND m.product_id = $2 AND m.created_at >= $3 AND m.created_at <= $4
			 ORDER BY m.created_at DESC, m.id DESC LIMIT $5`, shopID, l.ProductID, from, st.CreatedAt, adviceMoveMax)
		if err != nil {
			return adviceIn{}, 0, err
		}
		for rows.Next() {
			m, err := scanMovement(rows)
			if err != nil {
				rows.Close()
				return adviceIn{}, 0, err
			}
			mark := ""
			switch {
			case m.CorrectsID != nil:
				mark = "訂正の取り消し"
			case m.ReplacesID != nil:
				mark = "訂正後"
			case m.IsCorrected:
				mark = "訂正済み"
			}
			note := ""
			if m.Note != nil {
				note = *m.Note
			}
			line.Moves = append(line.Moves, adviceMoveIn{At: m.CreatedAt.In(jst).Format("2006-01-02 15:04"), Kind: kindCSVLabel[m.Kind], Qty: m.Quantity, Note: note, Mark: mark})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return adviceIn{}, 0, err
		}
		rows.Close()
		in.Lines = append(in.Lines, line)
	}
	return in, omitted, nil
}

// 回数の上限に達していれば、その文を返す（空なら聞いてよい）。q は DB かトランザクション
func (h *movementHandler) adviceLimitMessage(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, shopID, stID int64) (string, error) {
	var perStocktake, perMonth int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM stocktake_advices WHERE stocktake_id = $1 AND shop_id = $2`, stID, shopID).Scan(&perStocktake); err != nil {
		return "", err
	}
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM stocktake_advices WHERE shop_id = $1 AND created_at >= $2`, shopID, jstMonthStart(time.Now())).Scan(&perMonth); err != nil {
		return "", err
	}
	if perStocktake >= h.cfg.AILimitPerStocktake {
		return fmt.Sprintf("この棚卸しで AI に聞けるのは %d 回までです", h.cfg.AILimitPerStocktake), nil
	}
	if perMonth >= h.cfg.AILimitPerMonth {
		return fmt.Sprintf("今月 AI に聞けるのは %d 回までです", h.cfg.AILimitPerMonth), nil
	}
	return "", nil
}
