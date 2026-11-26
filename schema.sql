-- mise & しなものノート（在庫・商品管理アプリ）のデータベース
-- テーブルを作る SQL と、動作確認用の見本のデータ（架空のお店）をまとめたもの
-- このファイルは database/make-schema.ps1 で作る。直すときは下の 2 つのもとのファイルを直す
--   1. database/migrations/0001_init.sql（テーブル・決まり）
--   2. database/seed/sample_data.sql（見本のデータ）
-- 使い方：空のデータベースで psql -f schema.sql

-- ===== 1. database/migrations/0001_init.sql =====
-- mise & しなものノート：最初の版のテーブルを作る
-- 設計書：docs/database.md
-- 日時はすべて timestamptz（UTC で保存し、画面で日本時間にする）

BEGIN;

-- 利用者とログインは AWS Cognito が管理する（2026-11-15 に決定）。
-- そのため、利用者の名簿やログイン中の記録の表は作らない。
-- 記録した人は、Cognito の利用者 ID（sub、UUID の形）を stock_movements.created_by にしまう。

-- お店（こみせレジと共有するための土台。2026-11-17 に追加）
-- 最初の版の画面と機能は 1 店のまま。お店は運営者が SQL かコマンドで作る
CREATE TABLE shops (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        VARCHAR(100) NOT NULL CHECK (btrim(name) <> ''),
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- どの利用者（Cognito の sub）が、どのお店のデータを使えるか
-- 1 人の利用者は 1 つのお店だけ（こみせレジもお店のアカウント 1 つで使う）
CREATE TABLE shop_users (
    user_sub    UUID         PRIMARY KEY,                                         -- Cognito の利用者 ID
    shop_id     BIGINT       NOT NULL REFERENCES shops (id) ON DELETE RESTRICT,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX shop_users_shop_idx ON shop_users (shop_id);

-- 商品と今の在庫
CREATE TABLE products (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    shop_id        BIGINT       NOT NULL REFERENCES shops (id) ON DELETE RESTRICT,
    code           VARCHAR(32)  NOT NULL CHECK (btrim(code) <> ''),
    name           VARCHAR(100) NOT NULL CHECK (btrim(name) <> ''),
    barcode        VARCHAR(64),                                                   -- 3つ目の版で使う
    stock          INTEGER      NOT NULL DEFAULT 0 CHECK (stock >= 0),            -- R1
    reorder_point  INTEGER      NOT NULL CHECK (reorder_point BETWEEN 0 AND 999999),
    supplier       VARCHAR(100),
    cost_price     INTEGER      CHECK (cost_price BETWEEN 0 AND 9999999),
    -- 売値（税込み）と税率。こみせレジで使う。しなものノートの画面には出さない（2026-11-17 に追加）
    sale_price     INTEGER      CHECK (sale_price BETWEEN 0 AND 9999999),
    tax_rate       SMALLINT     CHECK (tax_rate IN (8, 10)),                      -- 8＝軽減税率、10＝標準税率
    status         VARCHAR(10)  NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'ended')), -- R5
    -- 発注済みの印（R9）。空なら印なし。入荷の記録・販売終了・「印を外す」で空に戻す（API の処理で行う）
    ordered_at     TIMESTAMPTZ,
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    -- 商品コード・バーコードの重なりは、お店の中で判定する（R2）
    CONSTRAINT products_shop_code_key UNIQUE (shop_id, code),
    CONSTRAINT products_shop_barcode_key UNIQUE (shop_id, barcode),
    -- 在庫の記録が、商品と同じお店かを確かめるために使う
    CONSTRAINT products_id_shop_key UNIQUE (id, shop_id),
    -- 販売終了の商品は発注済みにできない（R9）
    CONSTRAINT products_ordered_only_active CHECK (status = 'active' OR ordered_at IS NULL)
);
CREATE INDEX products_shop_status_idx ON products (shop_id, status);

-- 在庫の記録の種類（2026-11-17 に表に分けた）
-- 種類を足すときは、この表に 1 行足すだけでよい（こみせレジの売上・数え直しなどは課題の提出後に足す）
CREATE TABLE movement_kinds (
    code        VARCHAR(20)  PRIMARY KEY,
    label       VARCHAR(20)  NOT NULL,                                            -- 画面に出す名前
    direction   SMALLINT     NOT NULL CHECK (direction IN (-1, 0, 1))             -- 1＝増える、-1＝減る、0＝決めた数にする
);
INSERT INTO movement_kinds (code, label, direction) VALUES
    ('initial', '登録', 0),
    ('in',      '入荷', 1),
    ('out',     '出荷', -1);

-- 在庫の記録（追加だけ。直さない・消さない）
CREATE TABLE stock_movements (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    shop_id      BIGINT       NOT NULL,
    product_id   BIGINT       NOT NULL,
    kind         VARCHAR(20)  NOT NULL REFERENCES movement_kinds (code) ON DELETE RESTRICT,
    quantity     INTEGER      NOT NULL,
    stock_after  INTEGER      NOT NULL CHECK (stock_after >= 0),
    note         VARCHAR(200),
    -- 訂正の記録なら、直したもとの記録（R7。2026-11-19 に追加）。ふつうの記録は空
    corrects_id  BIGINT,
    created_by   UUID         NOT NULL,                                            -- 記録した人（Cognito の利用者 ID：sub）
    -- 起きた時刻（2026-11-17 に追加）。レジがオフラインで記録したときは端末の時刻が入る。
    -- しなものノートの画面から入れた記録は、届いた時刻（created_at）と同じ
    occurred_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT now(),                             -- サーバーに届いた時刻
    -- 商品と同じお店の記録だけを入れられる
    CONSTRAINT stock_movements_product_fkey FOREIGN KEY (product_id, shop_id)
        REFERENCES products (id, shop_id) ON DELETE RESTRICT,
    -- 数は 0〜999,999。登録の記録だけ 0 を許し、それ以外は 1 以上（R6）
    CONSTRAINT stock_movements_quantity_check CHECK (
        quantity BETWEEN 0 AND 999999 AND (kind = 'initial' OR quantity >= 1)
    ),
    -- 訂正のもとの記録を指すために使う
    CONSTRAINT stock_movements_id_product_key UNIQUE (id, product_id),
    -- 訂正は、同じ商品の記録だけを指せる（R7）
    CONSTRAINT stock_movements_corrects_fkey FOREIGN KEY (corrects_id, product_id)
        REFERENCES stock_movements (id, product_id) ON DELETE RESTRICT,
    -- 「登録」の記録は訂正にならない
    CONSTRAINT stock_movements_correction_kind CHECK (corrects_id IS NULL OR kind <> 'initial')
);
CREATE INDEX stock_movements_product_occurred_idx ON stock_movements (product_id, occurred_at DESC, id DESC);
CREATE INDEX stock_movements_shop_occurred_idx ON stock_movements (shop_id, occurred_at DESC, id DESC);
CREATE INDEX stock_movements_corrects_idx ON stock_movements (corrects_id) WHERE corrects_id IS NOT NULL;

-- 在庫の記録を直したり消したりできないようにする（R5・R7）
CREATE FUNCTION reject_stock_movement_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION '在庫の記録は変更・削除できません。間違えたときは反対の記録を足してください'
        USING ERRCODE = 'restrict_violation';
END;
$$;

CREATE TRIGGER stock_movements_no_update_delete
    BEFORE UPDATE OR DELETE ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION reject_stock_movement_change();

-- 訂正の記録は、もとの記録と反対の向きでなければならない（R7。2026-11-19 に追加）
-- 例：出荷（減る）の訂正は入荷（増える）。登録の記録は訂正できない（訂正のボタンも出さない）
CREATE FUNCTION check_stock_correction() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    orig_dir  SMALLINT;
    new_dir   SMALLINT;
BEGIN
    IF NEW.corrects_id IS NULL THEN
        RETURN NEW;
    END IF;
    SELECT k.direction INTO orig_dir
      FROM stock_movements m JOIN movement_kinds k ON k.code = m.kind
     WHERE m.id = NEW.corrects_id;
    SELECT direction INTO new_dir FROM movement_kinds WHERE code = NEW.kind;
    IF orig_dir IS NULL OR orig_dir = 0 OR new_dir IS NULL OR new_dir <> -orig_dir THEN
        RAISE EXCEPTION '訂正は、入荷・出荷の記録に、反対の種類の記録を足してください'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER stock_movements_check_correction
    BEFORE INSERT ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION check_stock_correction();

-- updated_at を自動で更新する
CREATE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;

CREATE TRIGGER products_set_updated_at BEFORE UPDATE ON products
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER shops_set_updated_at BEFORE UPDATE ON shops
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMIT;

-- ===== 2. database/seed/sample_data.sql =====
-- 動作確認用の見本のデータ（架空のお店。実在のお店のデータではない）
-- 使い方：0001_init.sql を流した空の DB に 1 回だけ流す
-- お店の番号は 1 になる（.env の DEV_SHOP_ID=1 と合わせる）

BEGIN;

-- 番号を 1 に決めて入れ、次に作るお店が 2 から始まるように番号の数え方を合わせる
INSERT INTO shops (id, name) OVERRIDING SYSTEM VALUE VALUES (1, 'みどりの小店');
SELECT setval(pg_get_serial_sequence('shops', 'id'), (SELECT max(id) FROM shops));

-- ログインを付けるまで使う仮の利用者（.env の DEV_USER_SUB と同じ）
INSERT INTO shop_users (user_sub, shop_id)
VALUES ('00000000-0000-4000-8000-000000000001', 1);

INSERT INTO products (shop_id, code, name, stock, reorder_point, supplier, cost_price) VALUES
    (1, 'CF-001', 'ブレンドコーヒー豆 200g', 24, 10, 'みどり珈琲焙煎所', 780),
    (1, 'CF-002', 'カフェインレス豆 200g',   4,  6, 'みどり珈琲焙煎所', 920),
    (1, 'TE-001', 'ほうじ茶ティーバッグ 10包', 15,  5, 'やまぶき茶園',     350),
    (1, 'GD-001', 'ドリップバッグ ギフト箱',   2,  3, 'みどり珈琲焙煎所', 1500),
    (1, 'GD-002', '手ぬぐい（お店のロゴ入り）', 8,  2, NULL,               NULL);

-- 商品ごとに「登録」の記録を 1 件ずつ残す（在庫の数は記録からたどれるようにする）
INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, note, created_by)
SELECT shop_id, id, 'initial', stock, stock, '登録時の在庫', '00000000-0000-4000-8000-000000000001'
  FROM products
 WHERE shop_id = 1;

COMMIT;
