// 商品の検索の絞り込み（商品一覧・まとめて入出荷・棚卸しで共通。#45 でまとめた）

// 商品名か商品コードに、探す言葉が含まれるか。大文字・小文字は区別しない。言葉が空なら全部に当てはまる
export function matchesQuery(product: { name: string; code: string }, query: string): boolean {
  const q = query.trim().toLowerCase();
  return !q || product.name.toLowerCase().includes(q) || product.code.toLowerCase().includes(q);
}