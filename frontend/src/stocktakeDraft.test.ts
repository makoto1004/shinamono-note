// 棚卸しの途中の数の控え（2026-12-24）のテスト
// ログインの期限が切れて［ログインし直す］を押しても、数えた数が消えないようにする
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DRAFT_KEY, DRAFT_MAX_AGE_MS, clearDraft, loadDraft, saveDraft, type StocktakeDraft } from './stocktakeDraft.ts';

function memoryStorage() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k),
    raw: m,
  };
}

const draft: StocktakeDraft = {
  date: '2026-12-31',
  counts: { 1: '22', 2: '4' },
  bookAt: { 1: 24, 2: 4 },
  notes: { 1: '破損' },
  stocktakeNote: '12月末',
};

test('控えた数を、同じ商品があれば元に戻せる', () => {
  const s = memoryStorage();
  saveDraft(s, draft, 1000);
  assert.deepEqual(loadDraft(s, new Set([1, 2]), 2000), draft);
});

test('販売終了などで一覧にない商品の数は戻さない', () => {
  const s = memoryStorage();
  saveDraft(s, draft, 1000);
  const r = loadDraft(s, new Set([2]), 2000);
  assert.deepEqual(r?.counts, { 2: '4' });
  assert.deepEqual(r?.bookAt, { 2: 4 });
  assert.deepEqual(r?.notes, {});
});

test('数もメモも何も入っていなければ、控えを消す', () => {
  const s = memoryStorage();
  saveDraft(s, draft, 1000);
  saveDraft(s, { date: '2026-12-31', counts: { 1: '  ' }, bookAt: {}, notes: {}, stocktakeNote: '' }, 1000);
  assert.equal(s.raw.has(DRAFT_KEY), false);
});

test('古すぎる控えは使わずに消す', () => {
  const s = memoryStorage();
  saveDraft(s, draft, 1000);
  assert.equal(loadDraft(s, new Set([1, 2]), 1000 + DRAFT_MAX_AGE_MS + 1), null);
  assert.equal(s.raw.has(DRAFT_KEY), false);
});

test('読めない控えは消して null', () => {
  const s = memoryStorage();
  s.setItem(DRAFT_KEY, '{こわれた');
  assert.equal(loadDraft(s, new Set([1]), 0), null);
  assert.equal(s.raw.has(DRAFT_KEY), false);
  s.setItem(DRAFT_KEY, JSON.stringify({ savedAt: 0, draft: { counts: 'x' } }));
  assert.equal(loadDraft(s, new Set([1]), 0), null);
});

test('一覧の商品に当てはまる数が 1 つもなければ null', () => {
  const s = memoryStorage();
  saveDraft(s, draft, 1000);
  assert.equal(loadDraft(s, new Set([99]), 2000), null);
});

test('clearDraft で消える', () => {
  const s = memoryStorage();
  saveDraft(s, draft, 1000);
  clearDraft(s);
  assert.equal(loadDraft(s, new Set([1, 2]), 2000), null);
});
