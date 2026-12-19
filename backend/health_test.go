package main

import (
	"database/sql"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// だれが来ても通さない。監視の入り口がログインを求めないことを確かめるために使う
type denyAuth struct{}

func (denyAuth) Authenticate(*http.Request) (string, string, error) {
	return "", "", errors.New("だれも通さない")
}

func callHealth(db *sql.DB, method string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "/api/health", nil)
	newHandler(db, testConfig(), denyAuth{}, devShop(testShopID)).ServeHTTP(rec, req)
	return rec
}

func TestHealth_ログインなしで200(t *testing.T) {
	// 監視サービスは、GET ではなく HEAD で見に来ることがある
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := callHealth(testDB, method)
		if rec.Code != http.StatusOK {
			t.Errorf("%s：status = %d、200 のはず", method, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s：Cache-Control = %q、no-store のはず", method, got)
		}
	}
	if got := strings.TrimSpace(callHealth(testDB, http.MethodGet).Body.String()); got != `{"status":"ok"}` {
		t.Errorf("本文 = %s", got)
	}
}

func TestHealth_DBにつながらないと503(t *testing.T) {
	db, err := sql.Open("postgres", "postgres://secretuser:secretpass@127.0.0.1:1/secretdb?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rec := callHealth(db, http.MethodGet)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d、503 のはず", rec.Code)
	}
	// 中の作り（接続先・名前・エラーの文）を外に見せない
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"error"}` {
		t.Errorf("本文 = %s", got)
	}
}

func TestHealth_DBが返事をしないときも待ち続けない(t *testing.T) {
	// つながるが、何も返さない DB のふり
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	db, err := sql.Open("postgres", "postgres://x@"+ln.Addr().String()+"/x?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	rec := callHealth(db, http.MethodGet)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d、503 のはず", rec.Code)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("%v かかった。5 秒以内に返すはず", d)
	}
}

func TestHealth_たくさん来てもDBへのつながりは1つ(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var conns atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			defer c.Close()
			conns.Add(1)
		}
	}()
	db, err := sql.Open("postgres", "postgres://x@"+ln.Addr().String()+"/x?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	h := newHandler(db, testConfig(), denyAuth{}, devShop(testShopID))
	var wg sync.WaitGroup
	for range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("status = %d、503 のはず", rec.Code)
			}
		}()
	}
	wg.Wait()
	if n := conns.Load(); n != 1 {
		t.Errorf("DB へのつながり = %d、1 のはず", n)
	}
}
