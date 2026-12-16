// Go の API を呼ぶところ。開発中は Vite の中継（vite.config.ts の proxy）で /api を 127.0.0.1:8080 に渡す
// 返事は「成功（data）」か「失敗（error）」のどちらかにそろえて返す（例外は投げない）

import { getAccessToken } from '../auth/auth.ts';

export type ApiError = {
  code: string;
  message: string;
  fields?: Record<string, string>;
  current_stock?: number;
};

export type ApiResult<T> = { ok: true; data: T } | { ok: false; status: number; error: ApiError };

export async function api<T>(method: string, path: string, body?: unknown): Promise<ApiResult<T>> {
  let res: Response;
  const headers: Record<string, string> = {};
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const token = getAccessToken();
  if (token) headers['Authorization'] = `Bearer ${token}`;
  try {
    res = await fetch(path, {
      method,
      headers: Object.keys(headers).length === 0 ? undefined : headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    return { ok: false, status: 0, error: NETWORK_ERROR };

  }
  let json: unknown = null;
  try {
    json = await res.json();
  } catch {
    // 返事が JSON でない（サーバーが止まっていて中継がエラーを返したときなど）
  }
  if (res.ok) return { ok: true, data: json as T };
  return failure(res.status, json);
}

const NETWORK_ERROR: ApiError = { code: 'NETWORK', message: 'サーバーにつながりません。通信を確かめて、もう一度押してください' };

// 失敗の返事をそろえる（api と download で同じ）
function failure(status: number, json: unknown): { ok: false; status: number; error: ApiError } {
  // 通行証の期限切れなど。ここでは移らず、呼んだ側がログインへ案内する
  if (status === 401) {
    return {
      ok: false,
      status: 401,
      error: { code: 'UNAUTHORIZED', message: 'ログインの期限が切れました。もう一度ログインしてください' },
    };
  }
  const error = (json as { error?: ApiError } | null)?.error;
  return {
    ok: false,
    status,
    error: error ?? { code: 'UNKNOWN', message: `サーバーでエラーが起きました（${status}）。少し待ってからもう一度ためしてください` },
  };
}

// Content-Disposition の filename*=UTF-8''… を読む。読めなければ null
export function filenameFromDisposition(header: string | null): string | null {
  const m = header?.match(/filename\*=UTF-8''([^;]+)/i);
  if (!m) return null;
  try {
    return decodeURIComponent(m[1].trim());
  } catch {
    return null;
  }
}

// ファイル（CSV など）を受け取る。通行証を付けるので、ふつうのリンクにはしない（2026-12-02 追加）
export async function download(path: string): Promise<ApiResult<{ blob: Blob; filename: string | null }>> {
  const token = getAccessToken();
  let res: Response;
  try {
    res = await fetch(path, { headers: token ? { Authorization: `Bearer ${token}` } : undefined });
  } catch {
    return { ok: false, status: 0, error: NETWORK_ERROR };
  }
  if (res.ok) {
    try {
      return { ok: true, data: { blob: await res.blob(), filename: filenameFromDisposition(res.headers.get('Content-Disposition')) } };
    } catch {
      return { ok: false, status: 0, error: NETWORK_ERROR };
    }
  }
  let json: unknown = null;
  try {
    json = await res.json();
  } catch {
    // 返事が JSON でない
  }
  return failure(res.status, json);
}

// API の形（openapi.yaml の Product・StockMovement）
export type ApiProduct = {
  id: number;
  code: string;
  name: string;
  stock: number;
  reorder_point: number;
  supplier: string | null;
  cost_price: number | null;
  sale_price: number | null;
  // 商品の絵（2026-12-05 追加）。null は絵なし
  icon: string | null;
  status: 'active' | 'ended';
  ordered_at: string | null;
  order_canceled_at: string | null;
  // いつもの発注数・たのんだ数（2026-12-13 追加。発注書）
  usual_order_qty: number | null;
  ordered_qty: number | null;
};

export type ApiMovement = {
  id: number;
  product_id: number;
  kind: 'initial' | 'in' | 'out' | 'damage' | 'count';
  quantity: number;
  stock_after: number;
  note: string | null;
  product_status: 'active' | 'ended';
  corrects_id: number | null;
  replaces_id: number | null;
  is_corrected: boolean;
  occurred_at: string;
  created_at: string;
  // 実際に入出荷した日（営業日。'2026-12-07'）。なければ null
  business_date?: string | null;
  // 記録した時の 1 個あたりの売値・仕入れ価格（出荷・破損とその訂正だけ。2026-12-07）
  sale_price?: number | null;
  cost_price?: number | null;
  // 棚卸しの記録なら、数えたときの帳簿の数とズレ（2026-12-03）。ほかは null
  count_book?: number | null;
  count_diff?: number | null;
};

// 棚卸しの回（GET/POST /api/stocktakes。2026-12-03）
export type ApiStocktake = {
  id: number;
  business_date: string;
  counted_count: number;
  diff_count: number;
  loss_total: number;
  missing_cost_count: number;
  note: string | null;
  created_at: string;
  lines?: {
    product_id: number;
    product_code: string;
    product_name: string;
    book_stock: number;
    counted: number;
    diff: number;
    cost_price: number | null;
    diff_value: number | null;
    note: string | null;
    movement_id: number;
  }[];
  // 詳細だけ：AI の答え（2026-12-04）
  advices?: ApiAdvice[];
  previous_advices?: { product_id: number; stocktake_id: number; business_date: string; created_at: string; titles: string[] }[];
  advice_remaining?: { stocktake: number; month: number };
};

// 棚卸しのズレの原因の AI の答え（POST /api/stocktakes/{id}/advice）
export type ApiAdvice = {
  id: number;
  model: string;
  created_at: string;
  summary: string;
  omitted_count: number;
  items: {
    product_id: number;
    product_code: string;
    product_name: string;
    causes: { title: string; reason: string; check: string; repeated: boolean }[];
  }[];
};

// 売上・粗利（GET /api/reports/sales）
export type ApiSalesReport = {
  month: string;
  items: {
    product_id: number;
    product_code: string;
    product_name: string;
    quantity: number;
    sales: number | null;
    cost: number | null;
    gross_profit: number | null;
  }[];
  total: { sales: number; cost: number; gross_profit: number };
  missing_sale_price_count: number;
  missing_cost_price_count: number;
};