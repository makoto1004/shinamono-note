-- 商品の絵（見た目の 2 回目。2026-12-05）
-- 商品一覧の行の左に出す絵を、決まった 6 枚（blend・decaf・hojicha・giftbox・filter・sweets）から選ぶ。NULL は「絵なし」
-- 値の確かめは API（Go）で行う。絵を足すたびに移行ファイルを作らずに済むよう、ここには CHECK 制約を付けない
-- 番号を 0004 にしないのは、AI の作業のブランチ（feature/stocktake-ai、まだ main に入っていない）が 0004 を使っているため

ALTER TABLE products ADD COLUMN icon TEXT;
