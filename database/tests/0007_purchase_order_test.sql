-- 0007_purchase_order.sql（いつもの発注数・たのんだ数の列）が効くかを確かめる
-- 使い方：0001・0002・0003・0005・0006・0007 を流したばかりの空のデータベースで実行する。最後に ROLLBACK する
-- 失敗すると ERROR で止まる。最後まで進めば「すべて合格」と出る

BEGIN;

INSERT INTO shops (name) VALUES ('みどりの小店');

DO $$
DECLARE
    v_shop BIGINT;
    v_prod BIGINT;
    v_qty  INTEGER;
    v_ord  INTEGER;
    v_ok   BOOLEAN;
BEGIN
    SELECT id INTO v_shop FROM shops WHERE name = 'みどりの小店';

    -- (d) 今までの入れ方（2 列なし）で入れた商品は、2 列とも空
    INSERT INTO products (shop_id, code, name, stock, reorder_point)
    VALUES (v_shop, 'P-001', '発注の試し', 2, 5) RETURNING id INTO v_prod;
    SELECT usual_order_qty, ordered_qty INTO v_qty, v_ord FROM products WHERE id = v_prod;
    IF v_qty IS NOT NULL OR v_ord IS NOT NULL THEN
        RAISE EXCEPTION '不合格：2 列が空でない（% / %）', v_qty, v_ord;
    END IF;
    RAISE NOTICE '合格：今までの商品は 2 列とも空';

    -- (a) いつもの発注数：1・99999・NULL は入る
    UPDATE products SET usual_order_qty = 1 WHERE id = v_prod;
    UPDATE products SET usual_order_qty = 99999 WHERE id = v_prod;
    UPDATE products SET usual_order_qty = NULL WHERE id = v_prod;
    RAISE NOTICE '合格：いつもの発注数に 1・99999・空が入る';

    -- (a) 0・100000 は入らない
    FOREACH v_qty IN ARRAY ARRAY[0, 100000] LOOP
        v_ok := false;
        BEGIN
            UPDATE products SET usual_order_qty = v_qty WHERE id = v_prod;
        EXCEPTION WHEN check_violation THEN v_ok := true;
        END;
        IF NOT v_ok THEN RAISE EXCEPTION '不合格：いつもの発注数に % が入った', v_qty; END IF;
    END LOOP;
    RAISE NOTICE '合格：いつもの発注数に 0・100000 は入らない';

    -- (b) 発注済みの印がないのに、たのんだ数だけは入らない
    v_ok := false;
    BEGIN
        UPDATE products SET ordered_qty = 5 WHERE id = v_prod;
    EXCEPTION WHEN check_violation THEN v_ok := true;
    END;
    IF NOT v_ok THEN RAISE EXCEPTION '不合格：印なしで、たのんだ数が入った'; END IF;
    RAISE NOTICE '合格：印なしで、たのんだ数は入らない';

    -- (c) 印といっしょなら入る。範囲外（0）は入らない
    UPDATE products SET ordered_at = now(), ordered_qty = 12 WHERE id = v_prod;
    SELECT ordered_qty INTO v_ord FROM products WHERE id = v_prod;
    IF v_ord IS DISTINCT FROM 12 THEN RAISE EXCEPTION '不合格：たのんだ数が読み出せない（%）', v_ord; END IF;
    v_ok := false;
    BEGIN
        UPDATE products SET ordered_qty = 0 WHERE id = v_prod;
    EXCEPTION WHEN check_violation THEN v_ok := true;
    END;
    IF NOT v_ok THEN RAISE EXCEPTION '不合格：たのんだ数に 0 が入った'; END IF;
    RAISE NOTICE '合格：印といっしょなら、たのんだ数が入る（0 は入らない）';

    -- 印だけを外すと止まる（数も一緒に外す決まり）
    v_ok := false;
    BEGIN
        UPDATE products SET ordered_at = NULL WHERE id = v_prod;
    EXCEPTION WHEN check_violation THEN v_ok := true;
    END;
    IF NOT v_ok THEN RAISE EXCEPTION '不合格：数を残したまま印だけ外れた'; END IF;
    UPDATE products SET ordered_at = NULL, ordered_qty = NULL WHERE id = v_prod;
    RAISE NOTICE '合格：印と数は一緒に外す';

    RAISE NOTICE 'すべて合格';
END $$;

ROLLBACK;
