package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoadConfig_AuthMode(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		wantErr bool
		check   func(t *testing.T, c config)
	}{
		{"AUTH_MODE なし", map[string]string{"DEV_SHOP_ID": "1", "DEV_USER_SUB": "u"}, true, nil},
		{"AUTH_MODE が oauth", map[string]string{"AUTH_MODE": "oauth", "DEV_SHOP_ID": "1", "DEV_USER_SUB": "u"}, true, nil},
		{"dev に COGNITO が混ざる", map[string]string{"AUTH_MODE": "dev", "DEV_SHOP_ID": "1", "DEV_USER_SUB": "u", "COGNITO_CLIENT_ID": "x"}, true, nil},
		{"dev で DEV_SHOP_ID なし", map[string]string{"AUTH_MODE": "dev", "DEV_USER_SUB": "u"}, true, nil},
		{"dev で DEV_USER_SUB なし", map[string]string{"AUTH_MODE": "dev", "DEV_SHOP_ID": "1"}, true, nil},
		{"dev", map[string]string{"AUTH_MODE": "dev", "DEV_SHOP_ID": "3", "DEV_USER_SUB": "u"}, false, func(t *testing.T, c config) {
			if c.AuthMode != "dev" || c.DevShopID != 3 || c.DevUserSub != "u" {
				t.Errorf("値が違います：%+v", c)
			}
		}},
		{"cognito（DEV_* なし）", map[string]string{"AUTH_MODE": "cognito", "COGNITO_REGION": "ap-northeast-1", "COGNITO_USER_POOL_ID": "p", "COGNITO_CLIENT_ID": "c"}, false, func(t *testing.T, c config) {
			if c.AuthMode != "cognito" || c.CognitoRegion != "ap-northeast-1" || c.CognitoUserPoolID != "p" || c.CognitoClientID != "c" {
				t.Errorf("値が違います：%+v", c)
			}
		}},
		{"cognito で COGNITO_USER_POOL_ID なし", map[string]string{"AUTH_MODE": "cognito", "COGNITO_REGION": "ap-northeast-1", "COGNITO_CLIENT_ID": "c"}, true, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// .env や外の環境変数の影響を受けないよう、関係する値を全部いったん空にする
			for _, k := range []string{"AUTH_MODE", "DEV_SHOP_ID", "DEV_USER_SUB", "COGNITO_REGION", "COGNITO_USER_POOL_ID", "COGNITO_CLIENT_ID", "API_ADDR"} {
				t.Setenv(k, "")
			}
			t.Setenv("DATABASE_URL", "postgres://example")
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			c, err := loadConfigFrom(nil)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("エラーになるはずです：%+v", c)
				}
				return
			}
			if err != nil {
				t.Fatalf("エラーになりました：%v", err)
			}
			tc.check(t, c)
		})
	}
}

type fakeAuth struct {
	sub, username string
	err           error
}

func (f fakeAuth) Authenticate(*http.Request) (string, string, error) {
	return f.sub, f.username, f.err
}

func TestRequireIdentity(t *testing.T) {
	var got identity
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = identityFrom(r)
		w.WriteHeader(http.StatusNoContent)
	})
	shop7 := func(context.Context, string) (int64, error) { return 7, nil }
	noShop := func(context.Context, string) (int64, error) { return 0, errNoShop }

	t.Run("認証に失敗すると 401", func(t *testing.T) {
		rec := httptest.NewRecorder()
		requireIdentity(fakeAuth{err: errUnauthorized}, shop7, next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("401 になりません：%d", rec.Code)
		}
		mustContain(t, rec.Body.String(), `"code":"UNAUTHORIZED"`)
	})
	t.Run("お店がないと 403", func(t *testing.T) {
		rec := httptest.NewRecorder()
		requireIdentity(fakeAuth{sub: "s"}, noShop, next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("403 になりません：%d", rec.Code)
		}
		mustContain(t, rec.Body.String(), `"code":"NO_SHOP"`)
		mustContain(t, rec.Body.String(), "このアカウントにはお店が登録されていません。管理者に連絡してください")
	})
	t.Run("お店の決定で思わぬエラーなら 500（中身は返さない）", func(t *testing.T) {
		rec := httptest.NewRecorder()
		boom := func(context.Context, string) (int64, error) { return 0, errors.New("pq: secret") }
		requireIdentity(fakeAuth{sub: "s"}, boom, next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("500 で中身を隠す形になりません：%d %s", rec.Code, rec.Body.String())
		}
	})
	t.Run("成功すると next で利用者が取れる", func(t *testing.T) {
		got = identity{}
		rec := httptest.NewRecorder()
		requireIdentity(fakeAuth{sub: "sub-1", username: "u"}, shop7, next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("next に進みません：%d", rec.Code)
		}
		if got != (identity{ShopID: 7, Sub: "sub-1", Username: "u"}) {
			t.Fatalf("利用者が違います：%+v", got)
		}
	})
}
