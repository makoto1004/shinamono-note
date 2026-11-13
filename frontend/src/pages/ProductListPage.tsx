// 商品一覧（F1）。残り少ない商品が目に入るようにする（R4）
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { isLow, stockValue, useStore, yen } from '../mock/store';

export default function ProductListPage() {
  const { products } = useStore();
  const [query, setQuery] = useState('');
  const [lowOnly, setLowOnly] = useState(false);
  const [showEnded, setShowEnded] = useState(false);

  const active = products.filter((p) => p.active);
  const lowCount = active.filter(isLow).length;
  const total = active.reduce((sum, p) => sum + (stockValue(p) ?? 0), 0);
  const noPrice = active.filter((p) => p.costPrice === null).length;

  const q = query.trim().toLowerCase();
  const rows = products
    .filter((p) => showEnded || p.active)
    .filter((p) => !lowOnly || (p.active && isLow(p)))
    .filter((p) => !q || p.name.toLowerCase().includes(q) || p.code.toLowerCase().includes(q))
    // 残り少ない商品を上に
    .sort((a, b) => Number(b.active && isLow(b)) - Number(a.active && isLow(a)) || a.code.localeCompare(b.code));

  return (
    <section>
      <div className="page-head">
        <h1>商品一覧</h1>
        <Link to="/products/new" className="button primary">商品を登録</Link>
      </div>

      <div className="summary">
        <button type="button" className={`summary-item alert ${lowOnly ? 'on' : ''}`} onClick={() => setLowOnly(!lowOnly)} aria-pressed={lowOnly}>
          <span className="summary-label">残り少ない</span>
          <span className="summary-value">{lowCount}件</span>
          <span className="summary-note">{lowOnly ? '押すと全部の表示に戻る' : '押すとこれだけ表示'}</span>
        </button>
        <div className="summary-item">
          <span className="summary-label">販売中の商品</span>
          <span className="summary-value">{active.length}件</span>
        </div>
        <div className="summary-item">
          <span className="summary-label">在庫の金額（仕入れ価格）</span>
          <span className="summary-value">{yen(total)}</span>
          {noPrice > 0 && <span className="summary-note">仕入れ価格が未入力の {noPrice} 件は含みません</span>}
        </div>
      </div>

      <div className="filters">
        <input type="search" placeholder="商品名・商品コードで探す" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="商品を探す" />
        <label className="check">
          <input type="checkbox" checked={showEnded} onChange={(e) => setShowEnded(e.target.checked)} />
          販売終了も表示
        </label>
      </div>

      {rows.length === 0 ? (
        <p className="empty">当てはまる商品がありません。{q && '検索の言葉を変えてみてください。'}</p>
      ) : (
        <ul className="product-list">
          {rows.map((p) => {
            const value = stockValue(p);
            const low = p.active && isLow(p);
            return (
              <li key={p.id} className={`product ${low ? 'low' : ''} ${p.active ? '' : 'ended'}`}>
                <div className="product-main">
                  <div className="product-title">
                    <span className="code">{p.code}</span>
                    <span className="name">{p.name}</span>
                    {low && <span className="badge low">残り少ない</span>}
                    {!p.active && <span className="badge ended">販売終了</span>}
                  </div>
                  <div className="product-meta">
                    {p.supplier ? `仕入れ先：${p.supplier}` : '仕入れ先：未入力'}
                    {' ／ '}
                    {value === null ? '在庫の金額：未入力' : `在庫の金額：${yen(value)}`}
                  </div>
                </div>
                <div className="product-stock">
                  <span className="stock-number">{p.stock}</span>
                  <span className="stock-unit">個</span>
                  <span className="reorder">発注点 {p.reorderPoint}</span>
                </div>
                <div className="product-actions">
                  {p.active && <Link to={`/moves/new?product=${p.id}`} className="button small">入出荷</Link>}
                  <Link to={`/products/${p.id}/edit`} className="button small ghost">編集</Link>
                  <Link to={`/history?product=${p.id}`} className="button small ghost">履歴</Link>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
