// 二度押しを止める仕組み（#46）。React の state は次の描画まで変わらないので、
// すばやく 2 回押すと state だけでは止められない。すぐに変わる変数で止める（JSX なしでテストできるように分けた）

export type GuardResult<T> = { skipped: true } | { skipped: false; value: T };

export function createSubmitGuard() {
  let running = false;
  return {
    isRunning: () => running,
    // fn を動かす。すでに動いているときは動かさず { skipped: true } を返す。失敗しても止めたままにしない
    async run<T>(fn: () => Promise<T>): Promise<GuardResult<T>> {
      if (running) return { skipped: true };
      running = true;
      try {
        return { skipped: false, value: await fn() };
      } finally {
        running = false;
      }
    },
  };
}