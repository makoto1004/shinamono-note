-- 画面の自動の確かめ（frontend/e2e/check.mjs）で使うデータ（架空のお店。実在のお店のデータではない）
-- 試作品の仮のデータ（もとの frontend/src/mock/store.tsx）と同じ内容。e2e はこの内容を前提にしている
-- 使い方：frontend/e2e/run.ps1 が、確かめ専用の DB に 0001_init.sql のあとで流す。開発用の DB には流さない

BEGIN;

INSERT INTO shops (id, name) OVERRIDING SYSTEM VALUE VALUES (1, 'みどりの小店');
SELECT setval(pg_get_serial_sequence('shops', 'id'), 1);
INSERT INTO shop_users (user_sub, shop_id) VALUES ('00000000-0000-4000-8000-000000000001', 1);

INSERT INTO products (id, shop_id, code, name, stock, reorder_point, supplier, cost_price, sale_price, status, ordered_at)
OVERRIDING SYSTEM VALUE VALUES
    (1, 1, 'CF-001', 'ブレンドコーヒー豆 200g',     24, 10, 'みどり珈琲焙煎所', 780,  1404, 'active', NULL),
    (2, 1, 'CF-002', 'カフェインレス豆 200g',        4,  6, 'みどり珈琲焙煎所', 920,  NULL, 'active', '2026-11-18 09:00+09'),
    (3, 1, 'TE-010', 'ほうじ茶ティーバッグ 10包',   15,  8, '山なみ茶園',       340,  NULL, 'active', NULL),
    (4, 1, 'GD-101', 'ドリップバッグ用ギフト箱',     0,  5, 'はこや紙工',       120,  NULL, 'active', NULL),
    (5, 1, 'GD-102', 'ペーパーフィルター 100枚',     7,  7, NULL,               NULL, NULL, 'active', NULL),
    (6, 1, 'SW-201', '焼き菓子アソート（旧）',       0,  0, 'こむぎ工房',       450,  NULL, 'ended',  NULL);
SELECT setval(pg_get_serial_sequence('products', 'id'), 6);

-- 起きた時刻と届いた時刻は同じ（画面から入れた記録と同じ形）
-- 出荷には売れた時の値段を写す（0006 から。画面から記録したときと同じ）。CF-001 だけ売値あり
INSERT INTO stock_movements (id, shop_id, product_id, kind, quantity, stock_after, note, created_by, occurred_at, created_at, sale_price, cost_price)
OVERRIDING SYSTEM VALUE
SELECT v.id, 1, v.product_id, kind, quantity, stock_after, note, '00000000-0000-4000-8000-000000000001', at, at,
       CASE WHEN kind = 'out' THEN p.sale_price END, CASE WHEN kind = 'out' THEN p.cost_price END
  FROM (VALUES
    (1,  1, 'initial', 30, 30, '登録時の在庫', timestamptz '2026-11-01 10:00+09'),
    -- 売上の確かめ用：今月（日本時間）の 10 日 18:30。今日がそれより前なら、1 分前にする（まとめて出荷の今日と同じ月に入れるため）
    (2,  1, 'out',      6, 24, '店頭販売',     LEAST(now() - interval '1 minute', ((date_trunc('month', now() AT TIME ZONE 'Asia/Tokyo') + interval '9 days 18 hours 30 minutes') AT TIME ZONE 'Asia/Tokyo'))),
    (3,  2, 'initial', 10, 10, '登録時の在庫', timestamptz '2026-11-01 10:05+09'),
    (4,  2, 'out',      6,  4, NULL,           timestamptz '2026-11-12 17:10+09'),
    (5,  3, 'initial', 15, 15, '登録時の在庫', timestamptz '2026-11-02 09:00+09'),
    (6,  4, 'initial',  5,  5, '登録時の在庫', timestamptz '2026-11-02 09:10+09'),
    (7,  4, 'out',      5,  0, 'ギフト注文',   timestamptz '2026-11-11 14:00+09'),
    (8,  5, 'initial',  7,  7, '登録時の在庫', timestamptz '2026-11-03 11:00+09'),
    (9,  6, 'initial',  3,  3, '登録時の在庫', timestamptz '2026-10-01 10:00+09'),
    (10, 6, 'out',      3,  0, NULL,           timestamptz '2026-10-20 16:00+09')
  ) AS v(id, product_id, kind, quantity, stock_after, note, at)
  JOIN products p ON p.id = v.product_id;
SELECT setval(pg_get_serial_sequence('stock_movements', 'id'), 10);

COMMIT;
