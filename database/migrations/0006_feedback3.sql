-- 0006：講師の指摘（3 回目・2026-12-07）への対応
-- 1. 記録の種類「破損」（在庫は減る・売上には入れない）
-- 2. 記録に、その時の売値・仕入れ価格を残す（値段を変えても過去の売上・粗利が変わらないように）
-- 0005_product_icon.sql のあとに流す（0004 は AI 機能のブランチで使う番号）。
-- メモ：0001 の products.sale_price のコメント「画面には出さない」は古い。売値は S3・S4（登録・編集）と S9（売上・粗利）で使う

-- 全部を 1 つのまとまり（トランザクション）で流す。途中で失敗したら何も変わらない（トリガーが止まったまま残らない）
BEGIN;

-- ===== 1. 破損 =====
-- 向きは出荷と同じ −1。取り消しは入荷（in）の向きの記録で行う（0001 の訂正のトリガーがそのまま使える）
INSERT INTO movement_kinds (code, label, direction) VALUES ('damage', '破損', -1);

-- ===== 2. 記録の値段（1 個あたりの円・税込の売値。空なら値段が未登録だった） =====
-- 出荷（販売）・破損の記録と、その取り消し・訂正後の記録に API が写す。入荷・登録・棚卸しは空
ALTER TABLE stock_movements ADD COLUMN sale_price INTEGER CHECK (sale_price BETWEEN 0 AND 9999999);
ALTER TABLE stock_movements ADD COLUMN cost_price INTEGER CHECK (cost_price BETWEEN 0 AND 9999999);

-- 移行：今までの出荷と、出荷を取り消した入荷に、商品の今の値段を入れる（移行の直後の売上は今までと同じになる）。
-- 記録は変更できない決まり（0001 のトリガー）なので、この移行の間だけトリガーを止める
ALTER TABLE stock_movements DISABLE TRIGGER stock_movements_no_update_delete;
UPDATE stock_movements m
   SET sale_price = p.sale_price,
       cost_price = p.cost_price
  FROM products p
 WHERE p.id = m.product_id
   AND (m.kind = 'out'
        OR (m.kind = 'in' AND m.corrects_id IN (SELECT id FROM stock_movements WHERE kind = 'out')));
ALTER TABLE stock_movements ENABLE TRIGGER stock_movements_no_update_delete;

COMMIT;
