// 在庫の見分け（2026-12-07 に store.tsx から切り出し。テストで読めるように JSX なしのファイルにした）

// 在庫が発注点以下なら「残り少ない」（R4）
export function isLow(p: { stock: number; reorderPoint: number }): boolean {
  return p.stock <= p.reorderPoint;
}

// 在庫が 0 なら「在庫なし」（講師の指摘 3 回目 ⑥。残り少ないと言葉と色で分ける）
export function isOutOfStock(p: { stock: number }): boolean {
  return p.stock === 0;
}