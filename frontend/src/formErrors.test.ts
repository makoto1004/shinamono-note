// 保存できなかったとき、どの欄へ移るかのテスト（#34）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { firstErrorField } from './formErrors.ts';

const ORDER = ['name', 'icon', 'code', 'stock'];

test('画面の上から見て最初のまちがった欄を返す（エラーの入った順ではない）', () => {
  assert.equal(firstErrorField({ stock: 'x', code: 'y' }, ORDER), 'code');
});

test('欄に結び付かないエラー（form）だけなら null', () => {
  assert.equal(firstErrorField({ form: 'つながりません' }, ORDER), null);
});

test('エラーがなければ null', () => {
  assert.equal(firstErrorField({}, ORDER), null);
});

test('空の文字のエラーは数えない', () => {
  assert.equal(firstErrorField({ name: '', stock: 'x' }, ORDER), 'stock');
});