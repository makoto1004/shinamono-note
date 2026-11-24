// データ置き場。商品と在庫の記録は Go の API（PostgreSQL）から読み、書き込みも API で行う。
// 書き込んだあとは一覧を読み直して、画面とデータベースがずれないようにする。
// 業務ルール（R1〜R10）の最終の判定は API が行う。画面でも先に確かめて、すぐに理由を出す。
// ログインは、AWS Cognito を付けるまでの仮（押すだけでログインできる）
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';
import { api, type ApiError, type ApiMovement, type ApiProduct } from './api/client';

export type Product = {
  id: number;
  code: string;
  name: string;
  stock: number;
  reorderPoint: number;
  supplier: string;
  costPrice: number | null;
  active: boolean;
  // 発注済みの印（R9）。'2026-11-18' の形（この端末の日付）。印がなければ null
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
  // '2026-11-12T17:10' の形（この端末の日時）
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

// form は、項目に結びつかないエラー（サーバーにつながらないなど）
export type FieldErrors = Partial<Record<keyof ProductInput | 'quantity' | 'productId' | 'form', string>>;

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

// 履歴は新しいものから 100 件を読む（API の 1 回の上限）
export const MOVEMENT_LIMIT = 100;

// 数の入力を読む。全角の数字・カンマも受け付ける（業務ルール 3 章）。整数でなければ null
export function parseCount(text: string): number | null {
  const s = text.normalize('NFKC').replace(/,/g, '').trim();
  return /^\d+$/.test(s) ? Number(s) : null;
}

const pad = (n: number) => String(n).padStart(2, '0');

// UTC の日時 → この端末の '2026-11-12T17:10'
function localDateTime(iso: string): string {
  const d = new Date(iso);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function toProduct(p: ApiProduct): Product {
  return {
    id: p.id,
    code: p.code,
    name: p.name,
    stock: p.stock,
    reorderPoint: p.reorder_point,
    supplier: p.supplier ?? '',
    costPrice: p.cost_price,
    active: p.status === 'active',
    orderedAt: p.ordered_at ? localDateTime(p.ordered_at).slice(0, 10) : null,
  };
}

function toMovement(m: ApiMovement): Movement {
  return {
    id: m.id,
    productId: m.product_id,
    kind: m.kind,
    quantity: m.quantity,
    stockAfter: m.stock_after,
    note: m.note ?? '',
    createdAt: localDateTime(m.created_at),
    correctsId: m.corrects_id,
  };
}

// API の項目名 → 画面の項目名
const FIELD_NAME: Record<string, keyof FieldErrors> = {
  code: 'code',
  name: 'name',
  initial_stock: 'stock',
  reorder_point: 'reorderPoint',
  supplier: 'supplier',
  cost_price: 'costPrice',
  quantity: 'quantity',
  product_id: 'productId',
};

function toFieldErrors(error: ApiError): FieldErrors {
  const out: FieldErrors = {};
  for (const [key, text] of Object.entries(error.fields ?? {})) {
    const name = FIELD_NAME[key];
    if (name) out[name] = text;
    else out.form = text;
  }
  if (Object.keys(out).length === 0) out.form = error.message;
  return out;
}

// 商品の入力チェック（登録と編集で共通）。商品コードの重なりなど、最後の判定は API
function validateProduct(input: ProductInput, products: Product[], selfId: number | null, checkStock: boolean): FieldErrors {
  const errors: FieldErrors = {};
  const code = input.code.trim();
  if (!input.name.trim()) errors.name = '商品名を入れてください';
  if (!code) errors.code = '商品コードを入れてください';
  else if (products.some((p) => p.code === code && p.id !== selfId)) errors.code = 'この商品コードはすでに使われています（R2）';
  if (checkStock && parseCount(input.stock) === null) errors.stock = '在庫数は 0 以上の整数で入れてください';
  if (parseCount(input.reorderPoint) === null) errors.reorderPoint = '発注点は 0 以上の整数で入れてください';
  if (input.costPrice.trim() && parseCount(input.costPrice) === null) errors.costPrice = '仕入れ価格は 0 以上の整数（円）で入れてください';
  return errors;
}

// 商品の入力 → API に送る形（空の仕入れ先・仕入れ価格は null）
function productBody(input: ProductInput) {
  return {
    code: input.code.trim(),
    name: input.name.trim(),
    reorder_point: parseCount(input.reorderPoint),
    supplier: input.supplier.trim() || null,
    cost_price: input.costPrice.trim() ? parseCount(input.costPrice) : null,
  };
}

type StoreValue = {
  products: Product[];
  movements: Movement[];
  // 最初の読み込み中か・読み込みのエラー
  loading: boolean;
  loadError: string;
  reload: () => Promise<void>;
  loggedIn: boolean;
  login: () => void;
  logout: () => void;
  addProduct: (input: ProductInput) => Promise<Result>;
  updateProduct: (id: number, input: ProductInput) => Promise<Result>;
  // 失敗したら理由の文を返す（成功は null）
  discontinueProduct: (id: number) => Promise<string | null>;
  resumeProduct: (id: number) => Promise<string | null>;
  setOrdered: (id: number, on: boolean) => Promise<string | null>;
  recordMovement: (productId: number, kind: 'in' | 'out', quantityText: string, note: string, correctsId?: number | null) => Promise<MoveResult>;
  validateBulkOut: (rows: BulkRow[]) => BulkCheck;
  recordBulkOut: (rows: BulkRow[], note: string) => Promise<BulkResult>;
};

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
  const [products, setProducts] = useState<Product[]>([]);
  const [movements, setMovements] = useState<Movement[]>([]);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [loggedIn, setLoggedIn] = useState(false);

  const reload = useCallback(async () => {
    const [p, m] = await Promise.all([
      api<{ items: ApiProduct[] }>('GET', '/api/products?include_ended=true'),
      api<{ items: ApiMovement[] }>('GET', `/api/stock-movements?limit=${MOVEMENT_LIMIT}`),
    ]);
    if (!p.ok || !m.ok) {
      setLoadError((!p.ok ? p.error : !m.ok ? m.error : null)?.message ?? '読み込めませんでした');
      return;
    }
    setLoadError('');
    setProducts(p.data.items.map(toProduct));
    setMovements(m.data.items.map(toMovement));
  }, []);

  const value: StoreValue = {
    products,
    movements,
    loading,
    loadError,
    reload,
    loggedIn,
    // ログインしたら、商品と記録を読み込む
    login() {
      setLoading(true);
      setLoggedIn(true);
      void reload().finally(() => setLoading(false));
    },
    logout() {
      setLoggedIn(false);
      setProducts([]);
      setMovements([]);
    },
    async addProduct(input) {
      const errors = validateProduct(input, products, null, true);
      if (Object.keys(errors).length) return { ok: false, errors };
      const r = await api<ApiProduct>('POST', '/api/products', { ...productBody(input), initial_stock: parseCount(input.stock) });
      if (!r.ok) return { ok: false, errors: toFieldErrors(r.error) };
      await reload();
      return { ok: true, id: r.data.id };
    },
    async updateProduct(id, input) {
      // 在庫数は編集では変えない（R3）
      const errors = validateProduct(input, products, id, false);
      if (Object.keys(errors).length) return { ok: false, errors };
      const r = await api<ApiProduct>('PATCH', `/api/products/${id}`, productBody(input));
      if (!r.ok) return { ok: false, errors: toFieldErrors(r.error) };
      await reload();
      return { ok: true, id };
    },
    // 削除はせず、販売終了にする（R5）
    async discontinueProduct(id) {
      const r = await api<ApiProduct>('PATCH', `/api/products/${id}/status`, { status: 'ended' });
      await reload();
      return r.ok ? null : r.error.message;
    },
    async resumeProduct(id) {
      const r = await api<ApiProduct>('PATCH', `/api/products/${id}/status`, { status: 'active' });
      await reload();
      return r.ok ? null : r.error.message;
    },
    // 発注済みの印を付ける／外す（R9）。販売終了の商品には付けられない（API が 409）
    async setOrdered(id, on) {
      const r = await api<ApiProduct>('PATCH', `/api/products/${id}/order`, { ordered: on });
      await reload();
      return r.ok ? null : r.error.message;
    },
    async recordMovement(productId, kind, quantityText, note, correctsId = null) {
      const product = products.find((p) => p.id === productId && p.active);
      if (!product) return { ok: false, errors: { productId: '商品を選んでください' } };
      const quantity = parseCount(quantityText);
      if (quantity === null || quantity < 1) return { ok: false, errors: { quantity: '数は 1 以上の整数で入れてください（R6）' } };
      if (kind === 'out' && quantity > product.stock) {
        return { ok: false, errors: { quantity: `在庫が足りません。今の在庫は ${product.stock} 個です（R1）` } };
      }
      const r = await api<{ movement: ApiMovement; product: ApiProduct }>('POST', '/api/stock-movements', {
        product_id: productId,
        kind,
        quantity,
        note: note.trim() || null,
        corrects_id: correctsId,
      });
      if (!r.ok) {
        // 訂正できない記録は、数の欄の下に出す（試作品と同じ）
        if (r.error.code === 'INVALID_CORRECTION') return { ok: false, errors: { quantity: 'この記録は訂正できません' } };
        if (r.error.code === 'PRODUCT_ENDED' || r.error.code === 'NOT_FOUND') return { ok: false, errors: { productId: r.error.message } };
        const errors = toFieldErrors(r.error);
        if (r.error.code === 'INSUFFICIENT_STOCK') errors.quantity = r.error.message;
        await reload(); // ほかの端末で在庫が変わっていたときのため
        return { ok: false, errors };
      }
      // 入荷すると発注済みの印が外れる（R9）。訂正の入荷では外れない
      const unmarked = product.orderedAt !== null && r.data.product.ordered_at === null;
      await reload();
      return { ok: true, id: productId, unmarked };
    },
    validateBulkOut(rows) {
      return checkBulk(rows, products);
    },
    // 全部か、1つも記録しない（S7）。最後の判定は API が 1 つのトランザクションで行う
    async recordBulkOut(rows, note) {
      const c = checkBulk(rows, products);
      if (!c.ok) return c;
      const r = await api<{ count: number }>('POST', '/api/stock-movements/bulk', {
        note: note.trim() || null,
        lines: c.lines.map((l) => ({ product_id: l.product.id, quantity: l.quantity })),
      });
      await reload();
      if (!r.ok) {
        const rowErrors: Record<number, string> = {};
        for (const [key, text] of Object.entries(r.error.fields ?? {})) {
          if (/^\d+$/.test(key)) rowErrors[Number(key)] = text;
        }
        return { ok: false, rowErrors, message: r.error.message };
      }
      return { ok: true, count: r.data.count };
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
    if (!row.quantityText.trim()) continue;
    const product = products.find((p) => p.id === row.productId && p.active);
    if (!product) continue;
    const quantity = parseCount(row.quantityText);
    if (quantity === null || quantity < 1) {
      rowErrors[row.productId] = '数は 1 以上の整数で入れてください（R6）';
      continue;
    }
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
