package main

// GET /api/me：ログイン中の人（通行証の sub・username）を返す。お店は引かない
// shop_users にまだない人でも 200 を返せるよう、通行証だけを確かめる（requireToken）

import (
	"context"
	"net/http"
)

// 通行証だけを確かめる（shop_users は見ない）。失敗は 401。ShopID は 0 のまま
func requireToken(a authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sub, username, err := a.Authenticate(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "ログインしてください", nil)
			return
		}
		ctx := context.WithValue(r.Context(), identityKey{}, identity{Sub: sub, Username: username})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func meHandler(w http.ResponseWriter, r *http.Request) {
	id := identityFrom(r)
	writeJSON(w, http.StatusOK, map[string]string{"sub": id.Sub, "username": id.Username})
}
