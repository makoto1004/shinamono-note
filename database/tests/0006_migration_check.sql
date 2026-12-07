-- 0006 の移行の確かめ（2/2）：0006 を流したあと、今までの出荷とその取り消しに値段が入り、ほかは空のまま
DO $$
DECLARE
    r RECORD;
BEGIN
    FOR r IN SELECT note, sale_price, cost_price FROM stock_movements ORDER BY id LOOP
        IF r.note IN ('sale1', 'rev1') THEN
            IF r.sale_price IS DISTINCT FROM 900 OR r.cost_price IS DISTINCT FROM 400 THEN
                RAISE EXCEPTION '不合格：% に商品の値段（900・400）が入っていない（%・%）', r.note, r.sale_price, r.cost_price;
            END IF;
        ELSIF r.sale_price IS NOT NULL OR r.cost_price IS NOT NULL THEN
            RAISE EXCEPTION '不合格：% に値段が入った（%・%）', r.note, r.sale_price, r.cost_price;
        END IF;
    END LOOP;
    RAISE NOTICE '合格：移行で今までの出荷とその取り消しにだけ値段が入る';

    -- 移行のあとも、記録の変更・削除はできないまま
    BEGIN
        UPDATE stock_movements SET note = 'x' WHERE note = 'sale1';
        RAISE EXCEPTION '不合格：移行のあとで記録を変更できた';
    EXCEPTION WHEN restrict_violation THEN
        RAISE NOTICE '合格：移行のあとも記録は変更できない';
    END;
    RAISE NOTICE 'すべて合格';
END;
$$;
