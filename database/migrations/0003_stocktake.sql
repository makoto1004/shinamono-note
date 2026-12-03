-- 0003：棚卸しと差異の記録（2026-12-03。設計書 docs/superpowers/specs/2026-12-03-stocktake-design.md）
-- 1. 記録の種類「棚卸し」（数えた数にする）  2. 棚卸しの回の表  3. 商品ごとのズレの表
-- 0001_init.sql・0002_feedback.sql のあとに流す。
-- 途中で失敗したら全部取り消すよう、1 つのトランザクションにする（最終点検の指摘）

BEGIN;

-- ===== 1. 記録の種類「棚卸し」 =====
-- 数（quantity）は「数えた数」。登録と同じく 0 も入れられる
INSERT INTO movement_kinds (code, label, direction) VALUES ('count', '棚卸し', 0);

ALTER TABLE stock_movements DROP CONSTRAINT stock_movements_quantity_check;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_quantity_check CHECK (
    quantity BETWEEN 0 AND 999999 AND (kind IN ('initial', 'count') OR quantity >= 1)
);

-- 棚卸しの記録は訂正できない（訂正の印を持たず、訂正の相手にもならない）
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_count_not_correction
    CHECK (kind <> 'count' OR (corrects_id IS NULL AND replaces_id IS NULL));

CREATE FUNCTION reject_correcting_count() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (SELECT 1 FROM stock_movements
                WHERE id IN (NEW.corrects_id, NEW.replaces_id) AND kind = 'count') THEN
        RAISE EXCEPTION 'この記録は訂正できません（棚卸しの記録）'
            USING ERRCODE = 'restrict_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER stock_movements_no_count_correction
    BEFORE INSERT ON stock_movements
    FOR EACH ROW WHEN (NEW.corrects_id IS NOT NULL OR NEW.replaces_id IS NOT NULL)
    EXECUTE FUNCTION reject_correcting_count();

-- ===== 2. 棚卸しの回 =====
CREATE TABLE stocktakes (
    id                  BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    shop_id             BIGINT       NOT NULL REFERENCES shops (id) ON DELETE RESTRICT,
    business_date       DATE         NOT NULL,                                     -- 棚卸しの日（ロスの月と表示に使う）
    counted_count       INTEGER      NOT NULL CHECK (counted_count >= 0),          -- 数えた商品の数（ズレなしも含む）
    diff_count          INTEGER      NOT NULL CHECK (diff_count >= 0),             -- ズレのあった商品の数
    loss_total          BIGINT       NOT NULL,                                     -- ズレの金額の合計（仕入れ価格がある商品だけ）
    missing_cost_count  INTEGER      NOT NULL CHECK (missing_cost_count >= 0),     -- ズレがあって仕入れ価格がない商品の数
    note                VARCHAR(200),
    created_by          UUID         NOT NULL,
    created_at          TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT stocktakes_id_shop_key UNIQUE (id, shop_id),
    CONSTRAINT stocktakes_diff_le_counted CHECK (diff_count <= counted_count)
);
CREATE INDEX stocktakes_shop_created_idx ON stocktakes (shop_id, created_at DESC, id DESC);

-- ===== 3. 商品ごとのズレ（ズレのあった商品だけ） =====
CREATE TABLE stocktake_items (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    stocktake_id  BIGINT       NOT NULL,
    shop_id       BIGINT       NOT NULL,
    product_id    BIGINT       NOT NULL,
    book_stock    INTEGER      NOT NULL CHECK (book_stock >= 0),                   -- 数えたときに見ていた帳簿の数
    counted       INTEGER      NOT NULL CHECK (counted BETWEEN 0 AND 999999),
    diff          INTEGER      NOT NULL CHECK (diff <> 0),                         -- 数えた数 − 帳簿
    cost_price    INTEGER      CHECK (cost_price >= 0),                            -- その時の仕入れ価格（あとで変えても変わらない）
    diff_value    BIGINT,                                                          -- ズレ × 仕入れ価格
    note          VARCHAR(100),                                                    -- 原因のメモ
    movement_id   BIGINT       NOT NULL UNIQUE REFERENCES stock_movements (id) ON DELETE RESTRICT,
    CONSTRAINT stocktake_items_stocktake_fkey FOREIGN KEY (stocktake_id, shop_id)
        REFERENCES stocktakes (id, shop_id) ON DELETE RESTRICT,
    CONSTRAINT stocktake_items_product_fkey FOREIGN KEY (product_id, shop_id)
        REFERENCES products (id, shop_id) ON DELETE RESTRICT,
    CONSTRAINT stocktake_items_once_key UNIQUE (stocktake_id, product_id),
    CONSTRAINT stocktake_items_diff_matches CHECK (diff = counted - book_stock),
    CONSTRAINT stocktake_items_value_check CHECK (
        (cost_price IS NULL AND diff_value IS NULL)
        OR (cost_price IS NOT NULL AND diff_value = diff::bigint * cost_price)
    )
);

-- ===== 直さない・消さない（stock_movements と同じ） =====
CREATE FUNCTION reject_stocktake_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '棚卸しの記録は変更・削除できません'
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE TRIGGER stocktakes_no_update_delete
    BEFORE UPDATE OR DELETE ON stocktakes
    FOR EACH ROW EXECUTE FUNCTION reject_stocktake_change();

CREATE TRIGGER stocktake_items_no_update_delete
    BEFORE UPDATE OR DELETE ON stocktake_items
    FOR EACH ROW EXECUTE FUNCTION reject_stocktake_change();

COMMIT;
