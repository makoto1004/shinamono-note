package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMe(t *testing.T) {
	key := newRSAKey(t)
	a := newTestCognitoAuth(t, key)
	// shop_users にない sub でも /api/me は 200（お店は引かない）。通常の API は 403 になる
	h := newHandler(testDB, testConfig(), a, dbShop(testDB))

	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, key, validClaims()))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("200 になりません：%d %s", rec.Code, rec.Body.String())
	}
	mustContain(t, rec.Body.String(), `"sub":"`+testSub+`"`)
	mustContain(t, rec.Body.String(), `"username":"owner1"`)

	req = httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req.Header.Set("Authorization", "Bearer "+signToken(t, key, validClaims()))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("お店なしは 403 のはず：%d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("通行証なしは 401 のはず：%d", rec.Code)
	}
}

func TestDBShop(t *testing.T) {
	const sub = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	if _, err := testDB.Exec(`INSERT INTO shop_users (user_sub, shop_id) VALUES ($1, $2)`, sub, testShopID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { testDB.Exec(`DELETE FROM shop_users WHERE user_sub = $1`, sub) })

	r := dbShop(testDB)
	got, err := r(context.Background(), sub)
	if err != nil || got != testShopID {
		t.Fatalf("got=%d err=%v", got, err)
	}
	if _, err := r(context.Background(), "99999999-bbbb-4ccc-8ddd-eeeeeeeeeeee"); !errors.Is(err, errNoShop) {
		t.Fatalf("errNoShop になりません：%v", err)
	}
}
