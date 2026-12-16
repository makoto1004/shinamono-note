package main

// 毎朝のメール通知（2026-12-13）：メールの形に整えて、SMTP（Amazon SES）で送る。
// 送るのは STARTTLS で暗号化できたときだけ。新しい部品は使わず、Go の標準の機能だけで送る。

import (
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"regexp"
	"strings"
	"time"
)

type smtpSettings struct {
	Host, Port, User, Pass string
	TLS                    *tls.Config // nil なら Host の証明書を確かめる普通の設定（テストでは自前の証明書を信じる設定を渡す）
}

// ヘッダーと本文をまとめた、送るメールの中身を作る（改行はすべて CRLF）
func buildMessage(from, to, subject, body string, now time.Time) []byte {
	var b strings.Builder
	header := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, oneLine.Replace(v)) }
	header("From", from)
	header("To", to)
	header("Subject", mime.BEncoding.Encode("UTF-8", subject))
	header("Date", now.Format(time.RFC1123Z))
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=UTF-8")
	header("Content-Transfer-Encoding", "base64")
	b.WriteString("\r\n")
	// 本文の改行を CRLF にしてから base64 にし、76 字ずつで折り返す
	crlf := strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(crlf))
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return []byte(b.String())
}

// SMTP で 1 通送る。STARTTLS がないサーバーには送らない。
// エラー文にはメールアドレスを出さない（SES は確認していないアドレスを返事に入れてくる。ログに残さないため）
func sendMail(s smtpSettings, from, to string, msg []byte) error {
	if err := sendMailRaw(s, from, to, msg); err != nil {
		return errors.New(addressLike.ReplaceAllString(err.Error(), "<アドレス>"))
	}
	return nil
}

// メールアドレスらしい文字のならび（伏せるため）
var addressLike = regexp.MustCompile(`[^\s<>"',;:@]+@[^\s<>"',;]+`)

func sendMailRaw(s smtpSettings, from, to string, msg []byte) error {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(s.Host, s.Port), 15*time.Second)
	if err != nil {
		return fmt.Errorf("SMTP サーバーにつながりません：%w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("SMTP サーバーとやりとりできません：%w", err)
	}
	defer c.Close()
	if err := c.Hello("localhost"); err != nil {
		return err
	}
	if ok, _ := c.Extension("STARTTLS"); !ok {
		return errors.New("SMTP サーバーが STARTTLS に対応していないので送りません")
	}
	cfg := s.TLS
	if cfg == nil {
		cfg = &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	}
	if err := c.StartTLS(cfg); err != nil {
		return fmt.Errorf("暗号化できないので送りません：%w", err)
	}
	if err := c.Auth(smtp.PlainAuth("", s.User, s.Pass, s.Host)); err != nil {
		return fmt.Errorf("SMTP のログインに失敗しました（SMTP_USER・SMTP_PASS を確かめてください）：%w", err)
	}
	if err := c.Mail(from); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	// ここまで来れば受け付けられている。QUIT が失敗しても成功として扱う（失敗と出て送り直し、2 通届くのを防ぐ）
	_ = c.Quit()
	return nil
}
