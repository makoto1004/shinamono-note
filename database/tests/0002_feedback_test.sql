-- 0002_feedback.sql の決まり（発注の取り消し・訂正の取り消しと訂正後）が効くかを確かめる
-- 使い方：0001_init.sql と 0002_feedback.sql を流したばかりの空のデータベースで実行する。最後に ROLLBACK する
-- 失敗すると ERROR で止まる。最後まで進めば「すべて合格」と出る

BEGIN;

INSERT INTO shops (name) VALUES ('みどりの小店'), ('となりの小店');
CREATE TEMP TABLE t_shop AS
    SELECT (SELECT id FROM shops WHERE name = 'みどりの小店') AS a,
           (SELECT id FROM shops WHERE name = 'となりの小店') AS b;

INSERT INTO products (shop_id, code, name, stock, reorder_point, cost_price, sale_price)
SELECT a, 'CF-001', 'ブレンドコーヒー豆 200g', 20, 10, 600, 1200 FROM t_shop;
INSERT INTO products (shop_id, code, name, stock, reorder_point)
SELECT a, 'CF-003', 'カフェインレス豆 200g', 10, 5 FROM t_shop;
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

-- ===== 発注の取り消し（R9） =====
UPDATE products SET order_canceled_at = now() WHERE code = 'CF-001';                -- 取り消した日時は入れられる
SELECT pg_temp.expect_error('発注済みと取り消しを同時に持つ',
    $q$UPDATE products SET ordered_at = now() WHERE code = 'CF-001'$q$);
SELECT pg_temp.expect_error('販売終了の商品に取り消しの日時',
    $q$UPDATE products SET status = 'ended' WHERE code = 'CF-001'$q$);
UPDATE products SET order_canceled_at = NULL, ordered_at = now() WHERE code = 'CF-001'; -- 発注し直すと空に戻す
UPDATE products SET ordered_at = NULL WHERE code = 'CF-001';

-- ===== 訂正（R7） =====
-- 出荷 8（在庫 20 → 12）を、出荷 5 に直す
CREATE TEMP TABLE t_mv AS SELECT pg_temp.mv('CF-001', 'out', 8, 12) AS out_id;

-- 取り消しのない訂正後は、トランザクションの終わりに止まる（ここでは確かめをすぐ行う設定にして確かめる）
SELECT pg_temp.expect_error('取り消しのない訂正後',
    $q$SET CONSTRAINTS stock_movements_replacement_has_reversal IMMEDIATE; SELECT pg_temp.mv('CF-001', 'out', 5, 7, NULL, (SELECT out_id FROM t_mv))$q$);
SET CONSTRAINTS stock_movements_replacement_has_reversal DEFERRED;
SELECT pg_temp.mv('CF-001', 'in', 8, 20, (SELECT out_id FROM t_mv));                  -- 取り消し（入荷 8）
SELECT pg_temp.mv('CF-001', 'out', 5, 15, NULL, (SELECT out_id FROM t_mv));           -- 訂正後（出荷 5）

SELECT pg_temp.expect_error('同じ記録を 2 回取り消す',
    $q$SELECT pg_temp.mv('CF-001', 'in', 8, 23, (SELECT out_id FROM t_mv))$q$);
SELECT pg_temp.expect_error('同じ記録に訂正後を 2 つ',
    $q$SELECT pg_temp.mv('CF-001', 'out', 1, 14, NULL, (SELECT out_id FROM t_mv))$q$);
SELECT pg_temp.expect_error('取り消しの記録を取り消す',
    $q$SELECT pg_temp.mv('CF-001', 'out', 8, 7, (SELECT id FROM stock_movements WHERE corrects_id = (SELECT out_id FROM t_mv)))$q$);
SELECT pg_temp.expect_error('取り消しと訂正後を 1 つの記録で',
    $q$SELECT pg_temp.mv('CF-001', 'in', 1, 16, (SELECT out_id FROM t_mv), (SELECT out_id FROM t_mv))$q$);
SELECT pg_temp.expect_error('登録の種類で訂正後',
    $q$SELECT pg_temp.mv('CF-001', 'initial', 1, 1, NULL, (SELECT out_id FROM t_mv))$q$);

-- 商品を間違えた：CF-001 に出荷 2 → 本当は CF-003（訂正後は別の商品でよい）
CREATE TEMP TABLE t_mv2 AS SELECT pg_temp.mv('CF-001', 'out', 2, 13) AS out_id;
SELECT pg_temp.mv('CF-001', 'in', 2, 15, (SELECT out_id FROM t_mv2));
SELECT pg_temp.mv('CF-003', 'out', 2, 8, NULL, (SELECT out_id FROM t_mv2));

-- 訂正後の記録は、またふつうに訂正できる
SELECT pg_temp.mv('CF-003', 'in', 2, 10, (SELECT id FROM stock_movements WHERE replaces_id = (SELECT out_id FROM t_mv2)));

-- 別のお店：まだ訂正後のない記録（取り消しだけ済み）を使い、ほかの決まりに先に当たらないようにする
CREATE TEMP TABLE t_mv3 AS SELECT pg_temp.mv('CF-003', 'out', 1, 9) AS out_id;
SELECT pg_temp.mv('CF-003', 'in', 1, 10, (SELECT out_id FROM t_mv3));
SELECT pg_temp.expect_error('別のお店の記録を訂正後のもとにする',
    $q$SELECT pg_temp.mv('B-001', 'out', 1, 9, NULL, (SELECT out_id FROM t_mv3))$q$);

-- 0001 の決まりは今も効く
SELECT pg_temp.expect_error('記録を書き換える',
    $q$UPDATE stock_movements SET quantity = 1$q$);
SELECT pg_temp.expect_error('取り消しが同じ向き',
    $q$SELECT pg_temp.mv('CF-001', 'out', 5, 10, (SELECT id FROM stock_movements WHERE replaces_id = (SELECT out_id FROM t_mv)))$q$);

-- 訂正後 → 取り消し の順でも入れられる（入荷の数を直すとき、在庫が途中でマイナスにならないように）
CREATE TEMP TABLE t_mv4 AS SELECT pg_temp.mv('CF-003', 'in', 4, 14) AS in_id;
SELECT pg_temp.mv('CF-003', 'in', 3, 17, NULL, (SELECT in_id FROM t_mv4));
SELECT pg_temp.mv('CF-003', 'out', 4, 13, (SELECT in_id FROM t_mv4));
SET CONSTRAINTS ALL IMMEDIATE;   -- ここで終わりの確かめを行う（エラーにならない）

-- 営業日の列（2026-11-29）
SELECT pg_temp.expect_error('営業日が日付でない', $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, business_date, created_by) SELECT shop_id, id, 'out', 1, 0, 'あした', '00000000-0000-4000-8000-000000000001' FROM products WHERE code = 'CF-003'$q$);

DO $$
BEGIN
    RAISE NOTICE '合格：正しい訂正は通る';
    RAISE NOTICE 'すべて合格';
END;
$$;

ROLLBACK;
