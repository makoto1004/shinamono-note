-- 見本のデータ（sample_data.sql）の商品に絵を付ける（2026-12-05）
-- 使い方：0005_product_icon.sql と sample_data.sql を流したあとに実行する
-- sample_data.sql に直接書かないのは、提出用の schema.sql（0001 ＋ sample_data.sql）に icon の欄がないため
-- GD-002（手ぬぐい）は絵なしのまま（一覧で「絵なし」の見え方を確かめるため）

UPDATE products SET icon = 'blend'   WHERE shop_id = 1 AND code = 'CF-001';
UPDATE products SET icon = 'decaf'   WHERE shop_id = 1 AND code = 'CF-002';
UPDATE products SET icon = 'hojicha' WHERE shop_id = 1 AND code = 'TE-001';
UPDATE products SET icon = 'giftbox' WHERE shop_id = 1 AND code = 'GD-001';
