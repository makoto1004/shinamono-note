// 商品の絵の一覧と、絵のファイルの場所・絵なしの丸の 1 文字のテスト（2026-12-05 追加）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { PRODUCT_ICONS, iconForInput, iconSrc, initialOf } from './productIcons.ts';

test('絵は 6 つ', () => {
  assert.equal(PRODUCT_ICONS.length, 6);
  assert.deepEqual(PRODUCT_ICONS.map((i) => i.key), ['blend', 'decaf', 'hojicha', 'giftbox', 'filter', 'sweets']);
});

test('一覧にある絵はファイルの場所を返す', () => {
  assert.equal(iconSrc('blend'), '/icons/products/blend.webp');
});

test('絵なし・一覧にない値は null（画面は丸を出す）', () => {
  assert.equal(iconSrc(null), null);
  assert.equal(iconSrc(''), null);
  assert.equal(iconSrc('cake'), null);
});

test('編集の欄に入れる値：一覧にない値・null は「絵なし」（保存で 422 にしない）', () => {
  assert.equal(iconForInput('sweets'), 'sweets');
  assert.equal(iconForInput('cake'), '');
  assert.equal(iconForInput(null), '');
});

test('丸の 1 文字は前後の空白を取った最初の文字', () => {
  assert.equal(initialOf('  ほうじ茶'), 'ほ');
});

test('絵文字で始まる名前でも 1 文字を割らない', () => {
  assert.equal(initialOf('🍪クッキー'), '🍪');
});

test('名前が空なら「？」', () => {
  assert.equal(initialOf('   '), '？');
});
