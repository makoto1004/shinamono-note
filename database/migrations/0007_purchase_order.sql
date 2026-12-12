-- 0007：発注書の作成（2026-12-13。設計書 docs/superpowers/specs/2026-12-13-purchase-order-design.md）
-- 1. いつもの発注数（発注書の数の欄に最初から入る数。任意）
-- 2. たのんだ数（発注書から発注済みにしたときだけ入る。発注済みの印と一緒に外す）
-- 0006_feedback3.sql のあとに流す（0004 は AI 機能のブランチで使う番号）。

BEGIN;

ALTER TABLE products ADD COLUMN usual_order_qty INTEGER CHECK (usual_order_qty BETWEEN 1 AND 99999);
ALTER TABLE products ADD COLUMN ordered_qty INTEGER CHECK (ordered_qty BETWEEN 1 AND 99999);

-- 印がないのに、たのんだ数だけが残らないようにする
ALTER TABLE products ADD CONSTRAINT products_ordered_qty_needs_order
    CHECK (ordered_qty IS NULL OR ordered_at IS NOT NULL);

COMMIT;
