// 入力の上限（2026-12-07、講師の指摘 3 回目 ⑦）。DB の CHECK と API の確かめと同じ数にする
// JSX のないファイルにして、node --test で確かめられるようにした

export const LIMITS = {
  name: 100, // 商品名（文字）
  code: 32, // 商品コード（文字）
  supplier: 100, // 仕入れ先（文字）
  note: 200, // 入出荷・棚卸しのメモ（文字）
  count: 999999, // 在庫・発注点・数（個）
  price: 9999999, // 仕入れ価格・売値（円）
  orderQty: 99999, // いつもの発注数・たのんだ数（個。2026-12-13）
  correctNote: 150, // 訂正のメモ（文字）。アプリが付ける「訂正：…の記録」と合わせて note の 200 に収まるように
  stocktakeNote: 100, // 棚卸しの原因のメモ（文字）
} as const;

// 数の入力を読む。全角の数字・カンマも受け付ける（業務ルール 3 章）。整数でなければ null
export function parseCount(text: string): number | null {
  const s = text.normalize('NFKC').replace(/,/g, '').trim();
  return /^\d+$/.test(s) ? Number(s) : null;
}

type LimitInput = { name: string; code: string; supplier: string; stock: string; reorderPoint: string; costPrice: string; salePrice: string; usualOrderQty?: string };
type LimitErrors = Partial<Record<keyof LimitInput, string>>;

// 文字数は API と同じく、前後の空白を除いた文字の数（サロゲートペアも 1 文字）
const len = (s: string) => [...s.trim()].length;

// 上限を超えた欄だけエラーの文を返す（空・数でないなどは validateProduct が見る）
export function checkProductLimits(input: LimitInput, checkStock: boolean): LimitErrors {
  const e: LimitErrors = {};
  if (len(input.name) > LIMITS.name) e.name = `商品名は ${LIMITS.name} 文字以内で入れてください`;
  if (len(input.code) > LIMITS.code) e.code = `商品コードは ${LIMITS.code} 文字以内で入れてください`;
  if (len(input.supplier) > LIMITS.supplier) e.supplier = `仕入れ先は ${LIMITS.supplier} 文字以内で入れてください`;
  const over = (text: string, max: number) => {
    const n = parseCount(text);
    return n !== null && n > max;
  };
  const count = LIMITS.count.toLocaleString('ja-JP');
  const price = LIMITS.price.toLocaleString('ja-JP');
  if (checkStock && over(input.stock, LIMITS.count)) e.stock = `在庫数は ${count} までで入れてください`;
  if (over(input.reorderPoint, LIMITS.count)) e.reorderPoint = `発注点は ${count} までで入れてください`;
  if (over(input.costPrice, LIMITS.price)) e.costPrice = `仕入れ価格は ${price} 円までで入れてください`;
  if (over(input.salePrice, LIMITS.price)) e.salePrice = `売値は ${price} 円までで入れてください`;
  if (over(input.usualOrderQty ?? '', LIMITS.orderQty)) e.usualOrderQty = `いつもの発注数は ${LIMITS.orderQty.toLocaleString('ja-JP')} までで入れてください`;
  return e;
}