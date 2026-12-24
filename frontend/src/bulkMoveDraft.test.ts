// まとめて入出荷の途中の控え（2026-12-24）のテスト
// ログインの期限が切れて［ログインし直す］を押しても、追加した商品と数が消えないようにする
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { BULK_DRAFT_KEY, BULK_DRAFT_MAX_AGE_MS, clearBulkDraft, loadBulkDraft, saveBulkDraft, type BulkMoveDraft } from './bulkMoveDraft.ts';

function memoryStorage() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
    raw: m,
  };
}

const draft: BulkMoveDraft = {
  kind: 'out',
  date: '2026-12-24',
  note: '12/24 販売分',
  list: [
    { productId: 3, quantityText: '5' },
    { productId: 1, quantityText: '2' },
  ],
};

test('控えたリストを、同じ商品があれば追加した順のまま元に戻せる', () => {
  const s = memoryStorage();
  saveBulkDraft(s, draft, 1000);
  assert.deepEqual(loadBulkDraft(s, new Set([1, 3]), 2000), draft);
});

test('販売終了などで一覧にない商品の行は戻さない', () => {
  const s = memoryStorage();
  saveBulkDraft(s, draft, 1000);
  assert.deepEqual(loadBulkDraft(s, new Set([1]), 2000)?.list, [{ productId: 1, quantityText: '2' }]);
});

test('リストが空なら控えを消す（種類や日付だけでは控えない）', () => {
  const s = memoryStorage();
  saveBulkDraft(s, draft, 1000);
  saveBulkDraft(s, { ...draft, list: [] }, 1500);
  assert.equal(s.raw.has(BULK_DRAFT_KEY), false);
});

test('一覧の商品に当てはまる行が 1 つもなければ戻さない', () => {
  const s = memoryStorage();
  saveBulkDraft(s, draft, 1000);
  assert.equal(loadBulkDraft(s, new Set([9]), 2000), null);
});

test('12 時間より古い控えは戻さず、消す', () => {
  const s = memoryStorage();
  saveBulkDraft(s, draft, 1000);
  assert.equal(loadBulkDraft(s, new Set([1, 3]), 1000 + BULK_DRAFT_MAX_AGE_MS + 1), null);
  assert.equal(s.raw.has(BULK_DRAFT_KEY), false);
});

test('こわれた控え・形のちがう控えは戻さず、消す', () => {
  const s = memoryStorage();
  s.setItem(BULK_DRAFT_KEY, '{こわれた');
  assert.equal(loadBulkDraft(s, new Set([1]), 2000), null);
  assert.equal(s.raw.has(BULK_DRAFT_KEY), false);
  s.setItem(BULK_DRAFT_KEY, JSON.stringify({ savedAt: 1000, draft: { date: '2026-12-24', list: 'x' } }));
  assert.equal(loadBulkDraft(s, new Set([1]), 2000), null);
  assert.equal(s.raw.has(BULK_DRAFT_KEY), false);
});

test('知らない種類は「選んでいない」に戻す（反対の記録をしないように）', () => {
  const s = memoryStorage();
  s.setItem(BULK_DRAFT_KEY, JSON.stringify({ savedAt: 1000, draft: { ...draft, kind: 'sell' } }));
  assert.equal(loadBulkDraft(s, new Set([1, 3]), 2000)?.kind, null);
});

test('同じ商品の行が 2 つあれば、前の 1 つだけ戻す・数が文字でない行は外す', () => {
  const s = memoryStorage();
  const list = [
    { productId: 1, quantityText: '2' },
    { productId: 1, quantityText: '7' },
    { productId: 3, quantityText: 5 },
  ];
  s.setItem(BULK_DRAFT_KEY, JSON.stringify({ savedAt: 1000, draft: { ...draft, list } }));
  assert.deepEqual(loadBulkDraft(s, new Set([1, 3]), 2000)?.list, [{ productId: 1, quantityText: '2' }]);
});

test('消すと戻らない', () => {
  const s = memoryStorage();
  saveBulkDraft(s, draft, 1000);
  clearBulkDraft(s);
  assert.equal(loadBulkDraft(s, new Set([1, 3]), 2000), null);
});

test('保存の場所がいっぱいでも、エラーにしない', () => {
  const s = { ...memoryStorage(), setItem: () => { throw new Error('QuotaExceededError'); } };
  assert.doesNotThrow(() => saveBulkDraft(s, draft, 1000));
});
