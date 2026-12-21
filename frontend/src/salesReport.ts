// 売上・粗利の画面の計算（JSX なしでテストできるように分けている）

// 上の合計に入っていない商品の理由。入っていれば null（#41）
// 合計は「売上 − 原価 ＝ 粗利」がそろうよう、売値と仕入れ価格の両方がある商品だけで出している（API の決まり）
export function notInTotalReason(item: { sales: number | null; cost: number | null }): string | null {
  if (item.sales !== null && item.cost !== null) return null;
  if (item.sales === null && item.cost === null) return '※ 売値と仕入れ価格が入っていなかったので、上の合計に入っていません';
  return item.sales === null
    ? '※ 売れた時に売値が入っていなかったので、上の合計に入っていません'
    : '※ 仕入れ価格が入っていなかったので、上の合計に入っていません';
}