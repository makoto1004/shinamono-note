// 入力欄のエラーの扱い（JSX なしでテストできるように分けている）

// 保存できなかったとき、どの欄へ移るか。画面の上から並べた順（order）で、最初にエラーのある欄を返す。
// 欄に結び付かないエラー（form など）しかなければ null（そのときは画面の上のまとめの文を見せる）
export function firstErrorField(errors: Record<string, string | undefined>, order: readonly string[]): string | null {
  return order.find((key) => Boolean(errors[key])) ?? null;
}
