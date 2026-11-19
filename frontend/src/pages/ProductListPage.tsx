// 商品一覧（F1・F8）。未発注・入荷待ちが目に入るようにする（R4・R9）
import { useState, type MouseEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { orderState, stockValue, useStore, yen, type OrderState, type Product } from '../mock/store';

type Tab = 'all' | 'unordered' | 'waiting';

const STATE_ORDER: Record<OrderState, number> = { unordered: 0, waiting: 1, none: 2 };

// '2026-11-18' → '11/18'
function shortDate(d: string): string {
  const [, m, day] = d.split('-');
  return `${Number(m)}/${Number(day)}`;
}

export default function ProductListPage() {
  const { products, setOrdered } = useStore();
  const navigate = useNavigate();
  const [query, setQuery] = useState('');
  const [tab, setTab] = useState<Tab>('all');
  const [showEnded, setShowEnded] = useState(false);

  const active = products.filter((p) => p.active);
  const unordered = active.filter((p) => orderState(p) === 'unordered').length;
  const waiting = active.filter((p) => orderState(p) === 'waiting').length;
  const total = active.reduce((sum, p) => sum + (stockValue(p) ?? 0), 0);
  const noPrice = active.filter((p) => p.costPrice === null).length;

  const q = query.trim().toLowerCase();
  const rows = products
    .filter((p) => showEnded || p.active)
    .filter((p) => tab === 'all' || orderState(p) === tab)
    .filter((p) => !q || p.name.toLowerCase().includes(q) || p.code.toLowerCase().includes(q))
    // 未発注 → 入荷待ち → そのほか。それぞれの中は商品コード順
    .sort((a, b) => STATE_ORDER[orderState(a)] - STATE_ORDER[orderState(b)] || a.code.localeCompare(b.code));

  const tabs: { key: Tab; label: string; count: number }[] = [
    { key: 'all', label: 'すべて', count: active.length },
    { key: 'unordered', label: '未発注', count: unordered },
    { key: 'waiting', label: '入荷待ち', count: waiting },
  ];

  // カードのボタン以外を押したら編集画面へ
  function openEdit(p: Product) {
    navigate(`/products/${p.id}/edit`);
  }
  function stop(e: MouseEvent) {
    e.stopPropagation();
  }
  function unmark(p: Product) {
    if (window.confirm(`「${p.name}」の発注済みの印を外しますか？`)) setOrdered(p.id, false);
  }

  return (
    <section>
      <div className="page-head">
        <h1>商品一覧</h1>
        <Link to="/products/new" className="button primary">商品を登録</Link>
      </div>

      <div className="tabs" role="tablist" aria-label="絞り込み">
        {tabs.map((t) => (
          <button
            key={t.key}
            type="button"
            role="tab"
            aria-selected={tab === t.key}
            className={`tab tab-${t.key} ${tab === t.key ? 'on' : ''}`}
            onClick={() => setTab(t.key)}
          >
            {t.label}<span className="tab-count">{t.count}</span>
          </button>
        ))}
      </div>
      <p className="summary-line">
        在庫の金額（仕入れ価格）：<strong>{yen(total)}</strong>
        {noPrice > 0 && <span className="muted">（未入力 {noPrice} 件を除く）</span>}
      </p>
      <p className="note-line">在庫は最後に出荷を記録した時点の数です。</p>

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
            const state = orderState(p);
            return (
              <li
                key={p.id}
                className={`product state-${state} ${p.active ? '' : 'ended'}`}
                onClick={() => openEdit(p)}
              >
                <div className="product-main">
                  <div className="product-title">
                    <span className="code">{p.code}</span>
                    <Link to={`/products/${p.id}/edit`} className="name" onClick={stop}>{p.name}</Link>
                    {state === 'unordered' && <span className="badge low">残り少ない</span>}
                    {state === 'waiting' && <span className="badge waiting">入荷待ち</span>}
                    {!p.active && <span className="badge ended">販売終了</span>}
                  </div>
                  <div className="product-meta">
                    {p.supplier || '仕入れ先：未入力'}
                    {' ／ '}
                    {value === null ? '金額：未入力' : yen(value)}
                  </div>
                  {state === 'waiting' && p.orderedAt && (
                    <div className="order-mark">
                      発注済み {shortDate(p.orderedAt)}
                      <button type="button" className="link-button small" onClick={(e) => { stop(e); unmark(p); }}>印を外す</button>
                    </div>
                  )}
                </div>
                <div className="product-stock">
                  <span className="stock-number">{p.stock}</span>
                  <span className="stock-unit">個</span>
                  <span className="reorder">発注点 {p.reorderPoint}</span>
                </div>
                <div className="product-actions" onClick={stop}>
                  {p.active && <Link to={`/moves/new?product=${p.id}`} className="button small">入出荷</Link>}
                  {state === 'unordered' && (
                    <button type="button" className="button small ghost" onClick={() => setOrdered(p.id, true)}>発注済みにする</button>
                  )}
                </div>
                <span className="chevron" aria-hidden="true">›</span>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
