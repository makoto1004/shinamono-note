// ファイル名の読み取り（Content-Disposition）のテスト（2026-12-02 追加）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { filenameFromDisposition } from './client.ts';

test('filename* の日本語の名前を読む', () => {
  const h = `attachment; filename="export.csv"; filename*=UTF-8''${encodeURIComponent('在庫_2026-12-02.csv')}`;
  assert.equal(filenameFromDisposition(h), '在庫_2026-12-02.csv');
});

test('filename* がない・壊れているときは null', () => {
  assert.equal(filenameFromDisposition(null), null);
  assert.equal(filenameFromDisposition('attachment; filename="export.csv"'), null);
  assert.equal(filenameFromDisposition("attachment; filename*=UTF-8''%E5%9C"), null);
});
