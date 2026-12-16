// 棚卸しのズレの原因を AI に聞く（S11 の詳細の下。2026-12-04・F11・F12）
// AI の答えは、ただの文字として出す（HTML として入れない）
import { useState } from 'react';
import type { ApiAdvice, ApiStocktake } from '../api/client';
import { useStore } from '../store';

const pad = (n: number) => String(n).padStart(2, '0');

// '2026-12-01T06:20:00Z' → '12/1 15:20'（この端末の時刻）
function shortDateTime(iso: string): string {
  const d = new Date(iso);
  return `${d.getMonth() + 1}/${d.getDate()} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

// '2026-11-30' → '11/30'
function shortDate(date: string): string {
  const [, m, d] = date.split('-').map(Number);
  return `${m}/${d}`;
}

function AdviceBody({ advice }: { advice: ApiAdvice }) {
  return (
    <div className="ai-advice-body">
      <p className="ai-advice-head">AI の考え（{shortDateTime(advice.created_at)} に聞いた・候補です。決めるのはお店の人です）</p>
      {advice.summary && <p className="ai-advice-summary">{advice.summary}</p>}
      {advice.omitted_count > 0 && (
        <p className="hint">AI に渡したのはズレの大きい 20 商品です（ほか {advice.omitted_count} 商品は渡していません）</p>
      )}
      <ul className="ai-advice-items">
        {advice.items.map((it) => (
          <li key={it.product_id} className="ai-advice-item">
            <span className="name">{it.product_name}</span>
            <ul className="ai-causes">
              {it.causes.map((c, i) => (
                <li key={i} className="ai-cause">
                  <strong>{c.title}</strong>
                  {c.repeated && <span className="ai-repeated">（先月も同じ候補）</span>}
                  {c.reason && <span>：{c.reason}</span>}
                  {c.check && <span className="ai-check">→ {c.check}</span>}
                </li>
              ))}
            </ul>
          </li>
        ))}
      </ul>
    </div>
  );
}

export default function AiAdvice({ stocktake, onAsked }: { stocktake: ApiStocktake; onAsked: () => Promise<void> }) {
  const { askAdvice } = useStore();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [showOld, setShowOld] = useState(false);

  if (stocktake.diff_count === 0) return null;
  const advices = stocktake.advices ?? [];
  const remaining = stocktake.advice_remaining ?? { stocktake: 0, month: 0 };
  const canAsk = remaining.stocktake > 0 && remaining.month > 0;
  const [latest, ...older] = advices;
  const previous = stocktake.previous_advices ?? [];
  const nameOf = (id: number) => stocktake.lines?.find((l) => l.product_id === id)?.product_name ?? '';

  async function ask() {
    setBusy(true);
    setError('');
    const err = await askAdvice(stocktake.id);
    if (err) setError(err);
    else await onAsked();
    setBusy(false);
  }

  return (
    <section className="ai-advice" aria-label="AI の考え">
      <div className="ai-advice-ask">
        <button type="button" className="button primary" onClick={() => void ask()} disabled={busy || !canAsk}>
          {busy ? 'AI が考えています…（30 秒ほど）' : 'ズレの原因を AI に聞く'}
        </button>
        <span className="hint">（この回あと {remaining.stocktake} 回・今月あと {remaining.month} 回）</span>
        <p className="hint">※ 商品名・数・メモを AI（Anthropic の Claude）に送ります</p>
        {error && <p className="error" role="alert">{error}</p>}
      </div>

      {latest && <AdviceBody advice={latest} />}
      {older.length > 0 && (
        <>
          <button type="button" className="button small ghost" onClick={() => setShowOld(!showOld)} aria-expanded={showOld}>
            前の答えを見る（{older.length}）
          </button>
          {showOld && older.map((a) => <AdviceBody key={a.id} advice={a} />)}
        </>
      )}

      {previous.length > 0 && (
        <div className="ai-previous">
          {previous.map((p) => (
            <p key={p.product_id} className="hint">
              {nameOf(p.product_id)}：先月の AI の考え（{shortDate(p.business_date)}）{p.titles.join('・')}
            </p>
          ))}
        </div>
      )}
    </section>
  );
}
