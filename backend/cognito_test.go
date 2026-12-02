package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testIssuer   = "https://cognito-idp.ap-northeast-1.amazonaws.com/ap-northeast-1_TEST"
	testClientID = "test-client-id"
	testSub      = "11111111-2222-4333-8444-555555555555"
	testKID      = "kid-1"
)

func newRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// テスト用の JWKS を出すサーバー（kid は testKID）
func jwksServer(t *testing.T, pub *rsa.PublicKey) *httptest.Server {
	t.Helper()
	b64 := base64.RawURLEncoding.EncodeToString
	body, _ := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "RSA", "alg": "RS256", "use": "sig", "kid": testKID,
		"n": b64(pub.N.Bytes()), "e": b64(big.NewInt(int64(pub.E)).Bytes()),
	}}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func validClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss": testIssuer, "sub": testSub, "username": "owner1",
		"token_use": "access", "client_id": testClientID,
		"exp": time.Now().Add(time.Hour).Unix(),
	}
}

func signToken(t *testing.T, key *rsa.PrivateKey, claims jwt.MapClaims) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = testKID
	s, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newTestCognitoAuth(t *testing.T, key *rsa.PrivateKey) *cognitoAuth {
	t.Helper()
	srv := jwksServer(t, &key.PublicKey)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	a, err := newCognitoAuth(ctx, testIssuer, srv.URL, testClientID)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func requestWithAuth(h string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if h != "" {
		r.Header.Set("Authorization", h)
	}
	return r
}

func TestCognitoIssuer(t *testing.T) {
	if got := cognitoIssuer("ap-northeast-1", "ap-northeast-1_AbC"); got != "https://cognito-idp.ap-northeast-1.amazonaws.com/ap-northeast-1_AbC" {
		t.Fatalf("issuer が違います：%s", got)
	}
}

func TestCognitoAuthenticate(t *testing.T) {
	key := newRSAKey(t)
	other := newRSAKey(t)
	a := newTestCognitoAuth(t, key)

	with := func(mod func(c jwt.MapClaims)) string {
		c := validClaims()
		mod(c)
		return signToken(t, key, c)
	}
	hs256 := func() string {
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, validClaims())
		tok.Header["kid"] = testKID
		s, _ := tok.SignedString([]byte("x"))
		return s
	}

	t.Run("正しい通行証", func(t *testing.T) {
		sub, name, err := a.Authenticate(requestWithAuth("Bearer " + signToken(t, key, validClaims())))
		if err != nil || sub != testSub || name != "owner1" {
			t.Fatalf("sub=%q name=%q err=%v", sub, name, err)
		}
	})

	bad := map[string]string{
		"別の鍵の署名":          signToken(t, other, validClaims()),
		"iss 違い":          with(func(c jwt.MapClaims) { c["iss"] = "https://example.com/x" }),
		"token_use が id":  with(func(c jwt.MapClaims) { c["token_use"] = "id" }),
		"client_id 違い":    with(func(c jwt.MapClaims) { c["client_id"] = "other" }),
		"exp が過去":         with(func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }),
		"exp なし":          with(func(c jwt.MapClaims) { delete(c, "exp") }),
		"sub が uuid ではない": with(func(c jwt.MapClaims) { c["sub"] = "not-a-uuid" }),
		"HS256 で署名":       hs256(),
		"ただの文字列":          "garbage",
	}
	for name, token := range bad {
		t.Run(name, func(t *testing.T) {
			if _, _, err := a.Authenticate(requestWithAuth("Bearer " + token)); !errors.Is(err, errUnauthorized) {
				t.Fatalf("errUnauthorized になりません：%v", err)
			}
		})
	}
	for name, h := range map[string]string{"Authorization なし": "", "Bearer のあと空": "Bearer ", "Bearer でない": "Basic abc"} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := a.Authenticate(requestWithAuth(h)); !errors.Is(err, errUnauthorized) {
				t.Fatalf("errUnauthorized になりません：%v", err)
			}
		})
	}
}

func TestNewCognitoAuth_JWKSが取れなければエラー(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := newCognitoAuth(ctx, testIssuer, srv.URL, testClientID); err == nil {
		t.Fatal("エラーになるはずです")
	}
}
