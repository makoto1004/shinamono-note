package main

// 毎朝のメール通知（2026-12-13）：載せる商品と入荷待ちの数を DB から読む。
// 残り少ない・未発注・入荷待ちの決め方は、商品一覧と同じ productColumns（DB の計算）を使う。

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var errNotifyNoShop = errors.New("NOTIFY_SHOP_ID のお店がありません")

func loadLowStockMail(ctx context.Context, db *sql.DB, shopID int64) (lowStockMail, error) {
	var m lowStockMail
	err := db.QueryRowContext(ctx, `SELECT name FROM shops WHERE id = $1`, shopID).Scan(&m.ShopName)
	if isNoRows(err) {
		return m, errNotifyNoShop
	}
	if err != nil {
		return m, fmt.Errorf("お店を読めません：%w", err)
	}
	rows, err := db.QueryContext(ctx, `SELECT `+productColumns+` FROM products WHERE shop_id = $1 ORDER BY code, id`, shopID)
	if err != nil {
		return m, fmt.Errorf("商品を読めません：%w", err)
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return m, fmt.Errorf("商品を読めません：%w", err)
		}
		switch p.OrderState {
		case "unordered":
			it := lowStockItem{Code: p.Code, Name: p.Name, Stock: p.Stock, ReorderPoint: p.ReorderPoint}
			if p.Supplier != nil {
				it.Supplier = *p.Supplier
			}
			m.Items = append(m.Items, it)
		case "waiting":
			m.WaitingCount++
		}
	}
	if err := rows.Err(); err != nil {
		return m, fmt.Errorf("商品を読めません：%w", err)
	}
	return m, nil
}
