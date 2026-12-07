// 在庫の見分け（残り少ない・在庫なし）のテスト（2026-12-07、講師の指摘 3 回目 ⑥）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isLow, isOutOfStock } from './stockLevel.ts';

test('在庫 0 は「在庫なし」', () => {
  assert.equal(isOutOfStock({ stock: 0 }), true);
});

test('在庫 1 は「在庫なし」ではない', () => {
  assert.equal(isOutOfStock({ stock: 1 }), false);
});

test('発注点以下は「残り少ない」', () => {
  assert.equal(isLow({ stock: 3, reorderPoint: 3 }), true);
  assert.equal(isLow({ stock: 4, reorderPoint: 3 }), false);
});