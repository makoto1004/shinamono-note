// 試作品用の仮のデータ置き場。ブラウザの中だけで動き、再読み込みで最初に戻る。
// 本番では Go の API と PostgreSQL に置きかえる。業務ルール（R1〜R6）はここで先に試す。
import { createContext, useContext, useState, type ReactNode } from 'react';

export type Product = {
  id: number;
  code: string;
  name: string;
  stock: number;
  reorderPoint: number;
  supplier: string;
  costPrice: number | null;
  active: boolean;
  // 発注済みの印（R9）。'2026-11-18' の形。印がなければ null
  orderedAt: string | null;
};

export type MovementKind = 'initial' | 'in' | 'out';

export type Movement = {
  id: number;
  productId: number;
  kind: MovementKind;
  quantity: number;
  stockAfter: number;
  note: string;
  createdAt: string;
  // 訂正の記録なら、訂正のもとの記録の id（R7）
  correctsId: number | null;
};

export type ProductInput = {
  code: string;
  name: string;
  stock: string;
  reorderPoint: string;
  supplier: string;
  costPrice: string;
};

export type FieldErrors = Partial<Record<keyof ProductInput | 'quantity' | 'productId', string>>;

type Result = { ok: true; id: number } | { ok: false; errors: FieldErrors };
// 入出荷の結果。入荷で発注済みの印を外したら unmarked が true（R9）
type MoveResult = { ok: true; id: number; unmarked: boolean } | { ok: false; errors: FieldErrors };

export type OrderState = 'unordered' | 'waiting' | 'none';

// まとめて出荷（S7）の1行
export type BulkRow = { productId: number; quantityText: string };
export type BulkLine = { product: Product; quantity: number; after: number };
export type BulkCheck =
  | { ok: true; lines: BulkLine[] }
  | { ok: false; rowErrors: Record<number, string>; message?: string };
type BulkResult = { ok: true; count: number } | { ok: false; rowErrors: Record<number, string>; message?: string };

// 架空のお店の商品（実在のお店のデータではない）
const INITIAL_PRODUCTS: Product[] = [
  { id: 1, code: 'CF-001', name: 'ブレンドコーヒー豆 200g', stock: 24, reorderPoint: 10, supplier: 'みどり珈琲焙煎所', costPrice: 780, active: true, orderedAt: null },
  { id: 2, code: 'CF-002', name: 'カフェインレス豆 200g', stock: 4, reorderPoint: 6, supplier: 'みどり珈琲焙煎所', costPrice: 920, active: true, orderedAt: '2026-11-18' },
  { id: 3, code: 'TE-010', name: 'ほうじ茶ティーバッグ 10包', stock: 15, reorderPoint: 8, supplier: '山なみ茶園', costPrice: 340, active: true, orderedAt: null },
  { id: 4, code: 'GD-101', name: 'ドリップバッグ用ギフト箱', stock: 0, reorderPoint: 5, supplier: 'はこや紙工', costPrice: 120, active: true, orderedAt: null },
  { id: 5, code: 'GD-102', name: 'ペーパーフィルター 100枚', stock: 7, reorderPoint: 7, supplier: '', costPrice: null, active: true, orderedAt: null },
  { id: 6, code: 'SW-201', name: '焼き菓子アソート（旧）', stock: 0, reorderPoint: 0, supplier: 'こむぎ工房', costPrice: 450, active: false, orderedAt: null },
];

const INITIAL_MOVEMENTS: Movement[] = [
  { id: 1, productId: 1, kind: 'initial', quantity: 30, stockAfter: 30, note: '登録時の在庫', createdAt: '2026-11-01T10:00', correctsId: null },
  { id: 2, productId: 1, kind: 'out', quantity: 6, stockAfter: 24, note: '店頭販売', createdAt: '2026-11-10T18:30', correctsId: null },
  { id: 3, productId: 2, kind: 'initial', quantity: 10, stockAfter: 10, note: '登録時の在庫', createdAt: '2026-11-01T10:05', correctsId: null },
  { id: 4, productId: 2, kind: 'out', quantity: 6, stockAfter: 4, note: '', createdAt: '2026-11-12T17:10', correctsId: null },
  { id: 5, productId: 3, kind: 'initial', quantity: 15, stockAfter: 15, note: '登録時の在庫', createdAt: '2026-11-02T09:00', correctsId: null },
  { id: 6, productId: 4, kind: 'initial', quantity: 5, stockAfter: 5, note: '登録時の在庫', createdAt: '2026-11-02T09:10', correctsId: null },
  { id: 7, productId: 4, kind: 'out', quantity: 5, stockAfter: 0, note: 'ギフト注文', createdAt: '2026-11-11T14:00', correctsId: null },
  { id: 8, productId: 5, kind: 'initial', quantity: 7, stockAfter: 7, note: '登録時の在庫', createdAt: '2026-11-03T11:00', correctsId: null },
  { id: 9, productId: 6, kind: 'initial', quantity: 3, stockAfter: 3, note: '登録時の在庫', createdAt: '2026-10-01T10:00', correctsId: null },
  { id: 10, productId: 6, kind: 'out', quantity: 3, stockAfter: 0, note: '', createdAt: '2026-10-20T16:00', correctsId: null },
];

const NON_NEGATIVE_INT = /^\d+$/;

function nowText(): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

// 商品の入力チェック（登録と編集で共通）
function validateProduct(input: ProductInput, products: Product[], selfId: number | null, checkStock: boolean): FieldErrors {
  const errors: FieldErrors = {};
  const code = input.code.trim();
  if (!input.name.trim()) errors.name = '商品名を入れてください';
  if (!code) errors.code = '商品コードを入れてください';
  else if (products.some((p) => p.code === code && p.id !== selfId)) errors.code = 'この商品コードはすでに使われています（R2）';
  if (checkStock && !NON_NEGATIVE_INT.test(input.stock.trim())) errors.stock = '在庫数は 0 以上の整数で入れてください';
  if (!NON_NEGATIVE_INT.test(input.reorderPoint.trim())) errors.reorderPoint = '発注点は 0 以上の整数で入れてください';
  if (input.costPrice.trim() && !NON_NEGATIVE_INT.test(input.costPrice.trim())) errors.costPrice = '仕入れ価格は 0 以上の整数（円）で入れてください';
  return errors;
}

type StoreValue = {
  products: Product[];
  movements: Movement[];
  loggedIn: boolean;
  login: () => void;
  logout: () => void;
  addProduct: (input: ProductInput) => Result;
  updateProduct: (id: number, input: ProductInput) => Result;
  discontinueProduct: (id: number) => void;
  resumeProduct: (id: number) => void;
  recordMovement: (productId: number, kind: 'in' | 'out', quantityText: string, note: string, correctsId?: number | null) => MoveResult;
  setOrdered: (id: number, on: boolean) => void;
  validateBulkOut: (rows: BulkRow[]) => BulkCheck;
  recordBulkOut: (rows: BulkRow[], note: string) => BulkResult;
};

function todayText(): string {
  return nowText().slice(0, 10);
}

// 訂正できる記録か（R7）：登録の記録・訂正の記録・すでに訂正された記録・販売終了の商品の記録は不可
export function canCorrect(m: Movement, movements: Movement[], products: Product[]): boolean {
  if (m.kind === 'initial' || m.correctsId !== null) return false;
  if (isCorrected(m, movements)) return false;
  return products.find((p) => p.id === m.productId)?.active ?? false;
}

export function isCorrected(m: Movement, movements: Movement[]): boolean {
  return movements.some((x) => x.correctsId === m.id);
}

const StoreContext = createContext<StoreValue | null>(null);

export function StoreProvider({ children }: { children: ReactNode }) {
  const [products, setProducts] = useState<Product[]>(INITIAL_PRODUCTS);
  const [movements, setMovements] = useState<Movement[]>(INITIAL_MOVEMENTS);
  const [loggedIn, setLoggedIn] = useState(false);

  const nextId = (list: { id: number }[]) => list.reduce((m, x) => Math.max(m, x.id), 0) + 1;

  const value: StoreValue = {
    products,
    movements,
    loggedIn,
    // 試作品では、押すだけでログインできる（本物では AWS Cognito でログインする）
    login() {
      setLoggedIn(true);
    },
    logout() {
      setLoggedIn(false);
    },
    addProduct(input) {
      const errors = validateProduct(input, products, null, true);
      if (Object.keys(errors).length) return { ok: false, errors };
      const id = nextId(products);
      const stock = Number(input.stock.trim());
      setProducts([...products, {
        id,
        code: input.code.trim(),
        name: input.name.trim(),
        stock,
        reorderPoint: Number(input.reorderPoint.trim()),
        supplier: input.supplier.trim(),
        costPrice: input.costPrice.trim() ? Number(input.costPrice.trim()) : null,
        active: true,
        orderedAt: null,
      }]);
      // 登録時の在庫も履歴に残す（R3）
      setMovements([...movements, { id: nextId(movements), productId: id, kind: 'initial', quantity: stock, stockAfter: stock, note: '登録時の在庫', createdAt: nowText(), correctsId: null }]);
      return { ok: true, id };
    },
    updateProduct(id, input) {
      // 在庫数は編集では変えない（R3）
      const errors = validateProduct(input, products, id, false);
      if (Object.keys(errors).length) return { ok: false, errors };
      setProducts(products.map((p) => p.id === id ? {
        ...p,
        code: input.code.trim(),
        name: input.name.trim(),
        reorderPoint: Number(input.reorderPoint.trim()),
        supplier: input.supplier.trim(),
        costPrice: input.costPrice.trim() ? Number(input.costPrice.trim()) : null,
      } : p));
      return { ok: true, id };
    },
    // 削除はせず、販売終了にする（R5）
    discontinueProduct(id) {
      setProducts(products.map((p) => p.id === id ? { ...p, active: false, orderedAt: null } : p));
    },
    resumeProduct(id) {
      setProducts(products.map((p) => p.id === id ? { ...p, active: true, orderedAt: null } : p));
    },
    recordMovement(productId, kind, quantityText, note, correctsId = null) {
      const product = products.find((p) => p.id === productId && p.active);
      if (!product) return { ok: false, errors: { productId: '商品を選んでください' } };
      // 訂正は、同じ商品の、反対の種類の記録だけ（R7）
      if (correctsId !== null) {
        const original = movements.find((m) => m.id === correctsId);
        if (!original || original.productId !== productId || original.kind === kind || !canCorrect(original, movements, products)) {
          return { ok: false, errors: { quantity: 'この記録は訂正できません' } };
        }
      }
      const q = quantityText.trim();
      if (!/^\d+$/.test(q) || Number(q) < 1) return { ok: false, errors: { quantity: '数は 1 以上の整数で入れてください（R6）' } };
      const quantity = Number(q);
      const stockAfter = kind === 'in' ? product.stock + quantity : product.stock - quantity;
      if (stockAfter < 0) {
        return { ok: false, errors: { quantity: `在庫が足りません。今の在庫は ${product.stock} 個です（R1）` } };
      }
      // 入荷すると発注済みの印が外れる（R9）。訂正の入荷は品物が届いたわけではないので外さない
      const unmarked = kind === 'in' && correctsId === null && product.orderedAt !== null;
      setProducts(products.map((p) => p.id === productId ? { ...p, stock: stockAfter, orderedAt: unmarked ? null : p.orderedAt } : p));
      setMovements([...movements, { id: nextId(movements), productId, kind, quantity, stockAfter, note: note.trim(), createdAt: nowText(), correctsId }]);
      return { ok: true, id: productId, unmarked };
    },
    // 発注済みの印を付ける／外す（R9）。販売終了の商品には付けない
    setOrdered(id, on) {
      setProducts(products.map((p) => p.id === id && p.active ? { ...p, orderedAt: on ? todayText() : null } : p));
    },
    validateBulkOut(rows) {
      return checkBulk(rows, products);
    },
    // 全部か、1つも記録しない（S7）
    recordBulkOut(rows, note) {
      const r = checkBulk(rows, products);
      if (!r.ok) return r;
      const at = nowText();
      let id = nextId(movements);
      const added: Movement[] = r.lines.map((l) => ({
        id: id++, productId: l.product.id, kind: 'out', quantity: l.quantity, stockAfter: l.after, note: note.trim(), createdAt: at, correctsId: null,
      }));
      const afterById = new Map(r.lines.map((l) => [l.product.id, l.after]));
      setProducts(products.map((p) => afterById.has(p.id) ? { ...p, stock: afterById.get(p.id)! } : p));
      setMovements([...movements, ...added]);
      return { ok: true, count: added.length };
    },
  };

  return <StoreContext.Provider value={value}>{children}</StoreContext.Provider>;
}

export function useStore(): StoreValue {
  const v = useContext(StoreContext);
  if (!v) throw new Error('StoreProvider の外で使われています');
  return v;
}

// まとめて出荷の入力チェック。空の欄は記録しない
function checkBulk(rows: BulkRow[], products: Product[]): BulkCheck {
  const rowErrors: Record<number, string> = {};
  const lines: BulkLine[] = [];
  for (const row of rows) {
    const q = row.quantityText.trim();
    if (!q) continue;
    const product = products.find((p) => p.id === row.productId && p.active);
    if (!product) continue;
    if (!/^\d+$/.test(q) || Number(q) < 1) {
      rowErrors[row.productId] = '数は 1 以上の整数で入れてください（R6）';
      continue;
    }
    const quantity = Number(q);
    const after = product.stock - quantity;
    if (after < 0) {
      rowErrors[row.productId] = `在庫が足りません。今の在庫は ${product.stock} 個です（R1）`;
      continue;
    }
    lines.push({ product, quantity, after });
  }
  if (Object.keys(rowErrors).length) return { ok: false, rowErrors };
  if (!lines.length) return { ok: false, rowErrors, message: '数を入れた商品がありません' };
  return { ok: true, lines };
}

// 発注の状態：未発注（残り少ない・印なし）／入荷待ち（印あり）／そのほか
export function orderState(p: Product): OrderState {
  if (!p.active) return 'none';
  if (p.orderedAt !== null) return 'waiting';
  return isLow(p) ? 'unordered' : 'none';
}

// 在庫が発注点以下なら「残り少ない」（R4）
export function isLow(p: Product): boolean {
  return p.stock <= p.reorderPoint;
}

export function stockValue(p: Product): number | null {
  return p.costPrice === null ? null : p.costPrice * p.stock;
}

export function yen(n: number): string {
  return `${n.toLocaleString('ja-JP')}円`;
}

export function productToInput(p: Product): ProductInput {
  return {
    code: p.code,
    name: p.name,
    stock: String(p.stock),
    reorderPoint: String(p.reorderPoint),
    supplier: p.supplier,
    costPrice: p.costPrice === null ? '' : String(p.costPrice),
  };
}

export const KIND_LABEL: Record<MovementKind, string> = {
  initial: '登録',
  in: '入荷',
  out: '出荷',
};
