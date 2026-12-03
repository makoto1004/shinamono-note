// 在庫の履歴（F5）。新しい順に、日付ごとにまとめて表示する。
// 間違えた記録は［訂正］から S8 記録の訂正を開く（R7。2026-11-28 変更）
// 最初は新しい MOVEMENT_LIMIT 件。それより前は［もっと見る］で読み足す（2026-12-02）
import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { canCorrect, KIND_LABEL, MOVEMENT_LIMIT, useStore, type Movement } from '../store';
import { EmptyState } from '../components/Illust';
import CsvExportButton from '../components/CsvExportButton';
import { monthLabel, thisMonth } from '../jst';
import { signedCount } from '../signed';

const WEEK = ['日', '月', '火', '水', '木', '金', '土'];

// '2026-11-19' → '11月19日（木）'
function dayLabel(d: string): string {
  const [y, m, day] = d.split('-').map(Number);
  const w = WEEK[new Date(y, m - 1, day).getDay()];
  return `${m}月${day}日（${w}）`;
}

export default function HistoryPage() {
  const { products, movements, hasMoreMovements, loadMoreMovements } = useStore();
  const [params, setParams] = useSearchParams();
  const [loadingMore, setLoadingMore] = useState(false);
  const [moreError, setMoreError] = useState('');
  // 書き出す月（初めは日本時間の今月）
  const [exportMonth, setExportMonth] = useState(thisMonth());

  async function onMore() {
    setLoadingMore(true);
    setMoreError('');
    const err = await loadMoreMovements();
    setLoadingMore(false);
    if (err) setMoreError(err);
  }
  const productId = params.get('product') ?? '';

  const rows = movements
    .filter((m) => !productId || m.productId === Number(productId))
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt) || b.id - a.id);

  // 日付ごとにまとめる（並びは新しい日から）
  const days: { date: string; items: Movement[] }[] = [];
  for (const m of rows) {
    const date = m.createdAt.slice(0, 10);
    const last = days[days.length - 1];
    if (last && last.date === date) last.items.push(m);
    else days.push({ date, items: [m] });
  }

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

      {days.length === 0 && !hasMoreMovements ? (
        <EmptyState>まだ記録がありません。入荷や出荷を記録すると、ここに並びます。</EmptyState>
      ) : (
        days.map((day) => {
          // 合計は入荷と出荷だけ（登録時の在庫は入れない）
          const inSum = day.items.filter((m) => m.kind === 'in').reduce((s, m) => s + m.quantity, 0);
          const outSum = day.items.filter((m) => m.kind === 'out').reduce((s, m) => s + m.quantity, 0);
          return (
            <section key={day.date} className="day">
              <h2 className="day-head">
                {dayLabel(day.date)}
                <span className="day-sum">
                  {inSum > 0 && <span className="sum-in">入荷 ＋{inSum}</span>}
                  {outSum > 0 && <span className="sum-out">出荷 −{outSum}</span>}
                  {day.items.some((m) => m.correctsId !== null || m.replacesId !== null) && <span className="sum-note">（訂正を含む）</span>}
                  {/* 棚卸しは日の合計に入れない（2026-12-03） */}
                  {day.items.some((m) => m.kind === 'count') && <span className="sum-note">（棚卸しを含む）</span>}
                </span>
              </h2>
              <ul className="history">
                {day.items.map((m) => (
                  <li key={m.id} className={`history-item ${m.kind}`}>
                    <span className="when">{m.createdAt.slice(11)}</span>
                    <span className={`badge kind-${m.kind}`}>{KIND_LABEL[m.kind]}</span>
                    <span className="what">{nameOf(m.productId)}</span>
                    {m.kind === 'count' ? (
                      // 棚卸し：帳簿 → 数えた数（ズレ）
                      <span className="qty">{m.countBook ?? '?'} → {m.stockAfter}（{m.countDiff !== null ? signedCount(m.countDiff) : ''}）</span>
                    ) : (
                      <>
                        <span className="qty">{m.kind === 'out' ? '−' : '＋'}{m.quantity} 個</span>
                        <span className="after">→ 在庫 {m.stockAfter} 個</span>
                      </>
                    )}
                    {m.correctsId !== null && <span className="badge fix">訂正の取り消し</span>}
                    {m.replacesId !== null && <span className="badge fix">訂正後</span>}
                    {m.isCorrected && <span className="badge fixed">訂正済み</span>}
                    {canCorrect(m) && (
                      <Link to={`/history/${m.id}/correct`} className="button small ghost fix-button">訂正</Link>
                    )}
                    {m.note && <span className="note">{m.note}</span>}
                  </li>
                ))}
              </ul>
            </section>
          );
        })
      )}

      {hasMoreMovements && (
        <div className="history-more">
          {/* 一番下の日は、前の記録を読み足すと合計が増えることがある */}
          <p className="hint">ここより前の記録もあります。一番下の日の合計は、読み足すと変わることがあります。</p>
          <button type="button" className="button ghost" onClick={onMore} disabled={loadingMore}>
            {loadingMore ? '読み込み中…' : `もっと見る（前の ${MOVEMENT_LIMIT} 件）`}
          </button>
          {moreError && <p className="error" role="alert">{moreError}</p>}
        </div>
      )}

      {/* 画面に読み込んだ分ではなく、その月の記録を全部書き出す（商品の絞り込みは関係ない） */}
      <div className="export-bar">
        <input type="month" aria-label="書き出す月" value={exportMonth} max={thisMonth()} onChange={(e) => setExportMonth(e.target.value)} />
        <CsvExportButton
          label="この月を CSV で書き出す"
          path={`/api/exports/movements.csv?month=${exportMonth}`}
          fallbackName={`入出荷_${monthLabel(exportMonth)}.csv`}
          disabled={!exportMonth}
        />
      </div>
    </section>
  );
}
