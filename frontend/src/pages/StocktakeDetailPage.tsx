// S11 棚卸しの記録（詳細。2026-12-03）。その回のズレのあった商品（帳簿 → 数えた数・ズレ・金額・原因のメモ）
import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { api, type ApiStocktake } from '../api/client';
import { signedCount as signed, signedYen } from '../signed';
import AiAdvice from '../components/AiAdvice';

export default function StocktakeDetailPage() {
  const { id } = useParams();
  const [st, setSt] = useState<ApiStocktake | null>(null);
  const [error, setError] = useState('');

  // AI に聞いたあとにも読み直す（2026-12-04）
  async function load() {
    const r = await api<ApiStocktake>('GET', `/api/stocktakes/${id}`);
    if (r.ok) setSt(r.data);
    else setError(r.error.message);
  }

  useEffect(() => {
    let alive = true;
    void api<ApiStocktake>('GET', `/api/stocktakes/${id}`).then((r) => {
      if (!alive) return;
      if (r.ok) setSt(r.data);
      else setError(r.error.message);
    });
    return () => {
      alive = false;
    };
  }, [id]);

  return (
    <section className="narrow">
      <h1>棚卸しの記録</h1>
      <p className="hint"><Link to="/stocktakes">棚卸しの記録の一覧へ</Link></p>
      {error && <p className="error-summary" role="alert">{error}</p>}
      {!st && !error && <p className="lead" role="status">読み込んでいます…</p>}
      {st && (
        <>
          <p className="lead">{st.business_date}・数えた商品 {st.counted_count} 件・ズレ {st.diff_count} 件</p>
          {st.note && <p className="stocktake-note">メモ：{st.note}</p>}
          <p className="summary-line">
            ロスの合計：<strong>{signedYen(st.loss_total)}</strong>
            {st.missing_cost_count > 0 && <span className="muted">（仕入れ価格がない商品 {st.missing_cost_count} 件は入っていません）</span>}
          </p>
          {(st.lines ?? []).length === 0 ? (
            <p className="lead">ズレはありませんでした</p>
          ) : (
            <ul className="confirm-list">
              {(st.lines ?? []).map((l) => (
                <li key={l.product_id} className="stocktake-line">
                  <span className="name">{l.product_name}</span>
                  <span className="after">{l.book_stock} → {l.counted}</span>
                  <span className={`qty ${l.diff < 0 ? 'minus' : 'plus'}`}>{signed(l.diff)} 個</span>
                  <span className="value">{l.diff_value === null ? '―' : signedYen(l.diff_value)}</span>
                  {l.note && <span className="note">{l.note}</span>}
                </li>
              ))}
            </ul>
          )}
          <AiAdvice stocktake={st} onAsked={load} />
        </>
      )}
    </section>
  );
}
