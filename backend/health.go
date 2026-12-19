package main

// 監視の入り口。外の監視サービスが、ログインなしで 5 分ごとに見に来る（2026-12-19）

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"sync"
	"time"
)

// DB の返事を待つ上限。サーバーの WriteTimeout（10 秒）より短くして、必ず返事ができるようにする
const healthTimeout = 3 * time.Second

type healthHandler struct {
	db *sql.DB
	mu sync.Mutex
	// 今している確認。していないときは nil
	running *healthPing
}

type healthPing struct {
	done chan struct{} // 終わると閉じる
	err  error         // done が閉じたあとで読む
	log  sync.Once     // 一緒に待った人が多くても、ログは 1 行だけ
}

// DB への確認を始める。すでにしているときは、その結果を一緒に待つ。
// だれでも呼べる入り口なので、たくさん来ても DB のつながりは 1 つしか使わない
func (h *healthHandler) ping() *healthPing {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.running != nil {
		return h.running
	}
	p := &healthPing{done: make(chan struct{})}
	h.running = p
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), healthTimeout)
		defer cancel()
		p.err = h.db.PingContext(ctx)
		h.mu.Lock()
		h.running = nil
		h.mu.Unlock()
		close(p.done)
	}()
	return p
}

// データベースまでつながるかを返す。200 なら動いている、503 なら DB につながらない。
// だれでも見られるので、返すのは ok か error だけ。くわしい理由はログに書く
func (h *healthHandler) check(w http.ResponseWriter, r *http.Request) {
	// 古い「動いています」が途中に残らないようにする
	w.Header().Set("Cache-Control", "no-store")
	// DB が黙り込むと、PingContext は時間が過ぎても戻らないことがある（lib/pq）。だから、ここでも時間を計る
	timeout := time.NewTimer(healthTimeout)
	defer timeout.Stop()
	p := h.ping()
	select {
	case <-p.done:
		if p.err == nil {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
			return
		}
		p.log.Do(func() { log.Printf("監視：データベースにつながりません：%v", p.err) })
	case <-timeout.C:
		p.log.Do(func() { log.Printf("監視：データベースが %v 以内に返事をしません", healthTimeout) })
	case <-r.Context().Done():
		return
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "error"})
}
