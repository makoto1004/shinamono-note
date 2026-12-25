// S7 まとめて入出荷（F4・R10）。商品を探して「記録するリスト」に追加し、確かめてから一度に記録する
// 全部か、1つも記録しない（1行でもエラーなら記録しない）
// 2026-11-28（講師の指摘 4）：全部の商品を並べるのをやめ、探して追加した商品だけにした。確定の前に行を削除できる
// 2026-12-07（講師の指摘 3 回目）：出荷だけでなく、入荷・破損もまとめて記録できるようにした。1 回は 1 つの種類と 1 つの日付
// ログインの期限切れで［ログインし直す］を押しても消えないよう、このタブの中に控えて、戻ったら元に戻す（2026-12-24。bulkMoveDraft.ts）
import { useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { isLeavingForLogin } from '../auth/auth.ts';
import { clearBulkDraft, loadBulkDraft, saveBulkDraft, type BulkMoveDraft } from '../bulkMoveDraft';
import { isOutgoing, KIND_REQUIRED_MESSAGE, MOVE_KIND_LABEL, MOVE_KIND_ORDER, parseCount, useStore, type BulkLine, type MoveKind } from '../store';
import { cheer } from '../components/Illust';
import { jstDaysAgo, jstToday } from '../jst';
import { LIMITS } from '../productLimits';
import { matchesQuery } from '../productSearch';
import { useSubmitting } from '../useSubmitting';

// 探したときに出す候補の数
const MAX_CANDIDATES = 10;

// メモの初めの形の言葉（'11/19 販売分' など）
const NOTE_WORD: Record<MoveKind, string> = { in: '入荷分', out: '販売分', damage: '破損分' };

// '2026-11-19' → '11/19 販売分'
function defaultNote(date: string, kind: MoveKind | null): string {
  if (!kind) return '';
  const [, m, d] = date.split('-');
  return m && d ? `${Number(m)}/${Number(d)} ${NOTE_WORD[kind]}` : '';
}

// 上に出るエラーの文を見せる（下の［確かめる］を押すと、スマホでは上の文が見えないため。#34・#36）
function showSummary() {
  requestAnimationFrame(() => document.querySelector('.error-summary')?.scrollIntoView({ block: 'center' }));
}

type ListRow = { productId: number; quantityText: string };

export default function BulkMovePage() {
  const { products, validateBulk, recordBulk } = useStore();
  const navigate = useNavigate();
  const active = products.filter((p) => p.active).sort((a, b) => a.code.localeCompare(b.code));

  // 控えたリストがあれば、開いたときに 1 回だけ元に戻す
  const [restored] = useState<BulkMoveDraft | null>(() => loadBulkDraft(sessionStorage, new Set(active.map((p) => p.id))));
  // 初めは何も選ばない（入出荷の画面と同じ。慣れで押して反対の記録をしないように。#36）
  const [kind, setKind] = useState<MoveKind | null>(restored?.kind ?? null);
  const [date, setDate] = useState(restored?.date ?? jstToday());
  const [note, setNote] = useState(restored?.note ?? '');
  const [query, setQuery] = useState('');
  // 記録するリスト（追加した順）
  const [list, setList] = useState<ListRow[]>(restored?.list ?? []);
  const [rowErrors, setRowErrors] = useState<Record<number, string>>({});
  const [message, setMessage] = useState('');
  const [confirmLines, setConfirmLines] = useState<BulkLine[] | null>(null);
  // 二度押しで二重に記録しない（業務ルール 6 章。#46 で共通のフックにした）
  const { busy, run } = useSubmitting();
  // 元に戻したことのお知らせ（エラーの赤とは分ける）
  const restoredNote = restored ? `前に入れた ${restored.list.length} 件の商品を元に戻しました。在庫が変わった商品は、確かめるときにお知らせします` : '';
  // 記録できたあとは控えない
  const done = useRef(false);

  // 入れるたびに控える。商品がまだ読めていないとき（ログイン切れで読み込みが失敗したときなど）は、
  // 控えを空のリストで上書きしない（読み直したあとで元に戻せるように）
  const hasProducts = active.length > 0;
  useEffect(() => {
    if (done.current || !hasProducts) return;
    saveBulkDraft(sessionStorage, { kind, date, note, list });
  }, [kind, date, note, list, hasProducts]);
  // メニューなどでほかの画面へ移ったら控えを消す（この画面には離れるときの確認がないので、次に開いたときに前のリストを出さない）
  // ［ログインし直す］で移るときと再読み込みは、ページごと読み直すのでここは通らず、控えが残る
  // 商品が 1 件も読めていなかったときは消さない（リストを見せていないので、捨てる理由がない。
  // 開発中の StrictMode が画面を 1 回閉じて開き直すときにも、控えが消えないように。2026-12-25）
  const hadProducts = useRef(false);
  useEffect(() => {
    hadProducts.current = hasProducts;
  }, [hasProducts]);
  useEffect(
    () => () => {
      if (!isLeavingForLogin() && hadProducts.current) clearBulkDraft(sessionStorage);
    },
    [],
  );

  const outgoing = kind !== null && isOutgoing(kind);
  const label = kind ? MOVE_KIND_LABEL[kind] : '';
  const q = query.trim().toLowerCase();
  // 探す欄が空のときは候補を出さない（商品が多いお店でも長くならないように）
  const candidates = q ? active.filter((p) => matchesQuery(p, q)).slice(0, MAX_CANDIDATES) : [];
  const inList = (id: number) => list.some((r) => r.productId === id);

  function changeDate(v: string) {
    // メモが初めの形のままなら、日付に合わせて変える
    if (note === defaultNote(date, kind)) setNote(defaultNote(v, kind));
    setDate(v);
  }

  function changeKind(k: MoveKind) {
    if (note === defaultNote(date, kind)) setNote(defaultNote(date, k));
    setKind(k);
    setRowErrors({});
    setMessage('');
  }

  function add(id: number) {
    if (inList(id)) return;
    setList([...list, { productId: id, quantityText: '1' }]);
    setMessage('');
  }

  function remove(id: number) {
    setList(list.filter((r) => r.productId !== id));
    const rest = { ...rowErrors };
    delete rest[id];
    setRowErrors(rest);
  }

  function setQty(id: number, text: string) {
    setList(list.map((r) => (r.productId === id ? { ...r, quantityText: text } : r)));
  }

  // 出荷・破損は在庫より上に増やせない。入荷は LIMITS.count（999,999）まで
  function step(id: number, delta: number, stock: number) {
    const now = parseCount(list.find((r) => r.productId === id)?.quantityText ?? '') ?? 0;
    const max = outgoing ? Math.max(stock, 1) : LIMITS.count;
    setQty(id, String(Math.min(Math.max(1, now + delta), max)));
  }

  function check() {
    if (!kind) {
      setMessage(`${KIND_REQUIRED_MESSAGE}。`);
      showSummary();
      return;
    }
    const r = validateBulk(kind, list);
    if (!r.ok) {
      setRowErrors(r.rowErrors);
      setMessage(r.message ?? '入力を直してください。記録はしていません。');
      showSummary();
      return;
    }
    setRowErrors({});
    setMessage('');
    setConfirmLines(r.lines);
  }

  async function save() {
    if (!kind) return;
    const result = await run(() => recordBulk(kind, list, note, date));
    if (result.skipped) return;
    const r = result.value;
    if (!r.ok) {
      // 確かめたあとに在庫が変わったときなど
      setRowErrors(r.rowErrors);
      setMessage(r.message ?? '入力を直してください。記録はしていません。');
      setConfirmLines(null);
      return;
    }
    done.current = true;
    clearBulkDraft(sessionStorage);
    navigate('/products', { state: { message: `${r.count} 件の${label}を記録しました（${note.trim() || 'メモなし'}）。${cheer(kind)}` } });
  }
  if (confirmLines) {
    const total = confirmLines.reduce((s, l) => s + l.quantity, 0);
    const unmarking = kind === 'in' && confirmLines.some((l) => l.product.orderedAt !== null);
    return (
      <section className="narrow">
        <h1>{label}の内容を確かめる</h1>
        <p className="lead">{date}・{note.trim() || '（メモなし）'}・{confirmLines.length} 件・合計 {total} 個</p>
        {kind === 'damage' && <p className="hint">破損は在庫だけ減らし、売上には入れません。</p>}
        {unmarking && <p className="hint">「入荷待ち」の商品は、入荷で発注済みの印が外れます。</p>}
        <ul className="confirm-list">
          {confirmLines.map((l) => (
            <li key={l.product.id}>
              <span className="name">{l.product.name}</span>
              <span className="qty">{l.quantity} 個</span>
              <span className="after">在庫 {l.product.stock} → {l.after}</span>
            </li>
          ))}
        </ul>
        <div className="form-actions stack">
          <button type="button" className="button primary wide" onClick={save} disabled={busy}>{busy ? '記録しています…' : 'まとめて記録する'}</button>
          <button type="button" className="button ghost wide" onClick={() => setConfirmLines(null)}>戻って直す</button>
        </div>
      </section>
    );
  }

  return (
    <section className="narrow">
      <h1>まとめて入出荷</h1>
      <p className="lead">種類と日付を選び、商品を探して追加し、数を入れてください。閉店後の販売分・届いた荷物・破損をまとめて記録できます。</p>
      {message && <p className="error-summary" role="alert">{message}</p>}
      {restoredNote && <p className="hint" role="status">{restoredNote}</p>}

      <fieldset className="field">
        <legend>種類<span className="req">必須</span></legend>
        <div className="segmented">
          {MOVE_KIND_ORDER.map((k) => (
            <button key={k} type="button" aria-pressed={kind === k} className={kind === k ? (isOutgoing(k) ? 'on out' : 'on') : ''} onClick={() => changeKind(k)}>
              {MOVE_KIND_LABEL[k]}
            </button>
          ))}
        </div>
        {kind === 'damage' && <p className="hint">在庫は減りますが、売上には入りません。試食・自分で使った分も破損として記録し、メモに理由を書いてください。</p>}
      </fieldset>

      <div className="bulk-head">
        <div className="field">
          <label htmlFor="date">日付<span className="req">必須</span></label>
          <input id="date" type="date" value={date} min={jstDaysAgo(31)} max={jstToday()} onChange={(e) => changeDate(e.target.value)} aria-describedby="date-hint" />
          <p className="hint" id="date-hint">実際に入荷・出荷した日。売上・粗利はこの日の月で数えます</p>
        </div>
        <div className="field">
          <label htmlFor="note">メモ<span className="opt">任意</span></label>
          <input id="note" value={note} maxLength={LIMITS.note} onChange={(e) => setNote(e.target.value)} />
        </div>
      </div>

      <input type="search" className="bulk-search" placeholder="商品名・商品コードで探す" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="追加する商品を探す" />
      {q && (
        <ul className="bulk-candidates" aria-label="探した商品">
          {candidates.length === 0 && <li className="hint">当てはまる商品がありません</li>}
          {candidates.map((p) => (
            <li key={p.id} className="bulk-candidate">
              <span className="bulk-name">
                <span className="name">{p.name}</span>
                <span className="code">{p.code}・在庫 {p.stock}</span>
              </span>
              <button type="button" className="button small" onClick={() => add(p.id)} disabled={inList(p.id)} aria-label={inList(p.id) ? `${p.name}は追加済み` : `${p.name}を追加`}>
                {inList(p.id) ? '追加済み' : '追加'}
              </button>
            </li>
          ))}
        </ul>
      )}

      <h2 className="bulk-list-title">{label}するリスト（{list.length} 件）</h2>
      {list.length === 0 ? (
        <p className="hint">まだ商品がありません。上で探して［追加］を押してください。</p>
      ) : (
        <ul className="bulk-list">
          {list.map((r) => {
            const p = products.find((x) => x.id === r.productId);
            if (!p) return null;
            const n = parseCount(r.quantityText);
            return (
              <li key={r.productId} className={`bulk-row ${rowErrors[r.productId] ? 'has-error' : ''}`}>
                <label htmlFor={`q-${r.productId}`} className="bulk-name">
                  <span className="name">{p.name}</span>
                  <span className="code">{p.code}・在庫 {p.stock}</span>
                </label>
                <div className="stepper small">
                  <button type="button" aria-label={`${p.name}を 1 減らす`} onClick={() => step(r.productId, -1, p.stock)} disabled={n !== null && n <= 1}>−</button>
                  <input
                    id={`q-${r.productId}`}
                    inputMode="numeric"
                    className="bulk-qty"
                    value={r.quantityText}
                    onChange={(e) => setQty(r.productId, e.target.value)}
                    aria-invalid={Boolean(rowErrors[r.productId])}
                    aria-describedby={rowErrors[r.productId] ? `err-${r.productId}` : undefined}
                  />
                  <button type="button" aria-label={`${p.name}を 1 増やす`} onClick={() => step(r.productId, 1, p.stock)} disabled={n !== null && (outgoing ? n >= p.stock : n >= LIMITS.count)}>＋</button>
                </div>
                <button type="button" className="button small ghost bulk-remove" onClick={() => remove(r.productId)} aria-label={`${p.name}をリストから削除`}>削除</button>
                {rowErrors[r.productId] && <p className="error bulk-error" id={`err-${r.productId}`}>{rowErrors[r.productId]}</p>}
              </li>
            );
          })}
        </ul>
      )}

      <div className="form-actions">
        <button type="button" className="button primary wide" onClick={check}>確かめる</button>
      </div>
    </section>
  );
}
