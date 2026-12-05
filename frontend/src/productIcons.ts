// 商品の絵の一覧（見た目の 2 回目。2026-12-05）
// サーバーの backend/product_icon.go と同じ値。絵を足すときは両方と public/icons/products/ に足す

export type ProductIconKey = 'blend' | 'decaf' | 'hojicha' | 'giftbox' | 'filter' | 'sweets';

export const PRODUCT_ICONS: readonly { key: ProductIconKey; label: string }[] = [
  { key: 'blend', label: 'ブレンド' },
  { key: 'decaf', label: 'カフェインレス' },
  { key: 'hojicha', label: 'ほうじ茶' },
  { key: 'giftbox', label: 'ギフト箱' },
  { key: 'filter', label: 'フィルター' },
  { key: 'sweets', label: '焼き菓子' },
];

// 絵のファイルの場所。絵なし・一覧にない値は null（画面は名前の 1 文字の丸を出す）
export function iconSrc(icon: string | null): string | null {
  if (!icon || !PRODUCT_ICONS.some((i) => i.key === icon)) return null;
  return `/icons/products/${icon}.webp`;
}

// 編集の欄に入れる値。一覧にない値（DB を手で書いた・絵を減らした）は「絵なし」で開き、保存が 422 で止まらないようにする
export function iconForInput(icon: string | null): string {
  return icon && iconSrc(icon) ? icon : '';
}

// 絵なしの丸に出す 1 文字（絵文字などを途中で割らないよう、文字ごとに数える）
export function initialOf(name: string): string {
  return Array.from(name.trim())[0] ?? '？';
}
