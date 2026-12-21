// 送信ボタンの二度押しを止めるフック（#46）。どのページもこれを使う
// busy はボタンを押せなくする・「記録しています…」と出すための state。run の中で API を呼ぶ
import { useRef, useState } from 'react';
import { createSubmitGuard, type GuardResult } from './submitGuard';

export function useSubmitting() {
  const guard = useRef(createSubmitGuard());
  const [busy, setBusy] = useState(false);

  async function run<T>(fn: () => Promise<T>): Promise<GuardResult<T>> {
    if (guard.current.isRunning()) return { skipped: true };
    setBusy(true);
    try {
      return await guard.current.run(fn);
    } finally {
      setBusy(false);
    }
  }

  return { busy, run };
}