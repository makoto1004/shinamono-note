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

// 架空のお店の商品（実在のお店のデータではない）
const INITIAL_PRODUCTS: Product[] = [
  { id: 1, code: 'CF-001', name: 'ブレンドコーヒー豆 200g', stock: 24, reorderPoint: 10, supplier: 'みどり珈琲焙煎所', costPrice: 780, active: true },
  { id: 2, code: 'CF-002', name: 'カフェインレス豆 200g', stock: 4, reorderPoint: 6, supplier: 'みどり珈琲焙煎所', costPrice: 920, active: true },
  { id: 3, code: 'TE-010', name: 'ほうじ茶ティーバッグ 10包', stock: 15, reorderPoint: 8, supplier: '山なみ茶園', costPrice: 340, active: true },
  { id: 4, code: 'GD-101', name: 'ドリップバッグ用ギフト箱', stock: 0, reorderPoint: 5, supplier: 'はこや紙工', costPrice: 120, active: true },
  { id: 5, code: 'GD-102', name: 'ペーパーフィルター 100枚', stock: 7, reorderPoint: 7, supplier: '', costPrice: null, active: true },
  { id: 6, code: 'SW-201', name: '焼き菓子アソート（旧）', stock: 0, reorderPoint: 0, supplier: 'こむぎ工房', costPrice: 450, active: false },
];

const INITIAL_MOVEMENTS: Movement[] = [
  { id: 1, productId: 1, kind: 'initial', quantity: 30, stockAfter: 30, note: '登録時の在庫', createdAt: '2026-11-01T10:00' },
  { id: 2, productId: 1, kind: 'out', quantity: 6, stockAfter: 24, note: '店頭販売', createdAt: '2026-11-10T18:30' },
  { id: 3, productId: 2, kind: 'initial', quantity: 10, stockAfter: 10, note: '登録時の在庫', createdAt: '2026-11-01T10:05' },
  { id: 4, productId: 2, kind: 'out', quantity: 6, stockAfter: 4, note: '', createdAt: '2026-11-12T17:10' },
  { id: 5, productId: 3, kind: 'initial', quantity: 15, stockAfter: 15, note: '登録時の在庫', createdAt: '2026-11-02T09:00' },
  { id: 6, productId: 4, kind: 'initial', quantity: 5, stockAfter: 5, note: '登録時の在庫', createdAt: '2026-11-02T09:10' },
  { id: 7, productId: 4, kind: 'out', quantity: 5, stockAfter: 0, note: 'ギフト注文', createdAt: '2026-11-11T14:00' },
  { id: 8, productId: 5, kind: 'initial', quantity: 7, stockAfter: 7, note: '登録時の在庫', createdAt: '2026-11-03T11:00' },
  { id: 9, productId: 6, kind: 'initial', quantity: 3, stockAfter: 3, note: '登録時の在庫', createdAt: '2026-10-01T10:00' },
  { id: 10, productId: 6, kind: 'out', quantity: 3, stockAfter: 0, note: '', createdAt: '2026-10-20T16:00' },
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
  login: (email: string, password: string) => string | null;
  logout: () => void;
  addProduct: (input: ProductInput) => Result;
  updateProduct: (id: number, input: ProductInput) => Result;
  discontinueProduct: (id: number) => void;
  resumeProduct: (id: number) => void;
  recordMovement: (productId: number, kind: 'in' | 'out', quantityText: string, note: string) => Result;
};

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
    // 試作品では、空でなければどの値でもログインできる
    login(email, password) {
      if (!email.trim() || !password) return 'メールアドレスとパスワードを入れてください';
      setLoggedIn(true);
      return null;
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
      }]);
      // 登録時の在庫も履歴に残す（R3）
      setMovements([...movements, { id: nextId(movements), productId: id, kind: 'initial', quantity: stock, stockAfter: stock, note: '登録時の在庫', createdAt: nowText() }]);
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
      setProducts(products.map((p) => p.id === id ? { ...p, active: false } : p));
    },
    resumeProduct(id) {
      setProducts(products.map((p) => p.id === id ? { ...p, active: true } : p));
    },
    recordMovement(productId, kind, quantityText, note) {
      const product = products.find((p) => p.id === productId);
      if (!product) return { ok: false, errors: { productId: '商品を選んでください' } };
      const q = quantityText.trim();
      if (!/^\d+$/.test(q) || Number(q) < 1) return { ok: false, errors: { quantity: '数は 1 以上の整数で入れてください（R6）' } };
      const quantity = Number(q);
      const stockAfter = kind === 'in' ? product.stock + quantity : product.stock - quantity;
      if (stockAfter < 0) {
        return { ok: false, errors: { quantity: `在庫が足りません。今の在庫は ${product.stock} 個です（R1）` } };
      }
      setProducts(products.map((p) => p.id === productId ? { ...p, stock: stockAfter } : p));
      setMovements([...movements, { id: nextId(movements), productId, kind, quantity, stockAfter, note: note.trim(), createdAt: nowText() }]);
      return { ok: true, id: productId };
    },
  };

  return <StoreContext.Provider value={value}>{children}</StoreContext.Provider>;
}

export function useStore(): StoreValue {
  const v = useContext(StoreContext);
  if (!v) throw new Error('StoreProvider の外で使われています');
  return v;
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
