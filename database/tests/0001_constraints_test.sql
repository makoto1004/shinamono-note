-- 0001_init.sql の決まり（制約）が効くかを確かめる
-- 使い方：作り直したばかりの空のデータベースで実行する。最後に ROLLBACK するので、データは残らない
-- 失敗すると ERROR で止まる。最後まで進めば「すべて合格」と出る

BEGIN;

-- 架空のデータ（お店は 2 つ。記録した人は、架空の Cognito の利用者 ID）
INSERT INTO shops (name) VALUES ('みどりの小店'), ('となりの小店');
CREATE TEMP TABLE t_shop AS
    SELECT (SELECT id FROM shops WHERE name = 'みどりの小店') AS a,
           (SELECT id FROM shops WHERE name = 'となりの小店') AS b;

INSERT INTO shop_users (user_sub, shop_id)
SELECT '00000000-0000-4000-8000-000000000001', a FROM t_shop;

INSERT INTO products (shop_id, code, name, stock, reorder_point, supplier, cost_price, sale_price, tax_rate)
SELECT a, 'CF-001', 'ブレンドコーヒー豆 200g', 24, 10, 'みどり珈琲焙煎所', 780, 1404, 8 FROM t_shop;
INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, created_by)
SELECT p.shop_id, p.id, 'initial', 24, 24, '登録時の在庫', '00000000-0000-4000-8000-000000000001'
FROM products p WHERE p.code = 'CF-001';

-- 「エラーになるはずの SQL」を実行し、ならなければ失敗にする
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

-- 商品
SELECT pg_temp.expect_error('R2 同じお店で同じ商品コード',
    $q$INSERT INTO products (shop_id, code, name, reorder_point) SELECT a, 'CF-001', '別の商品', 0 FROM t_shop$q$);
SELECT pg_temp.expect_error('R1 在庫をマイナスにする',
    $q$UPDATE products SET stock = -1 WHERE code = 'CF-001'$q$);
SELECT pg_temp.expect_error('お店のない商品',
    $q$INSERT INTO products (code, name, reorder_point) VALUES ('X-0', 'お店なし', 0)$q$);
SELECT pg_temp.expect_error('ないお店の商品',
    $q$INSERT INTO products (shop_id, code, name, reorder_point) VALUES (999999, 'X-0', 'ないお店', 0)$q$);
SELECT pg_temp.expect_error('販売中・販売終了以外の状態',
    $q$UPDATE products SET status = 'deleted'$q$);
SELECT pg_temp.expect_error('商品名が空白だけ',
    $q$INSERT INTO products (shop_id, code, name, reorder_point) SELECT a, 'X-1', '   ', 0 FROM t_shop$q$);
SELECT pg_temp.expect_error('商品名が 101 文字',
    format($q$INSERT INTO products (shop_id, code, name, reorder_point) SELECT a, 'X-2', %L, 0 FROM t_shop$q$, repeat('あ', 101)));
SELECT pg_temp.expect_error('仕入れ価格が上限を超える',
    $q$INSERT INTO products (shop_id, code, name, reorder_point, cost_price) SELECT a, 'X-3', '高い商品', 0, 10000000 FROM t_shop$q$);
SELECT pg_temp.expect_error('売値がマイナス',
    $q$INSERT INTO products (shop_id, code, name, reorder_point, sale_price) SELECT a, 'X-4', '売値マイナス', 0, -1 FROM t_shop$q$);
SELECT pg_temp.expect_error('税率が 8・10 以外',
    $q$INSERT INTO products (shop_id, code, name, reorder_point, tax_rate) SELECT a, 'X-5', '税率5', 0, 5 FROM t_shop$q$);

-- 在庫の記録
SELECT pg_temp.expect_error('R6 入荷の数が 0',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by)
       SELECT p.shop_id, p.id, 'in', 0, 24, '00000000-0000-4000-8000-000000000001' FROM products p WHERE p.code = 'CF-001'$q$);
SELECT pg_temp.expect_error('記録したあとの在庫がマイナス',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by)
       SELECT p.shop_id, p.id, 'out', 30, -6, '00000000-0000-4000-8000-000000000001' FROM products p WHERE p.code = 'CF-001'$q$);
SELECT pg_temp.expect_error('種類の表にない記録の種類',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by)
       SELECT p.shop_id, p.id, 'adjust', 1, 24, '00000000-0000-4000-8000-000000000001' FROM products p WHERE p.code = 'CF-001'$q$);
SELECT pg_temp.expect_error('記録したお店と商品のお店が違う',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by)
       SELECT t.b, p.id, 'in', 1, 25, '00000000-0000-4000-8000-000000000001' FROM products p, t_shop t WHERE p.code = 'CF-001'$q$);
SELECT pg_temp.expect_error('記録した人がない',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after)
       SELECT p.shop_id, p.id, 'in', 1, 25 FROM products p WHERE p.code = 'CF-001'$q$);
SELECT pg_temp.expect_error('記録した人が利用者 ID の形でない',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by)
       SELECT p.shop_id, p.id, 'in', 1, 25, 'owner' FROM products p WHERE p.code = 'CF-001'$q$);
SELECT pg_temp.expect_error('R5 記録を直す',
    $q$UPDATE stock_movements SET quantity = 1$q$);
SELECT pg_temp.expect_error('R5 記録を消す',
    $q$DELETE FROM stock_movements$q$);
SELECT pg_temp.expect_error('R5 記録のある商品を消す',
    $q$DELETE FROM products WHERE code = 'CF-001'$q$);
SELECT pg_temp.expect_error('使われている記録の種類を消す',
    $q$DELETE FROM movement_kinds WHERE code = 'initial'$q$);

-- お店と利用者
SELECT pg_temp.expect_error('1 人の利用者が 2 つのお店に入る',
    $q$INSERT INTO shop_users (user_sub, shop_id) SELECT '00000000-0000-4000-8000-000000000001', b FROM t_shop$q$);
SELECT pg_temp.expect_error('商品のあるお店を消す',
    $q$DELETE FROM shops WHERE name = 'みどりの小店'$q$);

-- 正しい操作は通ること
UPDATE products SET ordered_at = now() WHERE code = 'CF-001';   -- R9 発注済みの印を付ける
UPDATE products SET ordered_at = NULL WHERE code = 'CF-001';    -- R9 印を外す
INSERT INTO products (shop_id, code, name, reorder_point)       -- 別のお店なら同じ商品コードでもよい
SELECT b, 'CF-001', 'となりの店のコーヒー豆', 0 FROM t_shop;
INSERT INTO products (shop_id, code, name, reorder_point)       -- 大文字と小文字は別のコード
SELECT a, 'cf-001', '小文字のコードは別の商品', 0 FROM t_shop;
UPDATE products SET status = 'ended' WHERE code = 'cf-001';
SELECT pg_temp.expect_error('R9 販売終了の商品を発注済みにする',
    $q$UPDATE products SET ordered_at = now() WHERE code = 'cf-001'$q$);
INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, created_by)
SELECT p.shop_id, p.id, 'out', 3, 21, '11/17 販売分', '00000000-0000-4000-8000-000000000001'
FROM products p, t_shop t WHERE p.code = 'CF-001' AND p.shop_id = t.a;

-- 訂正（R7）：3 個のところを 3 個多く出荷した、と考えて、もとの出荷に入荷の訂正を足す
CREATE TEMP TABLE t_mv AS
    SELECT (SELECT m.id FROM stock_movements m JOIN products p ON p.id = m.product_id
             WHERE p.code = 'CF-001' AND m.kind = 'out') AS out_id,
           (SELECT m.id FROM stock_movements m JOIN products p ON p.id = m.product_id
             WHERE p.code = 'CF-001' AND m.kind = 'initial') AS initial_id;
SELECT pg_temp.expect_error('R7 登録の記録を訂正する',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, corrects_id, created_by)
       SELECT p.shop_id, p.id, 'out', 1, 20, t.initial_id, '00000000-0000-4000-8000-000000000001'
       FROM products p, t_mv t, t_shop s WHERE p.code = 'CF-001' AND p.shop_id = s.a$q$);
SELECT pg_temp.expect_error('R7 出荷の訂正に出荷を足す（同じ向き）',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, corrects_id, created_by)
       SELECT p.shop_id, p.id, 'out', 1, 20, t.out_id, '00000000-0000-4000-8000-000000000001'
       FROM products p, t_mv t, t_shop s WHERE p.code = 'CF-001' AND p.shop_id = s.a$q$);
SELECT pg_temp.expect_error('R7 別の商品の記録を訂正のもとにする',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, corrects_id, created_by)
       SELECT p.shop_id, p.id, 'in', 1, 1, t.out_id, '00000000-0000-4000-8000-000000000001'
       FROM products p, t_mv t, t_shop s WHERE p.code = 'cf-001' AND p.shop_id = s.a$q$);
SELECT pg_temp.expect_error('R7 訂正の記録を「登録」の種類にする',
    $q$INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, corrects_id, created_by)
       SELECT p.shop_id, p.id, 'initial', 3, 24, t.out_id, '00000000-0000-4000-8000-000000000001'
       FROM products p, t_mv t, t_shop s WHERE p.code = 'CF-001' AND p.shop_id = s.a$q$);
INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, corrects_id, created_by)
SELECT p.shop_id, p.id, 'in', 3, 24, '訂正：11/17 出荷の入れ間違い', t.out_id, '00000000-0000-4000-8000-000000000001'
FROM products p, t_mv t, t_shop s WHERE p.code = 'CF-001' AND p.shop_id = s.a;   -- 正しい訂正は通る
UPDATE products SET stock = 24 WHERE code = 'CF-001' AND shop_id = (SELECT a FROM t_shop);

INSERT INTO movement_kinds (code, label, direction) VALUES ('test_kind', '試しの種類', -1);  -- 種類は 1 行足すだけで増やせる
INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by)
SELECT p.shop_id, p.id, 'test_kind', 1, 20, '00000000-0000-4000-8000-000000000001'
FROM products p, t_shop t WHERE p.code = 'CF-001' AND p.shop_id = t.a;

DO $$
BEGIN
    IF (SELECT count(*) FROM stock_movements WHERE occurred_at IS NULL OR occurred_at <> created_at) <> 0 THEN
        RAISE EXCEPTION '不合格：起きた時刻が、届いた時刻と同じになっていません';
    END IF;
    IF (SELECT updated_at >= created_at FROM products WHERE code = 'cf-001') IS NOT TRUE THEN
        RAISE EXCEPTION '不合格：updated_at が更新されていません';
    END IF;
    RAISE NOTICE '合格：正しい操作は通る';
    RAISE NOTICE 'すべて合格';
END;
$$;

ROLLBACK;
