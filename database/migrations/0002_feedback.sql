-- 0002：講師の指摘（2026-11-28）への対応
-- 1. 発注の取り消し（R9）  2. 記録の訂正（R7：取り消し＋訂正後）  3. 売上・粗利の集計（R11）
-- 0001_init.sql のあとに流す。

-- ===== 1. 発注を取り消した日時（R9） =====
-- 「発注を取り消す」で入る。もう一度「発注済みにする」と空に戻す。入荷で印が自動で外れるときは入れない（API の処理で行う）
ALTER TABLE products ADD COLUMN order_canceled_at TIMESTAMPTZ;
-- 発注済みの印と、取り消した日時は同時に持たない
ALTER TABLE products ADD CONSTRAINT products_order_canceled_not_ordered
    CHECK (ordered_at IS NULL OR order_canceled_at IS NULL);
-- 販売終了の商品は取り消しの日時も持たない（販売終了にすると空に戻す）
ALTER TABLE products ADD CONSTRAINT products_order_canceled_only_active
    CHECK (status = 'active' OR order_canceled_at IS NULL);

-- ===== 2. 記録の訂正（R7） =====
-- 訂正は「取り消しの記録」（corrects_id。0001 からある）と「訂正後の記録」（replaces_id。ここで足す）の 2 つ。
-- 訂正後の記録は、商品を間違えたときのため、もとの記録と別の商品でもよい（同じお店の中だけ）。
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_id_shop_key UNIQUE (id, shop_id);
ALTER TABLE stock_movements ADD COLUMN replaces_id BIGINT;
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_replaces_fkey
    FOREIGN KEY (replaces_id, shop_id) REFERENCES stock_movements (id, shop_id) ON DELETE RESTRICT;
-- 1 つの記録が、取り消しと訂正後の両方になることはない
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_corrects_or_replaces
    CHECK (corrects_id IS NULL OR replaces_id IS NULL);
-- 「登録」の記録は訂正後にもならない
ALTER TABLE stock_movements ADD CONSTRAINT stock_movements_replaces_kind
    CHECK (replaces_id IS NULL OR kind <> 'initial');

-- 0001 のころの訂正で、同じ記録を 2 回以上取り消した行があると、下の一意の索引が作れない。先に分かりやすい理由で止める（点検の指摘 6）
DO $$
BEGIN
    IF EXISTS (SELECT corrects_id FROM stock_movements WHERE corrects_id IS NOT NULL GROUP BY corrects_id HAVING count(*) > 1) THEN
        RAISE EXCEPTION '同じ記録を 2 回以上取り消した古い記録があります。開発用の DB なら作り直してください（docs/database.md 10 章）';
    END IF;
END;
$$;

-- 1 つのもとの記録に、取り消しは 1 件・訂正後は 1 件まで（訂正済みの記録はもう訂正できない）
CREATE UNIQUE INDEX stock_movements_corrects_once_idx ON stock_movements (corrects_id) WHERE corrects_id IS NOT NULL;
CREATE UNIQUE INDEX stock_movements_replaces_once_idx ON stock_movements (replaces_id) WHERE replaces_id IS NOT NULL;
-- 0001 のふつうの索引は、一意の索引があれば要らない
DROP INDEX stock_movements_corrects_idx;

-- 取り消せるのは入荷・出荷の記録で、取り消しの記録ではないもの。
-- 訂正後の記録は、同じトランザクションの中でもとの記録を取り消したときだけ足せる。
CREATE OR REPLACE FUNCTION check_stock_correction() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    orig_dir      SMALLINT;
    orig_corrects BIGINT;
    new_dir       SMALLINT;
BEGIN
    -- 取り消しの記録：もとと反対の向き（0001 の決まり）＋ もとが取り消しの記録ではない（0002）
    IF NEW.corrects_id IS NOT NULL THEN
        SELECT k.direction, m.corrects_id INTO orig_dir, orig_corrects
          FROM stock_movements m JOIN movement_kinds k ON k.code = m.kind
         WHERE m.id = NEW.corrects_id;
        SELECT direction INTO new_dir FROM movement_kinds WHERE code = NEW.kind;
        IF orig_dir IS NULL OR orig_dir = 0 OR new_dir IS NULL OR new_dir <> -orig_dir THEN
            RAISE EXCEPTION '訂正は、入荷・出荷の記録に、反対の種類の記録を足してください'
                USING ERRCODE = 'check_violation';
        END IF;
        IF orig_corrects IS NOT NULL THEN
            RAISE EXCEPTION '取り消しの記録は訂正できません'
                USING ERRCODE = 'check_violation';
        END IF;
    END IF;

    -- 訂正後の記録：もとが入荷・出荷で、すでに取り消されている
    IF NEW.replaces_id IS NOT NULL THEN
        SELECT k.direction INTO orig_dir
          FROM stock_movements m JOIN movement_kinds k ON k.code = m.kind
         WHERE m.id = NEW.replaces_id;
        IF orig_dir IS NULL OR orig_dir = 0 THEN
            RAISE EXCEPTION '訂正後の記録は、入荷・出荷の記録にだけ足せます'
                USING ERRCODE = 'check_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

-- 訂正後の記録があるなら、同じトランザクションの中で、もとの記録の取り消しも足されていること（終わりに確かめる）。
-- 在庫が途中でマイナスにならない順（取り消し → 訂正後、または 訂正後 → 取り消し）で入れられるようにするため（2026-11-29）
CREATE FUNCTION check_replacement_has_reversal() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM stock_movements WHERE corrects_id = NEW.replaces_id) THEN
        RAISE EXCEPTION '訂正後の記録は、もとの記録の取り消しと一緒に足してください'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NULL;
END;
$$;
CREATE CONSTRAINT TRIGGER stock_movements_replacement_has_reversal
    AFTER INSERT ON stock_movements
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW WHEN (NEW.replaces_id IS NOT NULL)
    EXECUTE FUNCTION check_replacement_has_reversal();

-- ===== 3. 売上・粗利の集計（R11） =====
-- 営業日（まとめて出荷で選んだ日。2026-11-29 追加、点検の指摘 3）。売上・粗利の月はこの日で決める。空なら起きた時刻の日（日本時間）
ALTER TABLE stock_movements ADD COLUMN business_date DATE;
-- その月の出荷を集めるときに使う
CREATE INDEX stock_movements_shop_kind_occurred_idx ON stock_movements (shop_id, kind, occurred_at);
