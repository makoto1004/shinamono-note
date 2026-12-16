-- 0006_feedback3.sql（破損の種類・記録の値段の列）が効くかを確かめる
-- 使い方：0001・0002・0003・0005・0006 を流したばかりの空のデータベースで実行する。最後に ROLLBACK する
-- 失敗すると ERROR で止まる。最後まで進めば「すべて合格」と出る
-- 移行（0006 の前の記録に値段が入ること）は run-db-tests.ps1 の t6m の段で確かめる

BEGIN;

INSERT INTO shops (name) VALUES ('みどりの小店');
INSERT INTO shop_users (user_sub, shop_id)
SELECT '00000000-0000-0000-0000-000000000001', id FROM shops WHERE name = 'みどりの小店';

DO $$
DECLARE
    v_shop  BIGINT;
    v_prod  BIGINT;
    v_dir   SMALLINT;
    v_dmg   BIGINT;
    v_sub   UUID := '00000000-0000-0000-0000-000000000001';
    v_price INTEGER;
BEGIN
    SELECT id INTO v_shop FROM shops WHERE name = 'みどりの小店';

    -- (a) 破損の種類がある・向きは −1
    SELECT direction INTO v_dir FROM movement_kinds WHERE code = 'damage';
    IF v_dir IS DISTINCT FROM -1 THEN
        RAISE EXCEPTION '不合格：damage の種類（向き −1）がない（%）', v_dir;
    END IF;
    RAISE NOTICE '合格：破損の種類（向き −1）がある';

    INSERT INTO products (shop_id, code, name, stock, reorder_point, cost_price, sale_price)
    VALUES (v_shop, 'D-001', '破損の試し', 5, 0, 600, 1000) RETURNING id INTO v_prod;

    -- (b) 破損の記録が入る（値段も入る）
    INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by, sale_price, cost_price)
    VALUES (v_shop, v_prod, 'damage', 2, 3, v_sub, 1000, 600) RETURNING id INTO v_dmg;
    SELECT sale_price INTO v_price FROM stock_movements WHERE id = v_dmg;
    IF v_price IS DISTINCT FROM 1000 THEN
        RAISE EXCEPTION '不合格：記録の売値が読み出せない（%）', v_price;
    END IF;
    RAISE NOTICE '合格：破損の記録と値段が入る';

    -- (b) 在庫がマイナスになる記録は入らない
    BEGIN
        INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by)
        VALUES (v_shop, v_prod, 'damage', 9, -6, v_sub);
        RAISE EXCEPTION '不合格：stock_after がマイナスの破損が入った';
    EXCEPTION WHEN check_violation THEN
        RAISE NOTICE '合格：stock_after がマイナスの破損は入らない';
    END;

    -- (c) 値段の範囲
    BEGIN
        INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by, sale_price)
        VALUES (v_shop, v_prod, 'out', 1, 2, v_sub, -1);
        RAISE EXCEPTION '不合格：売値 −1 が入った';
    EXCEPTION WHEN check_violation THEN
        RAISE NOTICE '合格：売値 −1 は入らない';
    END;
    BEGIN
        INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by, cost_price)
        VALUES (v_shop, v_prod, 'out', 1, 2, v_sub, 10000000);
        RAISE EXCEPTION '不合格：仕入れ価格 10,000,000 が入った';
    EXCEPTION WHEN check_violation THEN
        RAISE NOTICE '合格：仕入れ価格 10,000,000 は入らない';
    END;

    -- (e) 破損は入荷の向きの記録で取り消せる
    INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by, corrects_id, sale_price, cost_price)
    VALUES (v_shop, v_prod, 'in', 2, 5, v_sub, v_dmg, 1000, 600);
    RAISE NOTICE '合格：破損を入荷の向きで取り消せる';

    -- 破損を破損（同じ向き）で取り消すことはできない
    BEGIN
        INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by)
        VALUES (v_shop, v_prod, 'damage', 1, 4, v_sub) RETURNING id INTO v_dmg;
        INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by, corrects_id)
        VALUES (v_shop, v_prod, 'damage', 1, 3, v_sub, v_dmg);
        RAISE EXCEPTION '不合格：破損を破損で取り消せた';
    EXCEPTION WHEN check_violation THEN
        RAISE NOTICE '合格：破損を同じ向きでは取り消せない';
    END;

    RAISE NOTICE 'すべて合格';
END;
$$;

ROLLBACK;
