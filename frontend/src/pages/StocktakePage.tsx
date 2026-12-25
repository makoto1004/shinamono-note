// S10 棚卸し（2026-12-03。設計書 docs/superpowers/specs/2026-12-03-stocktake-design.md）
// 月末に販売中の商品を全部数え、数えた数を入れる → 確かめる → 確定。ズレのある商品だけ在庫を数えた数にする。
// 数えている途中の数はサーバーに保存しないので、入れた数があるまま離れるときは確認を出す
// ログインの期限切れで［ログインし直す］を押しても消えないよう、このタブの中に控えて、戻ったら元に戻す（2026-12-24。stocktakeDraft.ts）
import { useEffect, useRef, useState } from 'react';
import { Link, useBlocker, useNavigate } from 'react-router-dom';
import { LIMITS, parseCount, useStore, type Product } from '../store';
import { isLeavingForLogin } from '../auth/auth.ts';
import { clearDraft, loadDraft, saveDraft, type StocktakeDraft } from '../stocktakeDraft';
import { jstDaysAgo, jstToday } from '../jst';
import { signedCount as signed, signedYen } from '../signed';
import { matchesQuery } from '../productSearch';
import { useSubmitting } from '../useSubmitting';

const LEAVE_MESSAGE = '入れた数は保存されていません。離れますか？';
const CHANGED_MESSAGE = '在庫が変わりました。もう一度数えてください';

type Line = { product: Product; book: number; counted: number; diff: number; value: number | null };

export default function StocktakePage() {
  const { products, recordStocktake, reload } = useStore();
  const navigate = useNavigate();
  const active = products.filter((p) => p.active).sort((a, b) => a.code.localeCompare(b.code));

  const today = jstToday();
  // 控えた数があれば、開いたときに 1 回だけ元に戻す
  const [restored] = useState<StocktakeDraft | null>(() => loadDraft(sessionStorage, new Set(active.map((p) => p.id))));
  const [date, setDate] = useState(restored?.date ?? today);
  const [query, setQuery] = useState('');
  // 商品の番号 → 入れた数（文字のまま）
  const [counts, setCounts] = useState<Record<number, string>>(restored?.counts ?? {});
  // 商品の番号 → 数を入れたときの帳簿の数（最終点検の指摘 I-1）。読み直しで帳簿が変わっても、数えたときの値でズレを出す
  const [bookAt, setBookAt] = useState<Record<number, number>>(restored?.bookAt ?? {});
  // 商品の番号 → 原因のメモ
  const [notes, setNotes] = useState<Record<number, string>>(restored?.notes ?? {});
  // 棚卸し全体のメモ（DB の stocktakes.note。2026-12-07 に画面に出した。講師の指摘 3 回目 ⑦）
  const [stocktakeNote, setStocktakeNote] = useState(restored?.stocktakeNote ?? '');
  const [rowErrors, setRowErrors] = useState<Record<number, string>>({});
  const [message, setMessage] = useState('');
  // 元に戻したことのお知らせ（エラーの赤とは分ける）
  const [restoredNote] = useState(() => {
    if (!restored) return '';
    const n = Object.values(restored.counts).filter((v) => v.trim() !== '').length;
    return `前に入れた ${n} 件の数を元に戻しました。帳簿の数が変わった商品は、確定のときにお知らせします`;
  });
  const [confirming, setConfirming] = useState(false);
  // 二度押しで二重に確定しない（#46 で共通のフックにした）
  const { busy, run } = useSubmitting();
  // 確定できたあとの移動では、確認を出さない
  const done = useRef(false);

  const entered = active.filter((p) => (counts[p.id] ?? '').trim() !== '');
  const bookOf = (p: Product) => bookAt[p.id] ?? p.stock;

  // 開いたときに帳簿を読み直す（ほかの端末の記録を入れてから数え始める。最終点検の指摘 I-2）
  useEffect(() => {
    void reload();
  }, [reload]);
  const dirty = entered.length > 0;

  // メニューなどで離れるとき（done は移るときだけ読む。描くときには読まない）
  const blocker = useBlocker(({ currentLocation, nextLocation }) => dirty && !done.current && currentLocation.pathname !== nextLocation.pathname);
  useEffect(() => {
    if (blocker.state !== 'blocked') return;
    if (window.confirm(LEAVE_MESSAGE)) {
      // 自分で離れると決めたので、控えも消す（次に開いたときに戻さない）
      clearDraft(sessionStorage);
      blocker.proceed();
    } else blocker.reset();
  }, [blocker]);
  // 入れるたびに控える（確定できたあとは控えない）
  // 商品が 1 件も読めていないとき（ログインし直したあとの読み込みが 401 など）は控えに触らない。
  // 数が空に見えるだけなので、ここで控えると前に入れた数を消してしまう（2026-12-25）
  const hasProducts = active.length > 0;
  useEffect(() => {
    if (done.current || !hasProducts) return;
    saveDraft(sessionStorage, { date, counts, bookAt, notes, stocktakeNote });
  }, [date, counts, bookAt, notes, stocktakeNote, hasProducts]);
  // 再読み込み・タブを閉じるとき（［ログインし直す］で移るときは、控えてあるので確認を出さない）
  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      if (!isLeavingForLogin()) e.preventDefault();
    };
    window.addEventListener('beforeunload', onBeforeUnload);
    return () => window.removeEventListener('beforeunload', onBeforeUnload);
  }, [dirty]);

  // 入れた数を読む（数でない行はエラー）
  function readLines(): { lines: Line[]; errors: Record<number, string> } {
    const lines: Line[] = [];
    const errors: Record<number, string> = {};
    for (const p of entered) {
      const n = parseCount(counts[p.id]);
      if (n === null || n > LIMITS.count) {
        errors[p.id] = '数は 0 以上の整数で入れてください';
        continue;
      }
      const book = bookOf(p);
      const diff = n - book;
      lines.push({ product: p, book, counted: n, diff, value: p.costPrice === null ? null : diff * p.costPrice });
    }
    return { lines, errors };
  }

  function check() {
    setMessage('');
    if (entered.length === 0) {
      setMessage('数えた数を入れてください');
      return;
    }
    const { errors } = readLines();
    setRowErrors(errors);
    if (Object.keys(errors).length > 0) {
      setMessage('数を直してください');
      return;
    }
    setConfirming(true);
  }

  async function save() {
    const { lines } = readLines();
    setMessage('');
    const result = await run(() => recordStocktake({
      businessDate: date,
      note: stocktakeNote,
      items: lines.map((l) => ({ productId: l.product.id, bookStock: l.book, counted: l.counted, note: notes[l.product.id] ?? '' })),
    }));
    if (result.skipped) return;
    const r = result.value;
    if (r.ok) {
      done.current = true;
      clearDraft(sessionStorage);
      navigate(`/stocktakes/${r.id}`, { state: { message: '棚卸しを記録しました' } });
      return;
    }
    if (r.changed) {
      // 在庫が変わった商品は、数え直してもらう（帳簿の数は読み直して新しくなっている）
      const errors: Record<number, string> = {};
      const next = { ...counts };
      const nextBook = { ...bookAt };
      for (const id of Object.keys(r.changed).map(Number)) {
        errors[id] = CHANGED_MESSAGE;
        delete next[id];
        delete nextBook[id];
      }
      setCounts(next);
      setBookAt(nextBook);
      setRowErrors(errors);
      setConfirming(false);
      setMessage(r.message);
      return;
    }
    if (r.ended) {
      // 販売終了になった商品は、読み直しで一覧から消える。入れた数と控えも外し、ほかの数は残す
      const next = { ...counts };
      const nextBook = { ...bookAt };
      for (const id of r.ended) {
        delete next[id];
        delete nextBook[id];
      }
      setCounts(next);
      setBookAt(nextBook);
      setConfirming(false);
      setMessage('販売終了になった商品を一覧から外しました。もう一度確かめてください');
      return;
    }
    setMessage(r.message);
  }

  if (confirming) {
    const { lines } = readLines();
    const diffs = lines.filter((l) => l.diff !== 0);
    const loss = diffs.reduce((s, l) => s + (l.value ?? 0), 0);
    const noCost = diffs.filter((l) => l.value === null).length;
    const notCounted = active.length - lines.length;
    return (
      <section className="narrow">
        <h1>棚卸しの内容を確かめる</h1>
        {message && <p className="error-summary" role="alert">{message}</p>}
        <p className="lead">棚卸しの日：{date}</p>
        {diffs.length === 0 ? (
          <p className="lead">ズレはありませんでした</p>
        ) : (
          <>
            <h2>ズレのある商品（{diffs.length} 件）</h2>
            <ul className="confirm-list stocktake-confirm">
              {diffs.map((l) => (
                <li key={l.product.id}>
                  <span className="name">{l.product.name}</span>
                  <span className="after">{l.book} → {l.counted}</span>
                  <span className={`qty ${l.diff < 0 ? 'minus' : 'plus'}`}>{signed(l.diff)} 個</span>
                  <span className="value">{l.value === null ? '―' : signedYen(l.value)}</span>
                  <input
                    type="text"
                    maxLength={LIMITS.stocktakeNote}
                    placeholder="原因のメモ（任意）"
                    aria-label={`${l.product.name} の原因のメモ`}
                    value={notes[l.product.id] ?? ''}
                    onChange={(e) => setNotes({ ...notes, [l.product.id]: e.target.value })}
                  />
                </li>
              ))}
            </ul>
            <p className="summary-line">
              ロスの合計：<strong>{signedYen(loss)}</strong>
              {noCost > 0 && <span className="muted">（仕入れ価格がない商品 {noCost} 件は入っていません）</span>}
            </p>
          </>
        )}
        <p className="hint">数えた商品 {lines.length} 件・ズレなし {lines.length - diffs.length} 件・数えていない商品 {notCounted} 件</p>
        {notCounted > 0 && <p className="note-line">数えていない商品が {notCounted} 件あります（在庫は変えません）</p>}
        <div className="field">
          <label htmlFor="stocktake-note">メモ<span className="opt">任意</span></label>
          <input id="stocktake-note" value={stocktakeNote} maxLength={LIMITS.note} onChange={(e) => setStocktakeNote(e.target.value)} placeholder="例：月末の棚卸し・2 人で数えた" />
        </div>
        <div className="form-actions stack">
          <button type="button" className="button primary wide" onClick={() => void save()} disabled={busy}>
            {busy ? '記録しています…' : '棚卸しを確定する'}
          </button>
          <button type="button" className="button ghost wide" onClick={() => setConfirming(false)} disabled={busy}>戻って直す</button>
        </div>
      </section>
    );
  }

  const q = query.trim().toLowerCase();
  const shown = q ? active.filter((p) => matchesQuery(p, q)) : active;

  return (
    <section className="narrow">
      {/* 倉庫の棚の絵（ポップな水彩。2026-12-03 運営者が OK） */}
      <img className="stocktake-illust" src="/illust/stocktake.webp" alt="" width={320} height={175} />
      <h1>棚卸し</h1>
      <p className="lead">棚を回りながら、数えた数を入れてください。空のままの商品は「数えていない」として、在庫を変えません。</p>
      {restoredNote && <p className="hint" role="status">{restoredNote}</p>}
      {message && <p className="error-summary" role="alert">{message}</p>}
      <div className="bulk-head">
        <div className="field">
          <label htmlFor="stocktake-date">日付</label>
          <input id="stocktake-date" type="date" value={date} min={jstDaysAgo(31)} max={today} onChange={(e) => setDate(e.target.value)} />
        </div>
      </div>
      <input type="search" className="bulk-search" placeholder="商品名・商品コードで探す" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="商品を探す" />
      <p className="stocktake-progress" aria-live="polite">入れた数 {entered.length} / {active.length}</p>
      <ul className="stocktake-list">
        <li className="stocktake-head" aria-hidden="true"><span>商品</span><span>帳簿</span><span>数えた数</span></li>
        {shown.map((p) => {
          const text = counts[p.id] ?? '';
          const n = text.trim() === '' ? null : parseCount(text);
          const book = bookOf(p);
          return (
            <li key={p.id} className="stocktake-row" data-product-id={p.id}>
              <span className="stocktake-name">{p.name}</span>
              <span className="stocktake-book">{book}</span>
              <span className="stocktake-input">
                <input
                  type="text"
                  inputMode="numeric"
                  aria-label={`${p.name} の数えた数`}
                  value={text}
                  onChange={(e) => {
                    const v = e.target.value;
                    setCounts({ ...counts, [p.id]: v });
                    // 数を入れ始めたときの帳簿を控える。消したら控えも消す
                    if (v.trim() === '') {
                      const rest = { ...bookAt };
                      delete rest[p.id];
                      setBookAt(rest);
                    } else if (bookAt[p.id] === undefined) {
                      setBookAt({ ...bookAt, [p.id]: p.stock });
                    }
                    if (rowErrors[p.id]) {
                      const rest = { ...rowErrors };
                      delete rest[p.id];
                      setRowErrors(rest);
                    }
                  }}
                />
                <span className="stocktake-diff">{n !== null ? signed(n - book) : ''}</span>
              </span>
              {rowErrors[p.id] && <p className="error" role="alert">{rowErrors[p.id]}</p>}
            </li>
          );
        })}
        {shown.length === 0 && <li className="hint">当てはまる商品がありません</li>}
      </ul>
      <div className="form-actions stack">
        <button type="button" className="button primary wide" onClick={check}>確かめる</button>
      </div>
      <p className="hint"><Link to="/stocktakes">これまでの棚卸しの記録を見る</Link></p>
    </section>
  );
}
