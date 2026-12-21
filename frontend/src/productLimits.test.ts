// 商品の入力の上限のテスト（2026-12-07、講師の指摘 3 回目 ⑦。DB・API の上限と同じにする）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { checkProductLimits, LIMITS, parseCount } from './productLimits.ts';

const ok = { name: 'ブレンド', code: 'CF-001', supplier: '', stock: '10', reorderPoint: '5', costPrice: '', salePrice: '' };

test('上限は DB・API と同じ', () => {
  assert.deepEqual(LIMITS, { name: 100, code: 32, supplier: 100, note: 200, count: 999999, price: 9999999, orderQty: 99999, correctNote: 150, stocktakeNote: 100 });
});

test('上限ちょうどはエラーにならない', () => {
  const r = checkProductLimits({ ...ok, name: 'あ'.repeat(100), code: 'C'.repeat(32), supplier: 'い'.repeat(100), stock: '999999', reorderPoint: '999,999', costPrice: '9999999', salePrice: '９９９９９９９' }, true);
  assert.deepEqual(r, {});
});

test('商品名が 101 文字ならエラー', () => {
  assert.equal(checkProductLimits({ ...ok, name: 'あ'.repeat(101) }, true).name, '商品名は 100 文字以内で入れてください');
});

test('商品コード 33 文字・仕入れ先 101 文字はエラー', () => {
  const r = checkProductLimits({ ...ok, code: 'C'.repeat(33), supplier: 'い'.repeat(101) }, true);
  assert.equal(r.code, '商品コードは 32 文字以内で入れてください');
  assert.equal(r.supplier, '仕入れ先は 100 文字以内で入れてください');
});

test('在庫・発注点は 999,999 まで、値段は 9,999,999 円まで', () => {
  const r = checkProductLimits({ ...ok, stock: '1000000', reorderPoint: '1,000,000', costPrice: '10000000', salePrice: '10000000' }, true);
  assert.equal(r.stock, '在庫数は 999,999 までで入れてください');
  assert.equal(r.reorderPoint, '発注点は 999,999 までで入れてください');
  assert.equal(r.costPrice, '仕入れ価格は 9,999,999 円までで入れてください');
  assert.equal(r.salePrice, '売値は 9,999,999 円までで入れてください');
});

test('いつもの発注数は 99,999 まで（空はよい）', () => {
  assert.equal(checkProductLimits({ ...ok, usualOrderQty: '100000' }, true).usualOrderQty, 'いつもの発注数は 99,999 までで入れてください');
  assert.equal(checkProductLimits({ ...ok, usualOrderQty: '99999' }, true).usualOrderQty, undefined);
  assert.equal(checkProductLimits({ ...ok, usualOrderQty: '' }, true).usualOrderQty, undefined);
});

test('編集では在庫を確かめない', () => {
  assert.equal(checkProductLimits({ ...ok, stock: '1000000' }, false).stock, undefined);
});

test('数の読み取り（全角・カンマ）', () => {
  assert.equal(parseCount('１，２３４'), 1234);
  assert.equal(parseCount('-1'), null);
});