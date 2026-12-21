// 売上の合計に入っていない商品の理由のテスト（#41）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { notInTotalReason } from './salesReport.ts';

test('売値と仕入れ価格の両方があれば、合計に入っている（理由なし）', () => {
  assert.equal(notInTotalReason({ sales: 1000, cost: 600 }), null);
});

test('売値がないと、その理由を返す', () => {
  assert.equal(notInTotalReason({ sales: null, cost: 600 }), '※ 売れた時に売値が入っていなかったので、上の合計に入っていません');
});

test('仕入れ価格がないと、その理由を返す', () => {
  assert.equal(notInTotalReason({ sales: 1000, cost: null }), '※ 仕入れ価格が入っていなかったので、上の合計に入っていません');
});

test('両方ないと、両方を書く', () => {
  assert.equal(notInTotalReason({ sales: null, cost: null }), '※ 売値と仕入れ価格が入っていなかったので、上の合計に入っていません');
});