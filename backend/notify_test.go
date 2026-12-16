package main

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func testNotifyConfig() notifyConfig {
	return notifyConfig{ShopID: testShopID, To: "secret-to@example.com", From: "from@example.com", AppURL: "https://shinamono.mise-register.com"}
}

var notifyNow = time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)

func TestRunNotifySends(t *testing.T) {
	clearProducts(t)
	createProduct(t, `{"code":"A","name":"豆","initial_stock":1,"reorder_point":5}`)
	createProduct(t, `{"code":"B","name":"茶","initial_stock":0,"reorder_point":2}`)
	var sent [][]byte
	var out bytes.Buffer
	err := runNotify(context.Background(), testDB, testNotifyConfig(), false, notifyNow, &out, func(msg []byte) error {
		sent = append(sent, msg)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 {
		t.Fatalf("1 通だけ送るはず：%d 通", len(sent))
	}
	if !strings.Contains(string(sent[0]), "To: secret-to@example.com") {
		t.Errorf("送り先がヘッダーにない：%s", sent[0])
	}
	if got := strings.TrimSpace(out.String()); got != "送りました：2 件" {
		t.Errorf("出力：%q", got)
	}
	if strings.Contains(out.String(), "secret-to") {
		t.Error("出力に送り先のアドレスを出さない")
	}
}

func TestRunNotifyNothingToSend(t *testing.T) {
	clearProducts(t)
	p := createProduct(t, `{"code":"A","name":"豆","initial_stock":1,"reorder_point":5}`)
	doRequest(t, http.MethodPatch, productPath(p.ID, "/order"), `{"ordered":true}`)
	calls := 0
	var out bytes.Buffer
	if err := runNotify(context.Background(), testDB, testNotifyConfig(), false, notifyNow, &out, func([]byte) error { calls++; return nil }); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Errorf("0 件の日は送らないはず：%d 回", calls)
	}
	if !strings.Contains(out.String(), "送る商品はありません（入荷待ち 1 件）") {
		t.Errorf("出力：%q", out.String())
	}
}

func TestRunNotifyDryRun(t *testing.T) {
	clearProducts(t)
	createProduct(t, `{"code":"A","name":"豆","initial_stock":1,"reorder_point":5}`)
	calls := 0
	var out bytes.Buffer
	if err := runNotify(context.Background(), testDB, testNotifyConfig(), true, notifyNow, &out, func([]byte) error { calls++; return nil }); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Errorf("--dry-run では送らないはず：%d 回", calls)
	}
	for _, s := range []string{"件名：【しなものノート】残り少ない商品が 1 件あります（12/14）", "・豆（A）", "発注書を作る：https://shinamono.mise-register.com/orders"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("出力に %q がない：\n%s", s, out.String())
		}
	}
}

func TestRunNotifyNoShop(t *testing.T) {
	cfg := testNotifyConfig()
	cfg.ShopID = 999999
	calls := 0
	err := runNotify(context.Background(), testDB, cfg, false, notifyNow, &bytes.Buffer{}, func([]byte) error { calls++; return nil })
	if err == nil || calls != 0 {
		t.Errorf("お店がないときはエラーで送らないはず：err=%v calls=%d", err, calls)
	}
}

func setNotifyEnv(t *testing.T, kv map[string]string) {
	for _, k := range []string{"DATABASE_URL", "NOTIFY_SHOP_ID", "NOTIFY_APP_URL", "NOTIFY_TO", "NOTIFY_FROM", "SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASS"} {
		t.Setenv(k, kv[k])
	}
}

func TestLoadNotifyConfig(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x", "NOTIFY_SHOP_ID": "1", "NOTIFY_APP_URL": "https://example.com"}

	setNotifyEnv(t, base)
	if _, err := loadNotifyConfig(nil, true); err != nil {
		t.Errorf("--dry-run では SMTP の設定がなくても動くはず：%v", err)
	}

	full := map[string]string{"NOTIFY_TO": "to@example.com", "NOTIFY_FROM": "from@example.com", "SMTP_HOST": "smtp.example.com", "SMTP_PORT": "587", "SMTP_USER": "user-value", "SMTP_PASS": ""}
	for k, v := range base {
		full[k] = v
	}
	setNotifyEnv(t, full)
	_, err := loadNotifyConfig(nil, false)
	if err == nil || !strings.Contains(err.Error(), "SMTP_PASS") {
		t.Errorf("SMTP_PASS がないことを伝えるはず：%v", err)
	}
	if err != nil && (strings.Contains(err.Error(), "user-value") || strings.Contains(err.Error(), "to@example.com")) {
		t.Errorf("エラーに設定の値を出さない：%v", err)
	}

	full["SMTP_PASS"] = "pass-value"
	setNotifyEnv(t, full)
	cfg, err := loadNotifyConfig(nil, false)
	if err != nil || cfg.ShopID != 1 || cfg.SMTP.Host != "smtp.example.com" || cfg.SMTP.Pass != "pass-value" || cfg.To != "to@example.com" {
		t.Errorf("全部そろえば読めるはず：%+v %v", cfg, err)
	}

	for _, bad := range []string{"0", "abc", ""} {
		b := map[string]string{"DATABASE_URL": "postgres://x", "NOTIFY_SHOP_ID": bad, "NOTIFY_APP_URL": "https://example.com"}
		setNotifyEnv(t, b)
		if _, err := loadNotifyConfig(nil, true); err == nil {
			t.Errorf("NOTIFY_SHOP_ID=%q はエラーのはず", bad)
		}
	}
}
