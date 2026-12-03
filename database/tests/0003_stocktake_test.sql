-- 0003_stocktake.sql の決まり（棚卸しの種類・回と商品ごとのズレの表）が効くかを確かめる
-- 使い方：0001・0002・0003 を流したばかりの空のデータベースで実行する。最後に ROLLBACK する
-- 失敗すると ERROR で止まる。最後まで進めば「すべて合格」と出る

BEGIN;

INSERT INTO shops (name) VALUES ('みどりの小店'), ('となりの小店');
CREATE TEMP TABLE t_shop AS
    SELECT (SELECT id FROM shops WHERE name = 'みどりの小店') AS a,
           (SELECT id FROM shops WHERE name = 'となりの小店') AS b;

INSERT INTO products (shop_id, code, name, stock, reorder_point, cost_price)
SELECT a, 'CF-001', 'ブレンドコーヒー豆 200g', 24, 10, 600 FROM t_shop;
INSERT INTO products (shop_id, code, name, stock, reorder_point)
SELECT b, 'B-001', 'となりの店の商品', 10, 5 FROM t_shop;

CREATE FUNCTION pg_temp.expect_error(label TEXT, sql TEXT) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    BEGIN
        EXECUTE sql;
    EXCEPTION WHEN OTHERS THEN
        RAISE NOTICE '合格：%（%）', label, SQLERRM;
        RETURN;
    END;
    RAISE EXCEPTION '不合格：% がエラーになりませんでした', label;
END;
$$;

CREATE FUNCTION pg_temp.mv(p_code TEXT, p_kind TEXT, p_qty INT, p_after INT,
                           p_corrects BIGINT DEFAULT NULL, p_replaces BIGINT DEFAULT NULL) RETURNS BIGINT
LANGUAGE sql AS $$
    INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, corrects_id, replaces_id, created_by)
    SELECT p.shop_id, p.id, p_kind, p_qty, p_after, p_corrects, p_replaces, '00000000-0000-4000-8000-000000000001'
    FROM products p WHERE p.code = p_code
    RETURNING id
$$;

-- ===== 棚卸しの記録（種類 count） =====
CREATE TEMP TABLE t_mv AS SELECT pg_temp.mv('CF-001', 'count', 22, 22) AS count_id,
                                 pg_temp.mv('CF-001', 'count', 0, 0) AS zero_id;   -- 0 個も入れられる
SELECT pg_temp.expect_error('入荷で数 0', $q$SELECT pg_temp.mv('CF-001', 'in', 0, 0)$q$);
SELECT pg_temp.expect_error('棚卸しの行が訂正の取り消しを持つ',
    $q$SELECT pg_temp.mv('CF-001', 'count', 5, 5, (SELECT count_id FROM t_mv))$q$);
SELECT pg_temp.expect_error('棚卸しの行を取り消す（corrects_id で指す）',
    $q$SELECT pg_temp.mv('CF-001', 'in', 2, 24, (SELECT count_id FROM t_mv))$q$);
SELECT pg_temp.expect_error('棚卸しの行の訂正後（replaces_id で指す）',
    $q$SELECT pg_temp.mv('CF-001', 'out', 2, 20, NULL, (SELECT count_id FROM t_mv))$q$);

-- ===== 回と商品ごとのズレ =====
INSERT INTO stocktakes (shop_id, business_date, counted_count, diff_count, loss_total, missing_cost_count, created_by)
SELECT a, '2026-11-30', 3, 1, -1200, 0, '00000000-0000-4000-8000-000000000001' FROM t_shop;
CREATE TEMP TABLE t_st AS SELECT id FROM stocktakes;

CREATE FUNCTION pg_temp.item(p_book INT, p_counted INT, p_diff INT, p_cost INT, p_value BIGINT,
                             p_product TEXT DEFAULT 'CF-001', p_mv BIGINT DEFAULT NULL) RETURNS void
LANGUAGE sql AS $$
    INSERT INTO stocktake_items (stocktake_id, shop_id, product_id, book_stock, counted, diff, cost_price, diff_value, movement_id)
    SELECT (SELECT id FROM t_st), (SELECT a FROM t_shop), p.id, p_book, p_counted, p_diff, p_cost, p_value,
           COALESCE(p_mv, pg_temp.mv('CF-001', 'count', p_counted, p_counted))
    FROM products p WHERE p.code = p_product
$$;

SELECT pg_temp.item(24, 22, -2, 600, -1200, 'CF-001', (SELECT count_id FROM t_mv));  -- 正しい行は入る
SELECT pg_temp.expect_error('ズレ 0 の行', $q$SELECT pg_temp.item(5, 5, 0, 600, 0)$q$);
SELECT pg_temp.expect_error('ズレが 数えた数 − 帳簿 と違う', $q$SELECT pg_temp.item(5, 7, 3, 600, 1800)$q$);
SELECT pg_temp.expect_error('ズレの金額が ズレ × 仕入れ価格 と違う', $q$SELECT pg_temp.item(5, 7, 2, 600, 1000)$q$);
SELECT pg_temp.expect_error('仕入れ価格がないのに金額がある', $q$SELECT pg_temp.item(5, 7, 2, NULL, 1200)$q$);
SELECT pg_temp.expect_error('ほかのお店の商品', $q$SELECT pg_temp.item(5, 7, 2, NULL, NULL, 'B-001')$q$);
SELECT pg_temp.expect_error('同じ回に同じ商品を 2 回', $q$SELECT pg_temp.item(5, 7, 2, NULL, NULL)$q$);

-- ===== 直さない・消さない =====
SELECT pg_temp.expect_error('回を直す', $q$UPDATE stocktakes SET loss_total = 0$q$);
SELECT pg_temp.expect_error('回を消す', $q$DELETE FROM stocktakes$q$);
SELECT pg_temp.expect_error('商品ごとのズレを直す', $q$UPDATE stocktake_items SET note = 'x'$q$);
SELECT pg_temp.expect_error('商品ごとのズレを消す', $q$DELETE FROM stocktake_items$q$);

DO $$
BEGIN
    RAISE NOTICE 'すべて合格';
END;
$$;

ROLLBACK;
