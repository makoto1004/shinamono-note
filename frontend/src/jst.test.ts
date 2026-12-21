// 日付の短い形のテスト（#45。履歴と商品一覧で別々に書いていたものをまとめた）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { shortDate } from './jst.ts';

test('日付だけ（商品一覧の発注日）', () => {
  assert.equal(shortDate('2026-11-08'), '11/8');
});

test('日時（履歴の記録した日時）は日付の部分だけ使う', () => {
  assert.equal(shortDate('2026-01-19 18:30'), '1/19');
});