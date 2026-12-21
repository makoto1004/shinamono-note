// 商品一覧（F1・F8）。未発注・入荷待ちが目に入るようにする（R4・R9）
import { useEffect, useState, type MouseEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { isOutOfStock, orderState, stockValue, useStore, yen, type OrderState, type Product } from '../store';
import { EmptyState } from '../components/Illust';
import CsvExportButton from '../components/CsvExportButton';
import ProductIcon from '../components/ProductIcon';
import { jstToday } from '../jst';

// 在庫の棒（画面設計 5-2）：上限は「発注点 × 3」（在庫がそれより多ければ在庫の数）。縦の線が発注点の位置
// 色：未発注＝赤、入荷待ち＝灰色、そのほか＝緑。読み上げでは数字の文で伝え、棒そのものは読ませない
function StockBar({ stock, reorderPoint, state }: { stock: number; reorderPoint: number; state: OrderState }) {
  const max = Math.max(reorderPoint * 3, stock, 1);
  const fill = Math.min(100, (stock / max) * 100);
  const mark = Math.min(100, (reorderPoint / max) * 100);
  return (
    <div className="stock-bar-wrap">
      <span className="sr-only">在庫 {stock} 個、発注点 {reorderPoint} 個</span>
      <div className={`stock-bar bar-${state}`} aria-hidden="true">
        <span className="stock-bar-fill" style={{ width: `${fill}%` }} />
        <span className="stock-bar-mark" style={{ left: `${mark}%` }} />
      </div>
    </div>
  );
}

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
  // 発注済みにした・取り消したときの知らせ（商品が一覧の別の場所へ移るので、何が起きたかを伝える。#39）
  const [notice, setNotice] = useState('');
  useEffect(() => {
    if (!notice) return;
    const timer = window.setTimeout(() => setNotice(''), 6000);
    return () => window.clearTimeout(timer);
  }, [notice]);

  const active = products.filter((p) => p.active);
  const unordered = active.filter((p) => orderState(p) === 'unordered').length;
  const waiting = active.filter((p) => orderState(p) === 'waiting').length;
  const total = active.reduce((sum, p) => sum + (stockValue(p) ?? 0), 0);
  const noPrice = active.filter((p) => p.costPrice === null).length;
  const outOfStock = active.filter(isOutOfStock).length;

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
  // 発注済みにする・発注を取り消す。できなかったら理由を出す
  async function changeOrdered(p: Product, on: boolean) {
    const err = await setOrdered(p.id, on);
    if (err) {
      window.alert(err);
      return;
    }
    setNotice(on ? `「${p.name}」を発注済みにしました。「入荷待ち」に入っています` : `「${p.name}」の発注を取り消しました。「未発注」に戻りました`);
  }
  // 発注を取り消す（R9。2026-11-28 に「印を外す」から名前を変えた）
  function cancelOrder(p: Product) {
    if (window.confirm(`「${p.name}」の発注を取り消しますか？\n入荷待ちから外れ、未発注に戻ります。`)) void changeOrdered(p, false);
  }

  return (
    <section>
      {notice && <p className="toast" role="status">{notice}</p>}
      <div className="page-head">
        <h1>商品一覧</h1>
        <Link to="/products/new" className="button primary">商品を登録</Link>
      </div>

      <div className="tabs" role="group" aria-label="絞り込み">
        {tabs.map((t) => (
          <button
            key={t.key}
            type="button"
            aria-pressed={tab === t.key}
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
        {outOfStock > 0 && <span className="empty-stock-count">在庫なし {outOfStock} 件</span>}
      </p>
      <p className="note-line">在庫は最後に出荷を記録した時点の数です。</p>
      {/* 未発注があれば、発注書の画面へ（2026-12-13） */}
      {unordered > 0 && (
        <p className="order-sheet-link"><Link to="/orders" className="button small">未発注 {unordered} 件の発注書を作る</Link></p>
      )}

      <div className="filters">
        <input type="search" placeholder="商品名・商品コードで探す" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="商品を探す" />
        <label className="check">
          <input type="checkbox" checked={showEnded} onChange={(e) => setShowEnded(e.target.checked)} />
          販売終了も表示
        </label>
      </div>

      {rows.length === 0 ? (
        <EmptyState>
          {products.length === 0 ? 'まだ商品がありません。［商品を登録］から最初の商品を入れてみましょう。' : `当てはまる商品がありません。${q ? '検索の言葉を変えてみてください。' : ''}`}
        </EmptyState>
      ) : (
        <ul className="product-list">
          {rows.map((p) => {
            const value = stockValue(p);
            const state = orderState(p);
            return (
              <li
                key={p.id}
                className={`product state-${state} ${p.active ? '' : 'ended'} ${p.active && isOutOfStock(p) ? 'empty' : ''}`}
                onClick={() => openEdit(p)}
              >
                <ProductIcon icon={p.icon} name={p.name} size={48} />
                <div className="product-main">
                  <div className="product-title">
                    <span className="code">{p.code}</span>
                    <Link to={`/products/${p.id}/edit`} className="name" onClick={stop}>{p.name}</Link>
                    {/* 在庫 0 は「在庫なし」（残り少ないとは言葉と色で分ける。講師の指摘 3 回目 ⑥） */}
                    {p.active && isOutOfStock(p) && <span className="badge empty-stock">在庫なし</span>}
                    {state === 'unordered' && !isOutOfStock(p) && <span className="badge low">残り少ない</span>}
                    {state === 'waiting' && <span className="badge waiting">入荷待ち</span>}
                    {!p.active && <span className="badge ended">販売終了</span>}
                  </div>
                  <div className="product-meta">
                    {p.supplier || '仕入れ先：未入力'}
                    {' ／ '}
                    {value === null ? '金額：未入力' : yen(value)}
                  </div>
                  <StockBar stock={p.stock} reorderPoint={p.reorderPoint} state={state} />
                  {state === 'waiting' && p.orderedAt && (
                    <div className="order-mark">
                      発注済み {shortDate(p.orderedAt)}{p.orderedQty !== null && `・${p.orderedQty} 個`}
                      <button type="button" className="link-button small" onClick={(e) => { stop(e); cancelOrder(p); }}>発注を取り消す</button>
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
                    <button type="button" className="button small ghost" onClick={() => void changeOrdered(p, true)}>発注済みにする</button>
                  )}
                </div>
                <span className="chevron" aria-hidden="true">›</span>
              </li>
            );
          })}
        </ul>
      )}

      {/* 販売終了も含めた全部の商品を書き出す（絞り込みは関係ない） */}
      <div className="export-bar">
        <CsvExportButton label="在庫を CSV で書き出す" path="/api/exports/products.csv" fallbackName={`在庫_${jstToday()}.csv`} />
      </div>
    </section>
  );
}
