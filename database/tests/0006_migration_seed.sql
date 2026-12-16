-- 0006 の移行の確かめ（1/2）：0006 を流す前の DB に、今までの形の記録を入れる（COMMIT する）
-- run-db-tests.ps1 の t6m の段で使う。このあと 0006 を流し、0006_migration_check.sql で確かめる
INSERT INTO shops (name) VALUES ('移行の店');
INSERT INTO products (shop_id, code, name, stock, reorder_point, cost_price, sale_price)
SELECT id, 'M-001', '値段のある商品', 10, 0, 400, 900 FROM shops WHERE name = '移行の店';
INSERT INTO products (shop_id, code, name, stock, reorder_point)
SELECT id, 'M-002', '値段のない商品', 10, 0 FROM shops WHERE name = '移行の店';

-- M-001：登録（initial）・入荷（in）・出荷（out, note=sale1）・出荷の取り消し（in, corrects）
INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by, note)
SELECT s.id, p.id, k.kind, k.qty, k.after, '00000000-0000-0000-0000-000000000001', k.note
  FROM shops s JOIN products p ON p.shop_id = s.id AND p.code = 'M-001'
  CROSS JOIN (VALUES ('initial', 8, 8, 'init'), ('in', 2, 10, 'in1'), ('out', 3, 7, 'sale1')) AS k(kind, qty, after, note)
 WHERE s.name = '移行の店';
INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by, note, corrects_id)
SELECT m.shop_id, m.product_id, 'in', 3, 10, m.created_by, 'rev1', m.id
  FROM stock_movements m WHERE m.note = 'sale1';
-- M-002：出荷（値段がないので空のまま）
INSERT INTO stock_movements (shop_id, product_id, kind, quantity, stock_after, created_by, note)
SELECT s.id, p.id, 'out', 1, 9, '00000000-0000-0000-0000-000000000001', 'sale2'
  FROM shops s JOIN products p ON p.shop_id = s.id AND p.code = 'M-002'
 WHERE s.name = '移行の店';
