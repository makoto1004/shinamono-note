// mise & しなものノート の API サーバー
// 使い方：リポジトリの直下の .env に DATABASE_URL・DEV_SHOP_ID・DEV_USER_SUB を書き、backend で `go run .`
// 接続の情報はコードに書かず、.env（Git に入れない）から読む
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq" // PostgreSQL につなぐための部品
)

type config struct {
	DatabaseURL string
	// ログイン（Cognito）を付けるまでのあいだ、使うお店と記録した人をここで決める
	DevShopID  int64
	DevUserSub string
	Addr       string
}

func loadConfig() (config, error) {
	// .env は stock-app の直下にある（backend から見て 1 つ上）。backend に置いてもよい
	for _, f := range []string{".env", "../.env"} {
		if _, err := os.Stat(f); err == nil {
			if err := godotenv.Load(f); err != nil {
				return config{}, fmt.Errorf("%s を読めません：%w", f, err)
			}
			break
		}
	}
	c := config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		DevUserSub:  os.Getenv("DEV_USER_SUB"),
		Addr:        os.Getenv("API_ADDR"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New(".env に DATABASE_URL がありません")
	}
	id, err := strconv.ParseInt(os.Getenv("DEV_SHOP_ID"), 10, 64)
	if err != nil || id < 1 {
		return c, errors.New(".env の DEV_SHOP_ID（使うお店の番号）を 1 以上の数で書いてください")
	}
	c.DevShopID = id
	if c.DevUserSub == "" {
		return c, errors.New(".env に DEV_USER_SUB（記録した人の ID。ログインを付けるまでの仮）がありません")
	}
	if c.Addr == "" {
		// このパソコンの中からだけつながるようにする
		c.Addr = "127.0.0.1:8080"
	}
	return c, nil
}

// URL と処理のつなぎ方
func newHandler(db *sql.DB, cfg config) http.Handler {
	p := &productHandler{db: db, cfg: cfg}
	m := &movementHandler{db: db, cfg: cfg}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/products", p.list)
	mux.HandleFunc("POST /api/products", p.create)
	mux.HandleFunc("GET /api/products/{id}", p.get)
	mux.HandleFunc("PATCH /api/products/{id}", p.update)
	mux.HandleFunc("PATCH /api/products/{id}/status", p.setStatus)
	mux.HandleFunc("PATCH /api/products/{id}/order", p.setOrder)
	mux.HandleFunc("GET /api/stock-movements", m.list)
	mux.HandleFunc("POST /api/stock-movements", m.create)
	mux.HandleFunc("POST /api/stock-movements/bulk", m.bulkOut)
	// 2026-11-28 追加：記録を 1 件取る・訂正（S8）、売上・粗利（S9）
	mux.HandleFunc("GET /api/stock-movements/{id}", m.get)
	mux.HandleFunc("POST /api/stock-movements/{id}/correct", m.correct)
	mux.HandleFunc("GET /api/reports/sales", m.sales)
	return mux
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		// 接続の文字列（パスワードを含む）は出さない。DB からのエラーの文だけを出す
		log.Fatalf("データベースにつながりません。Docker の DB が動いているか、.env の DATABASE_URL を確かめてください（%v）", err)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           newHandler(db, cfg),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	// Ctrl + C で止めたときは、処理中の通信を終えてから止まる（ポート 8080 を空けて終わる）
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Printf("止めるときにエラーが起きました：%v", err)
		}
	}()

	log.Printf("API サーバーを起動しました：http://%s（止めるときは Ctrl + C）", cfg.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	log.Print("API サーバーを止めました")
}
