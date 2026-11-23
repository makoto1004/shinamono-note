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
