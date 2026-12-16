-- 0005_product_icon.sql（商品の絵の欄 icon）が効くかを確かめる
-- 使い方：0001・0002・0003・0005 を流したばかりの空のデータベースで実行する。最後に ROLLBACK する
-- 失敗すると ERROR で止まる。最後まで進めば「すべて合格」と出る

BEGIN;

INSERT INTO shops (name) VALUES ('みどりの小店');

DO $$
DECLARE
    v_icon TEXT;
BEGIN
    -- 絵を入れずに登録すると「絵なし」（NULL）
    INSERT INTO products (shop_id, code, name, reorder_point)
    SELECT id, 'N-001', '絵なしの商品', 0 FROM shops WHERE name = 'みどりの小店';
    SELECT icon INTO v_icon FROM products WHERE code = 'N-001';
    IF v_icon IS NOT NULL THEN
        RAISE EXCEPTION '不合格：絵を入れないと NULL になるはず（%）', v_icon;
    END IF;
    RAISE NOTICE '合格：絵を入れないと NULL';

    -- 決まった値を入れて読み出せる
    INSERT INTO products (shop_id, code, name, reorder_point, icon)
    SELECT id, 'B-001', 'ブレンド', 0, 'blend' FROM shops WHERE name = 'みどりの小店';
    SELECT icon INTO v_icon FROM products WHERE code = 'B-001';
    IF v_icon IS DISTINCT FROM 'blend' THEN
        RAISE EXCEPTION '不合格：blend が読み出せない（%）', v_icon;
    END IF;
    RAISE NOTICE '合格：blend を入れて読み出せる';

    -- 値の確かめは API（Go）の役目。DB には制約を付けないので、ほかの値も入る
    INSERT INTO products (shop_id, code, name, reorder_point, icon)
    SELECT id, 'X-001', 'ほかの値', 0, 'anything' FROM shops WHERE name = 'みどりの小店';
    RAISE NOTICE '合格：DB はほかの値も入る（確かめは API）';

    RAISE NOTICE 'すべて合格';
END;
$$;

ROLLBACK;
