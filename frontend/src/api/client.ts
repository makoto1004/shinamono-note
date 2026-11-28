// Go の API を呼ぶところ。開発中は Vite の中継（vite.config.ts の proxy）で /api を 127.0.0.1:8080 に渡す
// 返事は「成功（data）」か「失敗（error）」のどちらかにそろえて返す（例外は投げない）

export type ApiError = {
  code: string;
  message: string;
  fields?: Record<string, string>;
  current_stock?: number;
};

export type ApiResult<T> = { ok: true; data: T } | { ok: false; status: number; error: ApiError };

export async function api<T>(method: string, path: string, body?: unknown): Promise<ApiResult<T>> {
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    return {
      ok: false,
      status: 0,
      error: { code: 'NETWORK', message: 'サーバーにつながりません。API サーバー（go run .）が動いているか確かめてください' },
    };
  }
  let json: unknown = null;
  try {
    json = await res.json();
  } catch {
    // 返事が JSON でない（サーバーが止まっていて中継がエラーを返したときなど）
  }
  if (res.ok) return { ok: true, data: json as T };
  const error = (json as { error?: ApiError } | null)?.error;
  return {
    ok: false,
    status: res.status,
    error: error ?? { code: 'UNKNOWN', message: `サーバーでエラーが起きました（${res.status}）。少し待ってからもう一度ためしてください` },
  };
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
  status: 'active' | 'ended';
  ordered_at: string | null;
  order_canceled_at: string | null;
};

export type ApiMovement = {
  id: number;
  product_id: number;
  kind: 'initial' | 'in' | 'out';
  quantity: number;
  stock_after: number;
  note: string | null;
  product_status: 'active' | 'ended';
  corrects_id: number | null;
  replaces_id: number | null;
  is_corrected: boolean;
  occurred_at: string;
  created_at: string;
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