// 在庫の履歴（F5）。新しい順に表示する
import { useSearchParams } from 'react-router-dom';
import { KIND_LABEL, useStore } from '../mock/store';

export default function HistoryPage() {
  const { products, movements } = useStore();
  const [params, setParams] = useSearchParams();
  const productId = params.get('product') ?? '';

  const rows = movements
    .filter((m) => !productId || m.productId === Number(productId))
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt) || b.id - a.id);

  const nameOf = (id: number) => products.find((p) => p.id === id)?.name ?? '（不明）';

  return (
    <section>
      <h1>在庫の履歴</h1>
      <div className="filters">
        <select
          aria-label="商品で絞り込む"
          value={productId}
          onChange={(e) => setParams(e.target.value ? { product: e.target.value } : {})}
        >
          <option value="">すべての商品</option>
          {products.map((p) => (
            <option key={p.id} value={p.id}>{p.code}　{p.name}{p.active ? '' : '（販売終了）'}</option>
          ))}
        </select>
      </div>

      {rows.length === 0 ? (
        <p className="empty">まだ記録がありません。</p>
      ) : (
        <ul className="history">
          {rows.map((m) => (
            <li key={m.id} className={`history-item ${m.kind}`}>
              <span className="when">{m.createdAt.replace('T', ' ')}</span>
              <span className={`badge kind-${m.kind}`}>{KIND_LABEL[m.kind]}</span>
              <span className="what">{nameOf(m.productId)}</span>
              <span className="qty">{m.kind === 'out' ? '−' : '＋'}{m.quantity} 個</span>
              <span className="after">→ 在庫 {m.stockAfter} 個</span>
              {m.note && <span className="note">{m.note}</span>}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
