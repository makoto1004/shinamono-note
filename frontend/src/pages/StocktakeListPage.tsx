// S11 棚卸しの記録（一覧。2026-12-03）。回ごとに、日付・数えた商品の数・ズレのあった商品の数・ロスの合計
import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { api, type ApiStocktake } from '../api/client';
import { EmptyState } from '../components/Illust';
import { signedYen } from '../signed';

export default function StocktakeListPage() {
  const [items, setItems] = useState<ApiStocktake[] | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let alive = true;
    void api<{ items: ApiStocktake[] }>('GET', '/api/stocktakes').then((r) => {
      if (!alive) return;
      if (r.ok) setItems(r.data.items);
      else setError(r.error.message);
    });
    return () => {
      alive = false;
    };
  }, []);

  return (
    <section className="narrow">
      <h1>棚卸しの記録</h1>
      <p className="hint"><Link to="/stocktake">棚卸しをする</Link></p>
      {error && <p className="error-summary" role="alert">{error}</p>}
      {!items && !error && <p className="lead" role="status">読み込んでいます…</p>}
      {items && items.length === 0 && <EmptyState>まだ棚卸しの記録がありません。</EmptyState>}
      {items && items.length > 0 && (
        <ul className="stocktake-items">
          {items.map((s) => (
            <li key={s.id} className="stocktake-item">
              <Link to={`/stocktakes/${s.id}`}>
                <span className="when">{s.business_date}</span>
                <span>数えた商品 {s.counted_count} 件・ズレ {s.diff_count} 件</span>
                <span className="value">ロス {signedYen(s.loss_total)}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
