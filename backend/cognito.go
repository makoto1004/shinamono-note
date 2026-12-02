package main

// Cognito の通行証（アクセストークン）の確かめと、sub からお店を決める部分
// 確かめること：署名（RS256・Cognito の公開鍵）・iss・exp・token_use=access・client_id・sub が uuid の形

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

// Cognito の発行元（iss）。公開鍵の置き場所は issuer + "/.well-known/jwks.json"
func cognitoIssuer(region, poolID string) string {
	return "https://cognito-idp." + region + ".amazonaws.com/" + poolID
}

func cognitoJWKSURL(issuer string) string {
	return issuer + "/.well-known/jwks.json"
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type cognitoAuth struct {
	issuer   string
	clientID string
	keyfunc  keyfunc.Keyfunc
}

// 起動時に公開鍵（JWKS）を取る。取れなければエラー。
// 知らない kid の通行証が来たときは、keyfunc が（間隔を空けて）取り直す。ctx を閉じると取り直しの処理も止まる
func newCognitoAuth(ctx context.Context, issuer, jwksURL, clientID string) (*cognitoAuth, error) {
	// keyfunc の既定は、最初の取得に失敗してもエラーにしない。起動時に確かめたいので、失敗をエラーにする
	failOnFirst := false
	kf, err := keyfunc.NewDefaultOverrideCtx(ctx, []string{jwksURL}, keyfunc.Override{NoErrorReturnFirstHTTPReq: &failOnFirst})
	if err != nil {
		return nil, fmt.Errorf("JWKS を取れません：%w", err)
	}
	return &cognitoAuth{issuer: issuer, clientID: clientID, keyfunc: kf}, nil
}

// Authorization: Bearer <通行証> を確かめる。どの失敗も errUnauthorized
func (c *cognitoAuth) Authenticate(r *http.Request) (string, string, error) {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	raw = strings.TrimSpace(raw)
	if !ok || raw == "" {
		return "", "", errUnauthorized
	}
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(raw, claims, c.keyfunc.KeyfuncCtx(r.Context()),
		jwt.WithValidMethods([]string{"RS256"}),
		jwt.WithIssuer(c.issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return "", "", errUnauthorized
	}
	if tu, _ := claims["token_use"].(string); tu != "access" {
		return "", "", errUnauthorized
	}
	if cid, _ := claims["client_id"].(string); cid != c.clientID {
		return "", "", errUnauthorized
	}
	sub, _ := claims["sub"].(string)
	if !uuidPattern.MatchString(sub) {
		return "", "", errUnauthorized
	}
	username, _ := claims["username"].(string)
	return sub, username, nil
}

// shop_users から、sub に結びついたお店を引く。ないときは errNoShop
func dbShop(db *sql.DB) shopResolver {
	return func(ctx context.Context, sub string) (int64, error) {
		var shopID int64
		err := db.QueryRowContext(ctx, `SELECT shop_id FROM shop_users WHERE user_sub = $1`, sub).Scan(&shopID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, errNoShop
		}
		if err != nil {
			return 0, err
		}
		return shopID, nil
	}
}
