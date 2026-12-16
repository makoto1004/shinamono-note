package main

// テストの準備：開発用の DB とは別の sorosoro_test を毎回作り直して使う
// （在庫の記録は消せない決まりなので、開発用の DB にテストのデータを残さないため）

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/joho/godotenv"
)

const testDBName = "sorosoro_test"

// テストで使うお店（TestMain で作る）
var (
	testDB         *sql.DB
	testShopID     int64 // ログインの代わりに使うお店
	otherShopID    int64 // となりのお店（データが混ざらないかを確かめる）
	testUserSub    = "00000000-0000-4000-8000-000000000001"
	migrationFiles = []string{"../database/migrations/0001_init.sql", "../database/migrations/0002_feedback.sql", "../database/migrations/0003_stocktake.sql", "../database/migrations/0004_stocktake_advice.sql", "../database/migrations/0005_product_icon.sql", "../database/migrations/0006_feedback3.sql", "../database/migrations/0007_purchase_order.sql"}
)

func TestMain(m *testing.M) {
	_ = godotenv.Load("../.env")
	base := os.Getenv("DATABASE_URL")
	if base == "" {
		fmt.Println("DATABASE_URL がありません。リポジトリの直下の .env に書いてからテストしてください")
		os.Exit(1)
	}
	if err := resetTestDB(base); err != nil {
		fmt.Println("テスト用の DB を作れませんでした：", err)
		os.Exit(1)
	}
	code := m.Run()
	testDB.Close()
	os.Exit(code)
}

// sorosoro_test を消して作り直し、0001〜0007 の SQL を流して、お店を 2 つ入れる
func resetTestDB(base string) error {
	admin, err := sql.Open("postgres", base)
	if err != nil {
		return err
	}
	defer admin.Close()
	if _, err := admin.Exec("DROP DATABASE IF EXISTS " + testDBName + " WITH (FORCE)"); err != nil {
		return err
	}
	if _, err := admin.Exec("CREATE DATABASE " + testDBName); err != nil {
		return err
	}

	u, err := url.Parse(base)
	if err != nil {
		return err
	}
	u.Path = "/" + testDBName
	testDB, err = sql.Open("postgres", u.String())
	if err != nil {
		return err
	}
	for _, f := range migrationFiles {
		ddl, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if _, err := testDB.Exec(string(ddl)); err != nil {
			return fmt.Errorf("%s：%w", f, err)
		}
	}
	if err := testDB.QueryRow(`INSERT INTO shops (name) VALUES ('テストの小店') RETURNING id`).Scan(&testShopID); err != nil {
		return err
	}
	return testDB.QueryRow(`INSERT INTO shops (name) VALUES ('となりの小店') RETURNING id`).Scan(&otherShopID)
}

// テストごとに商品を空にする（記録は消せないので、テストの間は TRUNCATE で表ごと空にする）
func clearProducts(t *testing.T) {
	t.Helper()
	if _, err := testDB.Exec(`TRUNCATE stocktake_advices, ai_usages, stocktake_items, stocktakes, stock_movements, products RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
}

func testConfig() config {
	return config{AuthMode: "dev", DevShopID: testShopID, DevUserSub: testUserSub}
}

// テスト用のハンドラー：ログインの代わりに、テストのお店・利用者で動く
func testHandler() http.Handler {
	return newHandler(testDB, testConfig(), devAuth{sub: testUserSub}, devShop(testShopID))
}

func mustContain(t *testing.T, body, want string) {
	t.Helper()
	if !strings.Contains(body, want) {
		t.Fatalf("返ってきた内容に %q がありません：%s", want, body)
	}
}
