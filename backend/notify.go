package main

// 毎朝のメール通知（2026-12-13）：`api notify [--dry-run]` の入り口。
// HTTP サーバーは起動しない。DB を読む → 文を作る → 送る、をして終わる。本番では cron から notify.sh で呼ぶ。
// 設定は .env（本番は .env.prod）から読む。送り先のアドレス・パスワードはログに出さない。

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type notifyConfig struct {
	DatabaseURL string
	ShopID      int64
	To, From    string
	AppURL      string
	SMTP        smtpSettings
}

// files のうち最初に見つかった .env を読み、環境変数から設定を作る。足りない設定は名前だけを伝える
func loadNotifyConfig(files []string, dryRun bool) (notifyConfig, error) {
	for _, f := range files {
		if _, err := os.Stat(f); err == nil {
			if err := godotenv.Load(f); err != nil {
				return notifyConfig{}, fmt.Errorf("%s を読めません：%w", f, err)
			}
			break
		}
	}
	c := notifyConfig{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		To:          os.Getenv("NOTIFY_TO"),
		From:        os.Getenv("NOTIFY_FROM"),
		AppURL:      os.Getenv("NOTIFY_APP_URL"),
		SMTP: smtpSettings{
			Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"),
			User: os.Getenv("SMTP_USER"), Pass: os.Getenv("SMTP_PASS"),
		},
	}
	need := [][2]string{{"DATABASE_URL", c.DatabaseURL}, {"NOTIFY_APP_URL", c.AppURL}}
	if !dryRun {
		need = append(need, [][2]string{
			{"NOTIFY_TO", c.To}, {"NOTIFY_FROM", c.From},
			{"SMTP_HOST", c.SMTP.Host}, {"SMTP_PORT", c.SMTP.Port}, {"SMTP_USER", c.SMTP.User}, {"SMTP_PASS", c.SMTP.Pass},
		}...)
	}
	var missing []string
	for _, kv := range need {
		if kv[1] == "" {
			missing = append(missing, kv[0])
		}
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("メール通知の設定が足りません：%s", strings.Join(missing, "・"))
	}
	id, err := strconv.ParseInt(os.Getenv("NOTIFY_SHOP_ID"), 10, 64)
	if err != nil || id < 1 {
		return c, errors.New("NOTIFY_SHOP_ID（知らせるお店の番号）を 1 以上の数で書いてください")
	}
	c.ShopID = id
	return c, nil
}

// 載せる商品があれば 1 通送る（dryRun なら送らずに out に出す）。0 件なら送らない
func runNotify(ctx context.Context, db *sql.DB, cfg notifyConfig, dryRun bool, now time.Time, out io.Writer, send func(msg []byte) error) error {
	m, err := loadLowStockMail(ctx, db, cfg.ShopID)
	if err != nil {
		return err
	}
	if len(m.Items) == 0 {
		fmt.Fprintf(out, "送る商品はありません（入荷待ち %d 件）\n", m.WaitingCount)
		return nil
	}
	m.AppURL, m.Now = cfg.AppURL, now
	subject, body := buildLowStockMail(m)
	if dryRun {
		fmt.Fprintf(out, "件名：%s\n\n%s", subject, body)
		return nil
	}
	if err := send(buildMessage(cfg.From, cfg.To, subject, body, now)); err != nil {
		return err
	}
	fmt.Fprintf(out, "送りました：%d 件\n", len(m.Items))
	return nil
}

// main から呼ぶ。失敗したら理由を出して、0 以外で終わる
func notifyMain(args []string) {
	dryRun := false
	for _, a := range args {
		if a != "--dry-run" {
			log.Fatalf("notify に使えない引数です：%q（使えるのは --dry-run だけ）", a)
		}
		dryRun = true
	}
	cfg, err := loadNotifyConfig([]string{".env", "../.env"}, dryRun)
	if err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		// 接続の文字列（パスワードを含む）は出さない
		log.Fatalf("データベースにつながりません（%v）", err)
	}
	log.Print("メール通知を始めます")
	err = runNotify(ctx, db, cfg, dryRun, time.Now(), os.Stdout, func(msg []byte) error {
		return sendMail(cfg.SMTP, cfg.From, cfg.To, msg)
	})
	if err != nil {
		log.Fatalf("メール通知に失敗しました：%v", err)
	}
}
