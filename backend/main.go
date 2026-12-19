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
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq" // PostgreSQL につなぐための部品
)

type config struct {
	DatabaseURL string
	Addr        string
	// API の動き方：dev（ログインなし・開発用）か cognito（ログインあり）
	AuthMode string
	// dev のときだけ使う：使うお店と記録した人
	DevShopID  int64
	DevUserSub string
	// cognito のときだけ使う
	CognitoRegion     string
	CognitoUserPoolID string
	CognitoClientID   string
	// AI の機能（棚卸しのズレの原因。2026-12-04）。API キーはここにだけ持ち、ログ・応答には出さない
	AnthropicAPIKey     string
	AIModel             string
	AILimitPerStocktake int
	AILimitPerMonth     int
	AIMonthlyCapYen     float64
	AIYenPerUSD         float64
	// AI に聞く部品。キーがなく、にせものも使わないときは nil（API は 503）
	Advisor stocktakeAdvisor
}

func loadConfig() (config, error) {
	// .env は stock-app の直下にある（backend から見て 1 つ上）。backend に置いてもよい
	return loadConfigFrom([]string{".env", "../.env"})
}

// files のうち、最初に見つかった .env を読んでから、環境変数で設定を作る（テストでは files を空にする）
func loadConfigFrom(files []string) (config, error) {
	for _, f := range files {
		if _, err := os.Stat(f); err == nil {
			if err := godotenv.Load(f); err != nil {
				return config{}, fmt.Errorf("%s を読めません：%w", f, err)
			}
			break
		}
	}
	c := config{
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		Addr:              os.Getenv("API_ADDR"),
		AuthMode:          os.Getenv("AUTH_MODE"),
		DevUserSub:        os.Getenv("DEV_USER_SUB"),
		CognitoRegion:     os.Getenv("COGNITO_REGION"),
		CognitoUserPoolID: os.Getenv("COGNITO_USER_POOL_ID"),
		CognitoClientID:   os.Getenv("COGNITO_CLIENT_ID"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New(".env に DATABASE_URL がありません")
	}
	switch c.AuthMode {
	case "dev":
		// dev は本番に持ち込まない。COGNITO_* が混ざっていたら設定の間違いとして止める
		if c.CognitoRegion != "" || c.CognitoUserPoolID != "" || c.CognitoClientID != "" {
			return c, errors.New("AUTH_MODE=dev のときは COGNITO_* を書かないでください（dev はログインなしの開発用です）")
		}
		id, err := strconv.ParseInt(os.Getenv("DEV_SHOP_ID"), 10, 64)
		if err != nil || id < 1 {
			return c, errors.New("DEV_SHOP_ID（使うお店の番号）を 1 以上の数で書いてください")
		}
		c.DevShopID = id
		if c.DevUserSub == "" {
			return c, errors.New("DEV_USER_SUB（記録した人の ID。dev のときの仮）がありません")
		}
	case "cognito":
		for _, kv := range [][2]string{
			{"COGNITO_REGION", c.CognitoRegion}, {"COGNITO_USER_POOL_ID", c.CognitoUserPoolID}, {"COGNITO_CLIENT_ID", c.CognitoClientID},
		} {
			if kv[1] == "" {
				return c, fmt.Errorf("AUTH_MODE=cognito のときは %s が必要です", kv[0])
			}
		}
	default:
		return c, errors.New("AUTH_MODE を dev か cognito で書いてください（dev はログインなしの開発用）")
	}
	c.AnthropicAPIKey = os.Getenv("ANTHROPIC_API_KEY")
	c.AIModel = envOr("AI_MODEL", "claude-haiku-5-5")
	c.AILimitPerStocktake = int(envNum("AI_LIMIT_PER_STOCKTAKE", 3))
	c.AILimitPerMonth = int(envNum("AI_LIMIT_PER_MONTH", 20))
	c.AIMonthlyCapYen = envNum("AI_MONTHLY_CAP_YEN", 500)
	c.AIYenPerUSD = envNum("AI_YEN_PER_USD", 150)
	switch {
	case c.AuthMode == "dev" && os.Getenv("AI_FAKE") == "1":
		// にせものの AI は開発用（dev）だけ。本番（cognito）では使えない
		c.Advisor = newFakeAdvisor()
	case c.AnthropicAPIKey != "":
		c.Advisor = newClaudeAdvisor(c.AnthropicAPIKey, c.AIModel)
	}
	if c.Addr == "" {
		// このパソコンの中からだけつながるようにする
		c.Addr = "127.0.0.1:8080"
	}
	return c, nil
}

// 環境変数を読む。空なら既定の値
func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// 環境変数を 0 より大きい数として読む。空・数でない・0 以下なら既定の値
func envNum(key string, def float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(key)), 64)
	if err != nil || v <= 0 {
		return def
	}
	return v
}

// URL と処理のつなぎ方。利用者（お店とだれか）は a・shop で決め、ハンドラーは identityFrom(r) で受け取る
func newHandler(db *sql.DB, cfg config, a authenticator, shop shopResolver) http.Handler {
	p := &productHandler{db: db, cfg: cfg}
	m := &movementHandler{db: db, cfg: cfg}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/products", p.list)
	mux.HandleFunc("POST /api/products", p.create)
	mux.HandleFunc("GET /api/products/{id}", p.get)
	mux.HandleFunc("PATCH /api/products/{id}", p.update)
	mux.HandleFunc("PATCH /api/products/{id}/status", p.setStatus)
	mux.HandleFunc("PATCH /api/products/{id}/order", p.setOrder)
	// 2026-12-13 追加：発注書（まとめて発注済みにする・お店の名前）
	mux.HandleFunc("POST /api/products/order", p.orderBulk)
	mux.HandleFunc("GET /api/shop", p.shop)
	mux.HandleFunc("GET /api/stock-movements", m.list)
	mux.HandleFunc("POST /api/stock-movements", m.create)
	mux.HandleFunc("POST /api/stock-movements/bulk", m.bulkMove)
	// 2026-11-28 追加：記録を 1 件取る・訂正（S8）、売上・粗利（S9）
	mux.HandleFunc("GET /api/stock-movements/{id}", m.get)
	mux.HandleFunc("POST /api/stock-movements/{id}/correct", m.correct)
	mux.HandleFunc("GET /api/reports/sales", m.sales)
	mux.HandleFunc("GET /api/exports/products.csv", p.exportCSV)
	mux.HandleFunc("POST /api/stocktakes", m.createStocktake)
	mux.HandleFunc("GET /api/stocktakes", m.listStocktakes)
	mux.HandleFunc("GET /api/stocktakes/{id}", m.getStocktake)
	mux.HandleFunc("POST /api/stocktakes/{id}/advice", m.createAdvice)
	mux.HandleFunc("GET /api/exports/sales.csv", m.exportSalesCSV)
	mux.HandleFunc("GET /api/exports/movements.csv", m.exportMovementsCSV)
	api := requireIdentity(a, shop, mux)
	// /api/me だけは、お店を引かずに通行証だけ確かめる
	root := http.NewServeMux()
	root.Handle("GET /api/me", requireToken(a, http.HandlerFunc(meHandler)))
	// 監視の入り口。ログインなしで見られるのは、この 1 つだけ
	root.HandleFunc("GET /api/health", (&healthHandler{db: db}).check)
	root.Handle("/", api)
	return root
}

func main() {
	// `api notify [--dry-run]`：毎朝のメール通知だけをして終わる（サーバーは起動しない。notify.go）
	if len(os.Args) > 1 && os.Args[1] == "notify" {
		notifyMain(os.Args[2:])
		return
	}
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}
	var (
		auth authenticator
		shop shopResolver
	)
	switch cfg.AuthMode {
	case "dev":
		auth, shop = devAuth{sub: cfg.DevUserSub}, devShop(cfg.DevShopID)
		log.Print("動き方：dev（ログインなし。本番では使わない）")
	case "cognito":
		log.Print("動き方：cognito")
		issuer := cognitoIssuer(cfg.CognitoRegion, cfg.CognitoUserPoolID)
		ca, err := newCognitoAuth(context.Background(), issuer, cognitoJWKSURL(issuer), cfg.CognitoClientID)
		if err != nil {
			log.Fatalf("Cognito の公開鍵を取れませんでした（%v）。ネットと COGNITO_* の値を確かめてください", err)
		}
		auth = ca
	}
	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	// つながりの数に上限を付ける（PostgreSQL の上限 100 を使い切って、全部の API が止まらないように）
	db.SetMaxOpenConns(20)
	if err := db.Ping(); err != nil {
		// 接続の文字列（パスワードを含む）は出さない。DB からのエラーの文だけを出す
		log.Fatalf("データベースにつながりません。Docker の DB が動いているか、.env の DATABASE_URL を確かめてください（%v）", err)
	}
	if cfg.AuthMode == "cognito" {
		shop = dbShop(db)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           newHandler(db, cfg, auth, shop),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	// Ctrl + C で止めたときは、処理中の通信を終えてから止まる（ポート 8080 を空けて終わる）
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM) // docker stop は SIGTERM を送る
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
