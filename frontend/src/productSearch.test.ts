// 商品の検索の絞り込みのテスト（#45。一覧・まとめて入出荷・棚卸しで共通）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { matchesQuery } from './productSearch.ts';

const p = { name: 'ブレンドコーヒー豆 200g', code: 'CF-001' };

test('商品名の一部で見つかる', () => {
  assert.equal(matchesQuery(p, 'コーヒー'), true);
});

test('商品コードは大文字・小文字を区別しない', () => {
  assert.equal(matchesQuery(p, 'cf-0'), true);
});

test('前後の空白は無視し、空なら全部に当てはまる', () => {
  assert.equal(matchesQuery(p, '  '), true);
  assert.equal(matchesQuery(p, ' 豆 '), true);
});

test('どちらにも含まれなければ当てはまらない', () => {
  assert.equal(matchesQuery(p, '紅茶'), false);
});