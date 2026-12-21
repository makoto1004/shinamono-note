// 発注書の計算（仕入れ先のまとめ方・数の読み取り・メールの文）のテスト（2026-12-13）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { buildOrderMail, groupBySupplier, orderBlockReason, parseOrderQty, UNREGISTERED_SUPPLIER, type OrderSource } from './purchaseOrder.ts';

let nextId = 1;
function item(over: Partial<OrderSource>): OrderSource {
  return {
    id: nextId++, code: 'X', name: '品', stock: 1, reorderPoint: 5, supplier: '〇〇商店',
    active: true, orderedAt: null, usualOrderQty: null, ...over,
  };
}

test('前後の空白だけが違う仕入れ先は 1 つにまとめる', () => {
  const g = groupBySupplier([item({ code: 'B', supplier: '〇〇商店 ' }), item({ code: 'A', supplier: '〇〇商店' })]);
  assert.equal(g.length, 1);
  assert.equal(g[0].supplier, '〇〇商店');
  assert.deepEqual(g[0].items.map((p) => p.code), ['A', 'B']);
});

test('空と null の仕入れ先は「未登録」1 つにまとめ、最後に出す', () => {
  const g = groupBySupplier([
    item({ supplier: '' }), item({ supplier: null }), item({ supplier: '  ' }),
    item({ supplier: 'ゆき製菓' }), item({ supplier: 'あおい商事' }),
  ]);
  assert.deepEqual(g.map((x) => x.supplier), ['あおい商事', 'ゆき製菓', UNREGISTERED_SUPPLIER]);
  assert.equal(g[2].items.length, 3);
});

test('未発注でない商品（発注済み・販売終了・在庫が多い）は入らない', () => {
  const g = groupBySupplier([
    item({ orderedAt: '2026-12-13' }),
    item({ active: false }),
    item({ stock: 6, reorderPoint: 5 }),
  ]);
  assert.deepEqual(g, []);
});

test('数は 1〜99999 の整数だけを読む', () => {
  assert.equal(parseOrderQty('12'), 12);
  assert.equal(parseOrderQty(' 12 '), 12);
  assert.equal(parseOrderQty('99999'), 99999);
  // 全角の数字・カンマも受け付ける（業務ルール 3 章。商品の画面の数と同じ）
  assert.equal(parseOrderQty('１２'), 12);
  assert.equal(parseOrderQty('1,200'), 1200);
  for (const bad of ['', '0', '100000', '1.5', 'abc', '-3']) {
    assert.equal(parseOrderQty(bad), null, bad);
  }
});

test('メールの文は決まった形で作る', () => {
  const text = buildOrderMail({
    supplier: '〇〇商店',
    lines: [{ name: 'ドリップバッグ', code: 'CF-001', qty: 12 }, { name: '紙コップ', code: 'CP-010', qty: 100 }],
    shopName: 'テストのお店',
  });
  assert.equal(text, [
    '〇〇商店 御中',
    '',
    'いつもお世話になっております。',
    '下記のとおり発注いたします。',
    '',
    '・ドリップバッグ（CF-001）12 個',
    '・紙コップ（CP-010）100 個',
    '',
    'よろしくお願いいたします。',
    'テストのお店',
  ].join('\n'));
});

test('未登録の仕入れ先は宛名を「（仕入れ先）」にする', () => {
  const text = buildOrderMail({ supplier: UNREGISTERED_SUPPLIER, lines: [{ name: '豆', code: 'A', qty: 1 }], shopName: 'テストのお店' });
  assert.equal(text.split('\n')[0], '（仕入れ先） 御中');
});

// コピー・印刷・発注済みにするを止める理由（#38。品物のない発注メールを送らないように）
test('☑ の商品が 1 つもないときは止める', () => {
  assert.equal(orderBlockReason(0, 0), '発注する商品に ☑ を入れてください');
});

test('数が空・まちがいの商品があるときは止める', () => {
  assert.equal(orderBlockReason(3, 1), '数が入っていない商品があります。数を入れるか、☑ を外してください');
});

test('☑ があり、数がそろっていれば止めない', () => {
  assert.equal(orderBlockReason(2, 0), null);
});