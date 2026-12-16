-- 0004：棚卸しのズレの原因を AI が考える（2026-12-04。設計書 docs/superpowers/specs/2026-12-03-stocktake-ai-advice-design.md）
-- 1. AI の答え（棚卸しの回ごと）  2. AI の使用量（料金の上限を数えるため。失敗した呼び出しも残す）
-- 0001〜0003 のあとに流す。途中で失敗したら全部取り消すよう、1 つのトランザクションにする

BEGIN;

-- ===== 1. AI の答え =====
CREATE TABLE stocktake_advices (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    shop_id        BIGINT       NOT NULL,
    stocktake_id   BIGINT       NOT NULL,
    model          VARCHAR(100) NOT NULL,                                  -- 実際に答えたモデル
    advice         JSONB        NOT NULL,                                  -- 確かめたあとの答え（summary・items）
    input_tokens   INTEGER      NOT NULL CHECK (input_tokens >= 0),
    output_tokens  INTEGER      NOT NULL CHECK (output_tokens >= 0),
    created_by     UUID         NOT NULL,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    -- 同じお店の回にだけつながる
    CONSTRAINT stocktake_advices_stocktake_fkey FOREIGN KEY (stocktake_id, shop_id)
        REFERENCES stocktakes (id, shop_id) ON DELETE RESTRICT
);
CREATE INDEX stocktake_advices_stocktake_idx ON stocktake_advices (stocktake_id, created_at DESC);
CREATE INDEX stocktake_advices_shop_created_idx ON stocktake_advices (shop_id, created_at);

-- ===== 2. AI の使用量 =====
CREATE TABLE ai_usages (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    shop_id        BIGINT        NOT NULL REFERENCES shops (id) ON DELETE RESTRICT,
    feature        VARCHAR(30)   NOT NULL CHECK (feature IN ('stocktake_advice')),
    model          VARCHAR(100)  NOT NULL,
    input_tokens   INTEGER       NOT NULL CHECK (input_tokens >= 0),
    output_tokens  INTEGER       NOT NULL CHECK (output_tokens >= 0),
    cost_yen       NUMERIC(10,4) NOT NULL CHECK (cost_yen >= 0),
    succeeded      BOOLEAN       NOT NULL,                                 -- 失敗（時間切れ・断った・形が違う）も残す
    created_at     TIMESTAMPTZ   NOT NULL DEFAULT now()
);
CREATE INDEX ai_usages_created_idx ON ai_usages (created_at);

-- ===== 直さない・消さない =====
CREATE FUNCTION reject_ai_record_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'AI の記録は変更・削除できません'
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE TRIGGER stocktake_advices_no_update_delete
    BEFORE UPDATE OR DELETE ON stocktake_advices
    FOR EACH ROW EXECUTE FUNCTION reject_ai_record_change();

CREATE TRIGGER ai_usages_no_update_delete
    BEFORE UPDATE OR DELETE ON ai_usages
    FOR EACH ROW EXECUTE FUNCTION reject_ai_record_change();

COMMIT;
