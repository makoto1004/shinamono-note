package main

// 要求ごとの「利用者」（どのお店の、だれか）
// 認証（だれか）は authenticator、お店の決定は shopResolver が受け持ち、
// ハンドラーは identityFrom(r) だけを見る。dev のときは固定の値、cognito のときは Token から決まる（Task 2）

import (
	"context"
	"errors"
	"log"
	"net/http"
)

var (
	errUnauthorized = errors.New("認証できません")
	errNoShop       = errors.New("お店が決まりません")
)

type identity struct {
	ShopID   int64
	Sub      string
	Username string
}

// 要求から「だれか」を決める。失敗は errUnauthorized を返す
type authenticator interface {
	Authenticate(r *http.Request) (sub, username string, err error)
}

// sub から、使うお店を決める。見つからないときは errNoShop を返す
type shopResolver func(ctx context.Context, sub string) (shopID int64, err error)

// context のキー（ほかの部品の値とぶつからないよう、非公開の型にする）
type identityKey struct{}

func requireIdentity(a authenticator, shop shopResolver, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sub, username, err := a.Authenticate(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "ログインしてください", nil)
			return
		}
		shopID, err := shop(r.Context(), sub)
		if err != nil {
			if errors.Is(err, errNoShop) {
				writeError(w, http.StatusForbidden, "NO_SHOP", "このアカウントに使えるお店がありません。お店の管理者に確かめてください", nil)
				return
			}
			writeInternal(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), identityKey{}, identity{ShopID: shopID, Sub: sub, Username: username})
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ハンドラーから利用者を取る。requireIdentity を通っていないときは、お店 0 の空の値（何も見えない）
func identityFrom(r *http.Request) identity {
	id, ok := r.Context().Value(identityKey{}).(identity)
	if !ok {
		log.Printf("%s %s：利用者が決まっていません", r.Method, r.URL.Path)
	}
	return id
}

// dev：ログインなし。いつも同じ利用者（DEV_USER_SUB）として扱う。本番では使わない
type devAuth struct{ sub string }

func (d devAuth) Authenticate(*http.Request) (string, string, error) {
	return d.sub, "dev", nil
}

// dev：いつも同じお店（DEV_SHOP_ID）を使う
func devShop(id int64) shopResolver {
	return func(context.Context, string) (int64, error) { return id, nil }
}
