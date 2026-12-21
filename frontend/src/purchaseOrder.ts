
import { LIMITS } from './productLimits.ts';// 発注書の計算（2026-12-13）。画面から切り出し、テストで読めるように JSX なしのファイルにした
// 設計書：docs/superpowers/specs/2026-12-13-purchase-order-design.md

// 発注書に使う商品の項目（store の Product の一部）
export type OrderSource = {
  id: number;
  code: string;
  name: string;
  stock: number;
  reorderPoint: number;
  supplier: string | null;
  active: boolean;
  orderedAt: string | null;
  usualOrderQty: number | null;
};

export const UNREGISTERED_SUPPLIER = '仕入れ先が未登録';
export const ORDER_QTY_MAX = LIMITS.orderQty;
export const formatQtyError = `数は 1〜${LIMITS.orderQty} の整数で入れてください`;

// 未発注（販売中・在庫 ≦ 発注点・発注済みの印なし）の商品を、仕入れ先ごとにまとめる
// 仕入れ先は前後の空白を取って比べる。空は「未登録」にまとめて最後に出す。中は商品コード順
export function groupBySupplier<T extends OrderSource>(products: T[]): { supplier: string; items: T[] }[] {
  const groups = new Map<string, T[]>();
  for (const p of products) {
    if (!p.active || p.orderedAt !== null || p.stock > p.reorderPoint) continue;
    const key = (p.supplier ?? '').trim() || UNREGISTERED_SUPPLIER;
    const list = groups.get(key) ?? [];
    list.push(p);
    groups.set(key, list);
  }
  const names = [...groups.keys()].filter((k) => k !== UNREGISTERED_SUPPLIER).sort((a, b) => a.localeCompare(b, 'ja'));
  if (groups.has(UNREGISTERED_SUPPLIER)) names.push(UNREGISTERED_SUPPLIER);
  return names.map((supplier) => ({
    supplier,
    items: [...groups.get(supplier)!].sort((a, b) => a.code.localeCompare(b.code, 'ja')),
  }));
}

// 数の欄を読む。1〜99999 の整数なら数、ほかは null。全角の数字・カンマも受け付ける（productLimits.ts の parseCount と同じ読み方。
// node --test で読めるよう、import せずに同じ処理を書いている）
export function parseOrderQty(text: string): number | null {
  const t = text.normalize('NFKC').replace(/,/g, '').trim();
  if (!/^\d+$/.test(t)) return null;
  const n = Number(t);
  return n >= 1 && n <= ORDER_QTY_MAX ? n : null;
}

// メールに貼る発注の文（仕入れ価格・金額は入れない）
export function buildOrderMail(input: { supplier: string; lines: { name: string; code: string; qty: number }[]; shopName: string }): string {
  const to = input.supplier === UNREGISTERED_SUPPLIER ? '（仕入れ先）' : input.supplier;
  return [
    `${to} 御中`,
    '',
    'いつもお世話になっております。',
    '下記のとおり発注いたします。',
    '',
    ...input.lines.map((l) => `・${l.name}（${l.code}）${l.qty} 個`),
    '',
    'よろしくお願いいたします。',
    input.shopName,
  ].join('\n');
}

// コピー・印刷・発注済みにするを止める理由。止めなくてよければ null（#38）
// checkedCount＝☑ を入れた商品の数、badCount＝そのうち数が空・まちがいの商品の数
export function orderBlockReason(checkedCount: number, badCount: number): string | null {
  if (checkedCount === 0) return '発注する商品に ☑ を入れてください';
  if (badCount > 0) return '数が入っていない商品があります。数を入れるか、☑ を外してください';
  return null;
}