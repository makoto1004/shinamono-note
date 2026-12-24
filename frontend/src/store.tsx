// データ置き場。商品と在庫の記録は Go の API（PostgreSQL）から読み、書き込みも API で行う。
// 書き込んだあとは一覧を読み直して、画面とデータベースがずれないようにする。
// 業務ルール（R1〜R10）の最終の判定は API が行う。画面でも先に確かめて、すぐに理由を出す。
// ログインは、本番は AWS Cognito（VITE_AUTH_MODE=cognito）、開発用は押すだけ（dev）
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react';
import { api, download, type ApiStocktake, type ApiError, type ApiResult, type ApiMovement, type ApiProduct } from './api/client';
import { authConfigFromEnv, buildLogoutUrl, clearToken, rememberReturnPath, startLogin } from './auth/auth.ts';
import { clearDraft } from './stocktakeDraft';
import { clearBulkDraft } from './bulkMoveDraft';
import { iconForInput } from './productIcons';
import { isLow } from './stockLevel';
import { checkProductLimits, parseCount } from './productLimits';

// ログインの設定。import.meta.env はここだけで読み、auth.ts には引数で渡す
export const authConfig = authConfigFromEnv(import.meta.env, globalThis.location.origin);

export type Product = {
  id: number;
  code: string;
  name: string;
  stock: number;
  reorderPoint: number;
  supplier: string;
  costPrice: number | null;
  // 売値（税込）。2026-11-28 追加
  salePrice: number | null;
  // 商品の絵（2026-12-05 追加）。null は絵なし。値の一覧は productIcons.ts
  icon: string | null;
  active: boolean;
  // 発注済みの印（R9）。'2026-11-18' の形（この端末の日付）。印がなければ null
  orderedAt: string | null;
  // 発注を取り消した日（R9。2026-11-28 追加）。'2026-11-28' の形
  orderCanceledAt: string | null;
  // いつもの発注数（発注書の数の欄に最初から入る）・たのんだ数（入荷待ちに出す）。2026-12-13 追加
  usualOrderQty: number | null;
  orderedQty: number | null;
};

export type MovementKind = 'initial' | 'in' | 'out' | 'damage' | 'count';
// 入出荷の画面で選べる種類：入荷・出荷（販売）・破損（2026-12-07 に破損を追加）
export type MoveKind = 'in' | 'out' | 'damage';
// 在庫が減る種類か（出荷・破損）
// 種類のボタンの並び（入出荷とまとめて入出荷でそろえる。#36）
export const MOVE_KIND_ORDER: readonly MoveKind[] = ['in', 'out', 'damage'];
// 種類は最初は選ばれていない（慣れで押して反対の記録をしないように。#36）。選ばずに進んだときの文
export const KIND_REQUIRED_MESSAGE = '入荷・出荷（販売）・破損のどれかを選んでください';
export function isOutgoing(kind: MoveKind): boolean {
  return kind === 'out' || kind === 'damage';
}

export type Movement = {
  id: number;
  productId: number;
  kind: MovementKind;
  quantity: number;
  stockAfter: number;
  note: string;
  // '2026-11-12T17:10' の形（この端末の日時）
  createdAt: string;
  // 起きた時刻（'2026-11-12T17:10'）。履歴はこの順に並べる（API と同じ。2026-12-07）
  occurredAt: string;
  // 実際に入出荷した日（'2026-12-07'）。なければ null（古い記録）
  businessDate: string | null;
  // 取り消しの記録なら、取り消したもとの記録の id（R7。履歴に「訂正の取り消し」）
  correctsId: number | null;
  // 訂正後の記録なら、もとの記録の id（2026-11-28。履歴に「訂正後」）
  replacesId: number | null;
  // 取り消された記録か（履歴に「訂正済み」）
  isCorrected: boolean;
  // 商品が今も販売中か
  productActive: boolean;
  // 棚卸しの記録なら、数えたときの帳簿の数とズレ（2026-12-03）。ほかは null
  countBook: number | null;
  countDiff: number | null;
};

// 棚卸し（S10）の確定に送る内容
export type StocktakeInput = {
  businessDate: string;
  note: string;
  items: { productId: number; bookStock: number; counted: number; note: string }[];
};
// changed は、数えている間に在庫が変わった商品（商品の番号 → 今の在庫）
// ended は、数えている間に販売終了になった（か見つからない）商品の番号（最終点検の指摘 I-3）
export type StocktakeResult = { ok: true; id: number } | { ok: false; message: string; changed?: Record<number, number>; ended?: number[] };

export type ProductInput = {
  code: string;
  name: string;
  stock: string;
  reorderPoint: string;
  supplier: string;
  costPrice: string;
  salePrice: string;
  // 商品の絵。'' は絵なし
  icon: string;
  // いつもの発注数。'' は未登録（2026-12-13）
  usualOrderQty: string;
};

// form は、項目に結びつかないエラー（サーバーにつながらないなど）
export type FieldErrors = Partial<Record<keyof ProductInput | 'quantity' | 'productId' | 'kind' | 'note' | 'businessDate' | 'form', string>>;

// 訂正（S8）の入力
export type CorrectInput = { cancelOnly: boolean; productId: number; kind: MoveKind; quantityText: string; note: string };
type CorrectResult = { ok: true } | { ok: false; errors: FieldErrors };

type Result = { ok: true; id: number } | { ok: false; errors: FieldErrors };
// 入出荷の結果。入荷で発注済みの印を外したら unmarked が true（R9）
// productId は記録した商品の番号（記録の番号ではない）。お知らせの［履歴を見る］で使う
type MoveResult = { ok: true; productId: number; unmarked: boolean } | { ok: false; errors: FieldErrors };

export type OrderState = 'unordered' | 'waiting' | 'none';

// まとめて出荷（S7）の1行
export type BulkRow = { productId: number; quantityText: string };
export type BulkLine = { product: Product; quantity: number; after: number };
export type BulkCheck =
  | { ok: true; lines: BulkLine[] }
  | { ok: false; rowErrors: Record<number, string>; message?: string };
// conflictIds は、ほかの人がもう発注済みにしたなどで発注済みにできなかった商品の番号
export type OrderResult = { ok: true; count: number } | { ok: false; message: string; conflictIds?: number[] };
type BulkResult = { ok: true; count: number } | { ok: false; rowErrors: Record<number, string>; message?: string };

// 履歴は新しいものから 100 件を読む（API の 1 回の上限）
export const MOVEMENT_LIMIT = 100;

// 数の読み取りと入力の上限（productLimits.ts）
export { LIMITS, parseCount } from './productLimits';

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
    salePrice: p.sale_price,
    icon: p.icon,
    active: p.status === 'active',
    orderedAt: p.ordered_at ? localDateTime(p.ordered_at).slice(0, 10) : null,
    orderCanceledAt: p.order_canceled_at ? localDateTime(p.order_canceled_at).slice(0, 10) : null,
    usualOrderQty: p.usual_order_qty,
    orderedQty: p.ordered_qty,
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
    occurredAt: localDateTime(m.occurred_at),
    businessDate: m.business_date ?? null,
    correctsId: m.corrects_id,
    replacesId: m.replaces_id,
    isCorrected: m.is_corrected,
    productActive: m.product_status === 'active',
    countBook: m.count_book ?? null,
    countDiff: m.count_diff ?? null,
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
  sale_price: 'salePrice',
  usual_order_qty: 'usualOrderQty',
  icon: 'icon',
  quantity: 'quantity',
  product_id: 'productId',
  kind: 'kind',
  note: 'note',
  business_date: 'businessDate',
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
  else if (products.some((p) => p.code === code && p.id !== selfId)) errors.code = 'この商品コードはすでに使われています';
  if (checkStock && parseCount(input.stock) === null) errors.stock = '在庫数は 0 以上の整数で入れてください';
  if (parseCount(input.reorderPoint) === null) errors.reorderPoint = '発注点は 0 以上の整数で入れてください';
  if (input.costPrice.trim() && parseCount(input.costPrice) === null) errors.costPrice = '仕入れ価格は 0 以上の整数（円）で入れてください';
  if (input.salePrice.trim() && parseCount(input.salePrice) === null) errors.salePrice = '売値は 0 以上の整数（円）で入れてください';
  const usualQty = parseCount(input.usualOrderQty);
  if (input.usualOrderQty.trim() && (usualQty === null || usualQty < 1)) errors.usualOrderQty = 'いつもの発注数は 1 以上の整数で入れてください';
  // 上限（DB・API と同じ）。ほかのエラーがある欄はそちらを先に出す
  return { ...checkProductLimits(input, checkStock), ...errors };
}

// 商品の入力 → API に送る形（空の仕入れ先・仕入れ価格・売値は null）
function productBody(input: ProductInput) {
  return {
    code: input.code.trim(),
    name: input.name.trim(),
    reorder_point: parseCount(input.reorderPoint),
    supplier: input.supplier.trim() || null,
    cost_price: input.costPrice.trim() ? parseCount(input.costPrice) : null,
    sale_price: input.salePrice.trim() ? parseCount(input.salePrice) : null,
    icon: input.icon || null,
    usual_order_qty: input.usualOrderQty.trim() ? parseCount(input.usualOrderQty) : null,
  };
}

type StoreValue = {
  products: Product[];
  movements: Movement[];
  // 読み込んだ記録より前がまだあるか（履歴の［もっと見る］を出すか。2026-12-02）
  hasMoreMovements: boolean;
  // 前の MOVEMENT_LIMIT 件を読み足す。失敗したら理由の文を返す（成功は null）
  loadMoreMovements: () => Promise<string | null>;
  // CSV を書き出して保存させる（2026-12-02）。fallbackName はサーバーの名前が読めないときの名前。失敗したら理由の文を返す
  exportCsv: (path: string, fallbackName: string) => Promise<string | null>;
  // 最初の読み込み中か・読み込みのエラー
  loading: boolean;
  loadError: string;
  // 読み込みのエラーが「ログインの期限切れ（401）」か
  sessionExpired: boolean;
  reload: () => Promise<void>;
  loggedIn: boolean;
  // 開発用のログイン（押すだけ）か
  devMode: boolean;
  // dev なら今までどおり入る。cognito なら Cognito のログイン画面へ移る
  login: () => void;
  // Cognito から戻ったあと（callback 成功後）に呼ぶ。ログイン済みにして、読み込む
  signedIn: () => void;
  logout: () => void;
  addProduct: (input: ProductInput) => Promise<Result>;
  updateProduct: (id: number, input: ProductInput) => Promise<Result>;
  // 失敗したら理由の文を返す（成功は null）
  discontinueProduct: (id: number) => Promise<string | null>;
  resumeProduct: (id: number) => Promise<string | null>;
  setOrdered: (id: number, on: boolean) => Promise<string | null>;
  // 発注書から、選んだ商品をまとめて発注済みにする（たのんだ数も残す。2026-12-13）。終わったら読み直す
  orderProducts: (items: { id: number; qty: number }[]) => Promise<OrderResult>;
  // お店の名前（発注書の署名に使う）。読めなければ null
  shopName: string | null;
  // date は実際に入出荷した日（'2026-12-07'。2026-12-07 追加）
  recordMovement: (productId: number, kind: MoveKind, quantityText: string, note: string, date: string) => Promise<MoveResult>;
  // 記録の訂正（S8・R7）。取り消し＋訂正後を API が 1 つのトランザクションで足す
  correctMovement: (originalId: number, input: CorrectInput) => Promise<CorrectResult>;
  // まとめて入出荷（S7。2026-12-07 に入荷・破損も）。1 回は 1 つの種類
  validateBulk: (kind: MoveKind, rows: BulkRow[]) => BulkCheck;
  // date は営業日（'2026-11-28'）。売上・粗利の月をこの日で決める（2026-11-29）
  recordBulk: (kind: MoveKind, rows: BulkRow[], note: string, date: string) => Promise<BulkResult>;
  // 棚卸しを確定する（S10。2026-12-03）。終わったら読み直す
  recordStocktake: (input: StocktakeInput) => Promise<StocktakeResult>;
  // 棚卸しのズレの原因を AI に聞く（2026-12-04）。失敗したら理由の文を返す（成功は null）
  askAdvice: (stocktakeId: number) => Promise<string | null>;
};

// 訂正できる記録か（R7、2026-11-28 変更）：入荷・出荷・破損の記録で、取り消しの記録ではなく、まだ取り消されていないもの。
// 最初の在庫（initial）と棚卸し（count）の記録は訂正できない。
// 販売終了の商品の記録も、取り消しはできるので訂正できる
export function canCorrect(m: Movement): boolean {
  return m.kind !== 'initial' && m.kind !== 'count' && m.correctsId === null && !m.isCorrected;
}

const StoreContext = createContext<StoreValue | null>(null);

export function StoreProvider({ children }: { children: ReactNode }) {
  const [products, setProducts] = useState<Product[]>([]);
  const [movements, setMovements] = useState<Movement[]>([]);
  // 次に読み足すときの before_id（API の next_before_id。null ならもう前はない）
  const [nextBeforeId, setNextBeforeId] = useState<number | null>(null);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [loggedIn, setLoggedIn] = useState(false);
  const [sessionExpired, setSessionExpired] = useState(false);
  const [shopName, setShopName] = useState<string | null>(null);

  const reload = useCallback(async () => {
    const [p, m] = await Promise.all([
      api<{ items: ApiProduct[] }>('GET', '/api/products?include_ended=true'),
      api<{ items: ApiMovement[]; next_before_id: number | null }>('GET', `/api/stock-movements?limit=${MOVEMENT_LIMIT}`),
    ]);
    if (!p.ok || !m.ok) {
      const error = !p.ok ? p.error : !m.ok ? m.error : null;
      setLoadError(error?.message ?? '読み込めませんでした');
      setSessionExpired(error?.code === 'UNAUTHORIZED');
      return;
    }
    setLoadError('');
    setSessionExpired(false);
    setProducts(p.data.items.map(toProduct));
    // 読み込み直すと、読み足した古い記録はいったん外れて、新しい MOVEMENT_LIMIT 件からになる
    setMovements(m.data.items.map(toMovement));
    setNextBeforeId(m.data.next_before_id ?? null);
    // お店の名前は発注書の署名だけに使う。読めなくてもほかの画面は使えるので、エラーにしない
    const s = await api<{ name: string }>('GET', '/api/shop');
    setShopName(s.ok ? s.data.name : null);
  }, []);

  // 書き込みが 401（ログインの期限切れ）だったら、Layout のお知らせに［ログインし直す］を出す。
  // 画面は移らず、フォームの入力もそのまま残る
  function noteUnauthorized(r: ApiResult<unknown>) {
    if (!r.ok && r.error.code === 'UNAUTHORIZED') {
      setLoadError(r.error.message);
      setSessionExpired(true);
    }
  }

  // ログインしたら、商品と記録を読み込む
  function signedIn() {
    setLoading(true);
    setLoggedIn(true);
    void reload().finally(() => setLoading(false));
  }

  const value: StoreValue = {
    products,
    movements,
    hasMoreMovements: nextBeforeId !== null,
    async loadMoreMovements() {
      if (nextBeforeId === null) return null;
      const r = await api<{ items: ApiMovement[]; next_before_id: number | null }>(
        'GET', `/api/stock-movements?limit=${MOVEMENT_LIMIT}&before_id=${nextBeforeId}`);
      noteUnauthorized(r);
      if (!r.ok) return r.error.message;
      // 同じ記録が 2 回入らないよう、id で重ねない
      setMovements((cur) => {
        const seen = new Set(cur.map((x) => x.id));
        return [...cur, ...r.data.items.map(toMovement).filter((x) => !seen.has(x.id))];
      });
      setNextBeforeId(r.data.next_before_id ?? null);
      return null;
    },
    async exportCsv(path, fallbackName) {
      const r = await download(path);
      noteUnauthorized(r);
      if (!r.ok) return r.error.message;
      // 一時的なリンクを押して保存させ、すぐ片付ける
      const url = URL.createObjectURL(r.data.blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = r.data.filename ?? fallbackName;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      return null;
    },
    loading,
    loadError,
    sessionExpired,
    reload,
    loggedIn,
    devMode: authConfig.mode === 'dev',
    login() {
      if (authConfig.mode === 'cognito') {
        // 期限切れで押したときは、ログインのあと同じ画面へ戻る（棚卸しの控えた数を元に戻すため。2026-12-24）
        if (loggedIn) rememberReturnPath(globalThis.location.pathname);
        void startLogin(authConfig);
      }
      else signedIn();
    },
    signedIn,
    logout() {
      clearToken();
      setLoggedIn(false);
      setSessionExpired(false);
      setLoadError('');
      setProducts([]);
      setMovements([]);
      setShopName(null);
      setNextBeforeId(null);
      // 棚卸しの控えた数・まとめて入出荷の控えたリストも消す（同じ端末をほかの人が使うときのため）
      clearDraft(sessionStorage);
      clearBulkDraft(sessionStorage);
      // cognito なら Cognito のセッションも終わらせる（戻り先は /）。dev は呼んだ側（Layout）が / へ移す
      if (authConfig.mode === 'cognito') globalThis.location.assign(buildLogoutUrl(authConfig));
    },
    async addProduct(input) {
      const errors = validateProduct(input, products, null, true);
      if (Object.keys(errors).length) return { ok: false, errors };
      const r = await api<ApiProduct>('POST', '/api/products', { ...productBody(input), initial_stock: parseCount(input.stock) });
      noteUnauthorized(r);
      if (!r.ok) return { ok: false, errors: toFieldErrors(r.error) };
      await reload();
      return { ok: true, id: r.data.id };
    },
    async updateProduct(id, input) {
      // 在庫数は編集では変えない（R3）
      const errors = validateProduct(input, products, id, false);
      if (Object.keys(errors).length) return { ok: false, errors };
      const r = await api<ApiProduct>('PATCH', `/api/products/${id}`, productBody(input));
      noteUnauthorized(r);
      if (!r.ok) return { ok: false, errors: toFieldErrors(r.error) };
      await reload();
      return { ok: true, id };
    },
    // 削除はせず、販売終了にする（R5）
    async discontinueProduct(id) {
      const r = await api<ApiProduct>('PATCH', `/api/products/${id}/status`, { status: 'ended' });
      noteUnauthorized(r);
      await reload();
      return r.ok ? null : r.error.message;
    },
    async resumeProduct(id) {
      const r = await api<ApiProduct>('PATCH', `/api/products/${id}/status`, { status: 'active' });
      noteUnauthorized(r);
      await reload();
      return r.ok ? null : r.error.message;
    },
    // 発注済みの印を付ける／外す（R9）。販売終了の商品には付けられない（API が 409）
    async setOrdered(id, on) {
      const r = await api<ApiProduct>('PATCH', `/api/products/${id}/order`, { ordered: on });
      noteUnauthorized(r);
      await reload();
      return r.ok ? null : r.error.message;
    },
    shopName,
    async orderProducts(items) {
      const r = await api<{ items: ApiProduct[] }>('POST', '/api/products/order', { items });
      noteUnauthorized(r);
      await reload();
      if (r.ok) return { ok: true, count: r.data.items.length };
      // 409 ORDER_CONFLICT は、発注済みにできなかった商品の番号が fields のキーに入る
      const ids = r.error.code === 'ORDER_CONFLICT' ? Object.keys(r.error.fields ?? {}).map(Number) : undefined;
      return { ok: false, message: r.error.message, conflictIds: ids };
    },
    async recordMovement(productId, kind, quantityText, note, date) {
      const product = products.find((p) => p.id === productId && p.active);
      if (!product) return { ok: false, errors: { productId: '商品を選んでください' } };
      const quantity = parseCount(quantityText);
      if (quantity === null || quantity < 1) return { ok: false, errors: { quantity: '数は 1 以上の整数で入れてください' } };
      if (isOutgoing(kind) && quantity > product.stock) {
        return { ok: false, errors: { quantity: `在庫が足りません。今の在庫は ${product.stock} 個です` } };
      }
      const r = await api<{ movement: ApiMovement; product: ApiProduct }>('POST', '/api/stock-movements', {
        product_id: productId,
        kind,
        quantity,
        note: note.trim() || null,
        business_date: date || null,
      });
      noteUnauthorized(r);
      if (!r.ok) {
        if (r.error.code === 'PRODUCT_ENDED' || r.error.code === 'NOT_FOUND') return { ok: false, errors: { productId: r.error.message } };
        const errors = toFieldErrors(r.error);
        if (r.error.code === 'INSUFFICIENT_STOCK') errors.quantity = r.error.message;
        await reload(); // ほかの端末で在庫が変わっていたときのため
        return { ok: false, errors };
      }
      // 入荷すると発注済みの印が外れる（R9）
      const unmarked = product.orderedAt !== null && r.data.product.ordered_at === null;
      await reload();
      return { ok: true, productId, unmarked };
    },
    async correctMovement(originalId, input) {
      let body: Record<string, unknown> = { cancel_only: true };
      if (!input.cancelOnly) {
        const quantity = parseCount(input.quantityText);
        if (quantity === null || quantity < 1) return { ok: false, errors: { quantity: '数は 1 以上の整数で入れてください' } };
        body = { cancel_only: false, product_id: input.productId, kind: input.kind, quantity };
      }
      body.note = input.note.trim() || null;
      const r = await api('POST', `/api/stock-movements/${originalId}/correct`, body);
      await reload(); // 失敗しても、ほかの端末で変わった在庫を見せるため
      noteUnauthorized(r);
      if (!r.ok) {
        const errors = toFieldErrors(r.error);
        // 理由の文（在庫が足りない・直す所がないなど）は、画面の上にそのまま出す
        if (['INSUFFICIENT_STOCK', 'NO_CHANGE', 'NOT_CORRECTABLE', 'PRODUCT_ENDED'].includes(r.error.code)) errors.form = r.error.message;
        return { ok: false, errors };
      }
      return { ok: true };
    },
    validateBulk(kind, rows) {
      return checkBulk(kind, rows, products);
    },
    // 全部か、1つも記録しない（S7）。最後の判定は API が 1 つのトランザクションで行う
    async recordBulk(kind, rows, note, date) {
      const c = checkBulk(kind, rows, products);
      if (!c.ok) return c;
      const r = await api<{ count: number }>('POST', '/api/stock-movements/bulk', {
        kind,
        note: note.trim() || null,
        business_date: date || null,
        lines: c.lines.map((l) => ({ product_id: l.product.id, quantity: l.quantity })),
      });
      await reload();
      noteUnauthorized(r);
      if (!r.ok) {
        const rowErrors: Record<number, string> = {};
        for (const [key, text] of Object.entries(r.error.fields ?? {})) {
          if (/^\d+$/.test(key)) rowErrors[Number(key)] = text;
        }
        return { ok: false, rowErrors, message: r.error.message };
      }
      return { ok: true, count: r.data.count };
    },
    async askAdvice(stocktakeId) {
      const r = await api<unknown>('POST', `/api/stocktakes/${stocktakeId}/advice`);
      noteUnauthorized(r);
      return r.ok ? null : r.error.message;
    },
    async recordStocktake(input) {
      const r = await api<ApiStocktake>('POST', '/api/stocktakes', {
        business_date: input.businessDate || null,
        note: input.note.trim() || null,
        items: input.items.map((i) => ({ product_id: i.productId, book_stock: i.bookStock, counted: i.counted, note: i.note.trim() || null })),
      });
      noteUnauthorized(r);
      // 成功・在庫が変わった（409）・販売終了になった（422）ときは、商品を読み直す
      if (r.ok || r.status === 409 || r.status === 422) await reload();
      if (r.ok) return { ok: true, id: r.data.id };
      if (r.error.code === 'STOCK_CHANGED') {
        const changed: Record<number, number> = {};
        for (const [key, v] of Object.entries(r.error.fields ?? {})) changed[Number(key)] = Number(v);
        return { ok: false, message: r.error.message, changed };
      }
      // 422 の items.<i>.product_id は、送った順番から商品の番号に戻す
      const ended: number[] = [];
      for (const key of Object.keys(r.error.fields ?? {})) {
        const m = /^items\.(\d+)\.product_id$/.exec(key);
        const item = m ? input.items[Number(m[1])] : undefined;
        if (item) ended.push(item.productId);
      }
      if (ended.length > 0) return { ok: false, message: r.error.message, ended };
      return { ok: false, message: r.error.message };
    },
  };

  return <StoreContext.Provider value={value}>{children}</StoreContext.Provider>;
}

export function useStore(): StoreValue {
  const v = useContext(StoreContext);
  if (!v) throw new Error('StoreProvider の外で使われています');
  return v;
}

// まとめて入出荷の入力チェック。rows はリストに追加した商品（2026-11-28 から。種類は 2026-12-07 から）
function checkBulk(kind: MoveKind, rows: BulkRow[], products: Product[]): BulkCheck {
  const rowErrors: Record<number, string> = {};
  const lines: BulkLine[] = [];
  for (const row of rows) {
    const product = products.find((p) => p.id === row.productId && p.active);
    if (!product) {
      rowErrors[row.productId] = 'この商品は記録できません（販売終了か、見つかりません）。削除してください';
      continue;
    }
    const quantity = parseCount(row.quantityText);
    if (quantity === null || quantity < 1) {
      rowErrors[row.productId] = '数は 1 以上の整数で入れてください';
      continue;
    }
    const after = isOutgoing(kind) ? product.stock - quantity : product.stock + quantity;
    if (after < 0) {
      rowErrors[row.productId] = `在庫が足りません。今の在庫は ${product.stock} 個です`;
      continue;
    }
    lines.push({ product, quantity, after });
  }
  if (Object.keys(rowErrors).length) return { ok: false, rowErrors };
  if (!lines.length) return { ok: false, rowErrors, message: '記録する商品を追加してください' };
  return { ok: true, lines };
}

// 発注の状態：未発注（残り少ない・印なし）／入荷待ち（印あり）／そのほか
export function orderState(p: Product): OrderState {
  if (!p.active) return 'none';
  if (p.orderedAt !== null) return 'waiting';
  return isLow(p) ? 'unordered' : 'none';
}

// 残り少ない・在庫なし（stockLevel.ts）
export { isLow, isOutOfStock } from './stockLevel';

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
    salePrice: p.salePrice === null ? '' : String(p.salePrice),
    icon: iconForInput(p.icon),
    usualOrderQty: p.usualOrderQty === null ? '' : String(p.usualOrderQty),
  };
}

export const KIND_LABEL: Record<MovementKind, string> = {
  initial: '登録',
  in: '入荷',
  out: '出荷',
  damage: '破損',
  count: '棚卸し',
};

// 入出荷の画面で選ぶときの呼び名（出荷は「販売」と分かるように）
export const MOVE_KIND_LABEL: Record<MoveKind, string> = {
  in: '入荷',
  out: '出荷（販売）',
  damage: '破損',
};
