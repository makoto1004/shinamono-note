// 二度押しを止める仕組みのテスト（#46。ページごとに違っていた書き方を 1 つにそろえた）
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createSubmitGuard } from './submitGuard.ts';

test('動いているあいだの 2 回目は動かさない', async () => {
  const guard = createSubmitGuard();
  let calls = 0;
  let finish: () => void = () => {};
  const first = guard.run(() => new Promise<string>((resolve) => { calls++; finish = () => resolve('done'); }));
  const second = await guard.run(async () => { calls++; return 'second'; });
  assert.deepEqual(second, { skipped: true });
  finish();
  assert.deepEqual(await first, { skipped: false, value: 'done' });
  assert.equal(calls, 1);
});

test('終わったら、また動かせる', async () => {
  const guard = createSubmitGuard();
  await guard.run(async () => 1);
  assert.deepEqual(await guard.run(async () => 2), { skipped: false, value: 2 });
});

test('失敗しても、止めたままにしない', async () => {
  const guard = createSubmitGuard();
  await assert.rejects(guard.run(async () => { throw new Error('x'); }));
  assert.equal(guard.isRunning(), false);
});