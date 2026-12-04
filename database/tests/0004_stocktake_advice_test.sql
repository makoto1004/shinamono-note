-- 0004_stocktake_advice.sql の決まり（AI の答えと使用量の表）が効くかを確かめる
-- 使い方：0001〜0004 を流したばかりの空のデータベースで実行する。最後に ROLLBACK する

BEGIN;

INSERT INTO shops (name) VALUES ('みどりの小店'), ('となりの小店');
CREATE TEMP TABLE t_shop AS
    SELECT (SELECT id FROM shops WHERE name = 'みどりの小店') AS a,
           (SELECT id FROM shops WHERE name = 'となりの小店') AS b;

INSERT INTO stocktakes (shop_id, business_date, counted_count, diff_count, loss_total, missing_cost_count, created_by)
SELECT a, '2026-11-30', 3, 1, -1200, 0, '00000000-0000-4000-8000-000000000001' FROM t_shop;
CREATE TEMP TABLE t_st AS SELECT id FROM stocktakes;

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

-- ===== AI の答え =====
INSERT INTO stocktake_advices (shop_id, stocktake_id, model, advice, input_tokens, output_tokens, created_by)
SELECT a, (SELECT id FROM t_st), 'claude-haiku-5-5', '{"summary":"候補です","items":[]}', 1200, 300,
       '00000000-0000-4000-8000-000000000001' FROM t_shop;   -- 正しい行は入る
SELECT pg_temp.expect_error('ほかのお店の回につなぐ',
    $q$INSERT INTO stocktake_advices (shop_id, stocktake_id, model, advice, input_tokens, output_tokens, created_by)
       SELECT b, (SELECT id FROM t_st), 'm', '{}', 0, 0, '00000000-0000-4000-8000-000000000001' FROM t_shop$q$);
SELECT pg_temp.expect_error('答えが JSON でない',
    $q$INSERT INTO stocktake_advices (shop_id, stocktake_id, model, advice, input_tokens, output_tokens, created_by)
       SELECT a, (SELECT id FROM t_st), 'm', 'これは JSON ではない', 0, 0, '00000000-0000-4000-8000-000000000001' FROM t_shop$q$);
SELECT pg_temp.expect_error('トークン数が負',
    $q$INSERT INTO stocktake_advices (shop_id, stocktake_id, model, advice, input_tokens, output_tokens, created_by)
       SELECT a, (SELECT id FROM t_st), 'm', '{}', -1, 0, '00000000-0000-4000-8000-000000000001' FROM t_shop$q$);

-- ===== 使用量 =====
INSERT INTO ai_usages (shop_id, feature, model, input_tokens, output_tokens, cost_yen, succeeded)
SELECT a, 'stocktake_advice', 'claude-haiku-5-5', 1200, 300, 0.0405, true FROM t_shop;   -- 正しい行は入る
INSERT INTO ai_usages (shop_id, feature, model, input_tokens, output_tokens, cost_yen, succeeded)
SELECT a, 'stocktake_advice', 'claude-haiku-5-5', 1200, 0, 0.018, false FROM t_shop;     -- 失敗も記録できる
SELECT pg_temp.expect_error('機能の種類が違う',
    $q$INSERT INTO ai_usages (shop_id, feature, model, input_tokens, output_tokens, cost_yen, succeeded)
       SELECT a, 'other', 'm', 0, 0, 0, true FROM t_shop$q$);
SELECT pg_temp.expect_error('料金が負',
    $q$INSERT INTO ai_usages (shop_id, feature, model, input_tokens, output_tokens, cost_yen, succeeded)
       SELECT a, 'stocktake_advice', 'm', 0, 0, -1, true FROM t_shop$q$);

-- ===== 直さない・消さない =====
SELECT pg_temp.expect_error('答えを直す', $q$UPDATE stocktake_advices SET model = 'x'$q$);
SELECT pg_temp.expect_error('答えを消す', $q$DELETE FROM stocktake_advices$q$);
SELECT pg_temp.expect_error('使用量を直す', $q$UPDATE ai_usages SET cost_yen = 0$q$);
SELECT pg_temp.expect_error('使用量を消す', $q$DELETE FROM ai_usages$q$);

DO $$
BEGIN
    RAISE NOTICE 'すべて合格';
END;
$$;

ROLLBACK;
