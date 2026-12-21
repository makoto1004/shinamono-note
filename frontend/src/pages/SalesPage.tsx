// S9 売上・粗利（F9・R11。2026-11-28 追加、講師の指摘 6）
// 月ごとに、出荷（販売）の数と売れた時の売値・仕入れ価格から、商品ごとと合計の売上・原価・粗利を出す（API が計算する）
// 2026-12-07（講師の指摘 3 回目 ①②③）：値段は記録した時のもの。破損は数えない
import { useEffect, useState } from 'react';
import { api, type ApiSalesReport } from '../api/client';
import { notInTotalReason } from '../salesReport';
import { EmptyState } from '../components/Illust';
import CsvExportButton from '../components/CsvExportButton';
import { thisMonth, monthLabel } from '../jst';
import { yen } from '../store';

const pad = (n: number) => String(n).padStart(2, '0');

// '2026-11' に月を足す
function addMonth(month: string, delta: number): string {
  const [y, m] = month.split('-').map(Number);
  const d = new Date(y, m - 1 + delta, 1);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}`;
}

const money = (n: number | null) => (n === null ? '―' : yen(n));

export default function SalesPage() {
  const [month, setMonth] = useState(thisMonth());
  const [report, setReport] = useState<ApiSalesReport | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let alive = true;
    setReport(null);
    setError('');
    void api<ApiSalesReport>('GET', `/api/reports/sales?month=${month}`).then((r) => {
      if (!alive) return;
      if (r.ok) setReport(r.data);
      else setError(r.error.message);
    });
    return () => {
      alive = false;
    };
  }, [month]);

  const [y, m] = month.split('-').map(Number);
  const isThisMonth = month === thisMonth();
  const rate = report && report.total.sales > 0 ? Math.round((report.total.gross_profit / report.total.sales) * 100) : null;

  return (
    <section>
      <h1>売上・粗利</h1>
      <div className="month-nav">
        <button type="button" className="button small ghost" onClick={() => setMonth(addMonth(month, -1))} aria-label="前の月">◀</button>
        <span className="month-label" aria-live="polite">{y}年{m}月</span>
        {/* 未来の月には進めない */}
        <button type="button" className="button small ghost" onClick={() => setMonth(addMonth(month, 1))} disabled={isThisMonth} aria-label="次の月">▶</button>
      </div>

      {error && <p className="error-summary" role="alert">{error}</p>}
      {!report && !error && <p className="lead" role="status">読み込んでいます…</p>}

      {report && (
        <>
          <dl className="sales-total">
            <div><dt>売上</dt><dd>{yen(report.total.sales)}</dd></div>
            <div><dt>原価</dt><dd>{yen(report.total.cost)}</dd></div>
            <div><dt>粗利</dt><dd>{yen(report.total.gross_profit)}{rate !== null && <small>（{rate}%）</small>}</dd></div>
          </dl>

          {report.items.length === 0 ? (
            <EmptyState>この月の出荷はまだありません。</EmptyState>
          ) : (
            <table className="sales-table">
              <thead>
                <tr><th scope="col">商品</th><th scope="col">販売数</th><th scope="col">売上</th><th scope="col">原価</th><th scope="col">粗利</th></tr>
              </thead>
              <tbody>
                {report.items.map((it) => (
                  <tr key={it.product_id}>
                    <th scope="row"><span className="name">{it.product_name}</span><span className="code">{it.product_code}</span>{notInTotalReason(it) && <span className="not-in-total">{notInTotalReason(it)}</span>}</th>
                    <td data-label="販売数">{it.quantity}</td>
                    <td data-label="売上">{money(it.sales)}</td>
                    <td data-label="原価">{money(it.cost)}</td>
                    <td data-label="粗利">{money(it.gross_profit)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}

          <p className="hint">
            ※ 売れた時の値段で計算します（あとで売値を変えても、前の数字は変わりません）。破損は売上に入れません。値段は税込みの売値です。上の合計は、売値と仕入れ価格の両方がある商品だけで出しています。
            {report.missing_sale_price_count > 0 && ` 売れた時に売値が入っていなかった記録を含む商品が ${report.missing_sale_price_count} 件あります（合計に入っていません。あとから売値を入れても、前の記録の数字は変わりません）。`}
            {report.missing_cost_price_count > 0 && ` 仕入れ価格が未入力の商品が ${report.missing_cost_price_count} 件あります（合計に入っていません）。`}
          </p>
        </>
      )}

      <div className="export-bar">
        <CsvExportButton label="この月を CSV で書き出す" path={`/api/exports/sales.csv?month=${month}`} fallbackName={`売上_${monthLabel(month)}.csv`} />
      </div>
    </section>
  );
}
