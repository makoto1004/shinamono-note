package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"io"
	"math/big"
	"mime"
	"net"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuildMessage(t *testing.T) {
	now := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	subject := "【しなものノート】残り少ない商品が 3 件あります（12/14）"
	body := "みどりの小店 さま\n\n・煎茶（TE-011）\n"
	msg := buildMessage("from@example.com", "to@example.com", subject, body, now)

	m, err := mail.ReadMessage(strings.NewReader(string(msg)))
	if err != nil {
		t.Fatal(err)
	}
	raw := m.Header.Get("Subject")
	if !strings.HasPrefix(strings.ToLower(raw), "=?utf-8?b?") {
		t.Errorf("件名は B エンコードのはず：%q", raw)
	}
	got, err := new(mime.WordDecoder).DecodeHeader(raw)
	if err != nil || got != subject {
		t.Errorf("件名を戻すと %q（%v）", got, err)
	}
	if m.Header.Get("Content-Type") != "text/plain; charset=UTF-8" || m.Header.Get("Content-Transfer-Encoding") != "base64" {
		t.Errorf("ヘッダー：%v", m.Header)
	}
	if m.Header.Get("To") != "to@example.com" || m.Header.Get("From") != "from@example.com" || m.Header.Get("Date") == "" {
		t.Errorf("ヘッダー：%v", m.Header)
	}
	enc, _ := io.ReadAll(m.Body)
	dec, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(string(enc), "\r\n", ""))
	if err != nil || string(dec) != strings.ReplaceAll(body, "\n", "\r\n") {
		t.Errorf("本文を戻すと %q（%v）", dec, err)
	}
	if strings.Contains(strings.ReplaceAll(string(msg), "\r\n", ""), "\n") {
		t.Error("改行はすべて CRLF のはず")
	}
}

// テストの中だけで使う、小さな偽の SMTP サーバー
type fakeSMTP struct {
	addr     string
	mu       sync.Mutex
	rcpt     []string
	data     string
	sawData  bool
	finished chan struct{}
}

// 偽のサーバーのふるまい：dataReply は DATA の後の返事（空なら 250）、dropQuit は QUIT に返事をせず切る
type fakeOpts struct {
	offerTLS  bool
	dataReply string
	dropQuit  bool
}

func startFakeSMTP(t *testing.T, offerTLS bool, cert tls.Certificate) *fakeSMTP {
	t.Helper()
	return startFakeSMTPWith(t, cert, fakeOpts{offerTLS: offerTLS})
}

func startFakeSMTPWith(t *testing.T, cert tls.Certificate, o fakeOpts) *fakeSMTP {
	t.Helper()
	offerTLS := o.offerTLS
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeSMTP{addr: ln.Addr().String(), finished: make(chan struct{})}
	go func() {
		defer close(f.finished)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		r := bufio.NewReader(conn)
		w := func(s string) { _, _ = io.WriteString(conn, s) }
		w("220 fake ESMTP\r\n")
		tlsDone := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.ToUpper(strings.TrimSpace(line))
			switch {
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				if offerTLS && !tlsDone {
					w("250-fake\r\n250-STARTTLS\r\n250 AUTH PLAIN\r\n")
				} else {
					w("250-fake\r\n250 AUTH PLAIN\r\n")
				}
			case cmd == "STARTTLS":
				w("220 go ahead\r\n")
				tc := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
				if err := tc.Handshake(); err != nil {
					return
				}
				conn, r, tlsDone = tc, bufio.NewReader(tc), true
			case strings.HasPrefix(cmd, "AUTH"):
				w("235 ok\r\n")
			case strings.HasPrefix(cmd, "RCPT"):
				f.mu.Lock()
				f.rcpt = append(f.rcpt, strings.TrimSpace(line))
				f.mu.Unlock()
				w("250 ok\r\n")
			case cmd == "DATA":
				w("354 go ahead\r\n")
				var b strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if l == ".\r\n" {
						break
					}
					b.WriteString(l)
				}
				f.mu.Lock()
				f.data, f.sawData = b.String(), true
				f.mu.Unlock()
				if o.dataReply != "" {
					w(o.dataReply + "\r\n")
				} else {
					w("250 ok\r\n")
				}
			case cmd == "QUIT":
				if o.dropQuit {
					return
				}
				w("221 bye\r\n")
				return
			default:
				w("250 ok\r\n")
			}
		}
	}()
	return f
}

// 127.0.0.1 用の自己署名の証明書と、それを信じるクライアントの TLS の設定を作る
func testCert(t *testing.T) (tls.Certificate, *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "fake smtp"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, &tls.Config{RootCAs: pool, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS12}
}

func fakeSettings(t *testing.T, f *fakeSMTP, clientTLS *tls.Config) smtpSettings {
	host, port, err := net.SplitHostPort(f.addr)
	if err != nil {
		t.Fatal(err)
	}
	return smtpSettings{Host: host, Port: port, User: "user", Pass: "pass", TLS: clientTLS}
}

func TestSendMailNeedsStartTLS(t *testing.T) {
	cert, clientTLS := testCert(t)
	f := startFakeSMTP(t, false, cert)
	msg := buildMessage("from@example.com", "to@example.com", "件名", "本文\n", time.Now())
	if err := sendMail(fakeSettings(t, f, clientTLS), "from@example.com", "to@example.com", msg); err == nil {
		t.Fatal("STARTTLS がないサーバーには送らずにエラーのはず")
	}
	<-f.finished
	if f.sawData {
		t.Error("STARTTLS がないのに DATA まで進んだ")
	}
}

func TestSendMailDelivers(t *testing.T) {
	cert, clientTLS := testCert(t)
	f := startFakeSMTP(t, true, cert)
	msg := buildMessage("from@example.com", "to@example.com", "残り少ない商品", "本文\n", time.Now())
	if err := sendMail(fakeSettings(t, f, clientTLS), "from@example.com", "to@example.com", msg); err != nil {
		t.Fatal(err)
	}
	<-f.finished
	if !f.sawData || !strings.Contains(f.data, "Subject: =?") {
		t.Errorf("届いた中身：%q", f.data)
	}
	if len(f.rcpt) != 1 || !strings.Contains(f.rcpt[0], "<to@example.com>") {
		t.Errorf("RCPT：%v", f.rcpt)
	}
}

// SES のサンドボックスは、確認していないアドレスをエラー文に入れて返す。ログに出さないよう伏せる
func TestSendMailHidesAddressInError(t *testing.T) {
	cert, clientTLS := testCert(t)
	f := startFakeSMTPWith(t, cert, fakeOpts{offerTLS: true,
		dataReply: "554 Message rejected: Email address is not verified. The following identities failed the check in region AP-NORTHEAST-1: to@example.com, from@example.com"})
	msg := buildMessage("from@example.com", "to@example.com", "件名", "本文\n", time.Now())
	err := sendMail(fakeSettings(t, f, clientTLS), "from@example.com", "to@example.com", msg)
	if err == nil {
		t.Fatal("554 ならエラーのはず")
	}
	if strings.Contains(err.Error(), "@") {
		t.Errorf("エラーにアドレスが出ている：%v", err)
	}
	if !strings.Contains(err.Error(), "554") {
		t.Errorf("SMTP の返事のコードは残すはず：%v", err)
	}
}

// 受け付けられた（DATA の後に 250）あとで QUIT が切れても、送れたものとして扱う（失敗と出て手で送り直し、2 通届くのを防ぐ）
func TestSendMailIgnoresQuitAfterAccepted(t *testing.T) {
	cert, clientTLS := testCert(t)
	f := startFakeSMTPWith(t, cert, fakeOpts{offerTLS: true, dropQuit: true})
	msg := buildMessage("from@example.com", "to@example.com", "件名", "本文\n", time.Now())
	if err := sendMail(fakeSettings(t, f, clientTLS), "from@example.com", "to@example.com", msg); err != nil {
		t.Errorf("受け付けられたあとなので成功のはず：%v", err)
	}
}
