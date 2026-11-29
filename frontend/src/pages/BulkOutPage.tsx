// S7 まとめて出荷（F4・R10）。閉店後に、その日に売れた商品を「出荷するリスト」に追加し、確かめてから一度に記録する
// 全部か、1つも記録しない（1行でもエラーなら記録しない）
// 2026-11-28（講師の指摘 4）：全部の商品を並べるのをやめ、探して追加した商品だけにした。確定の前に行を削除できる
import { useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { parseCount, useStore, type BulkLine } from '../store';
import { cheer } from '../components/Illust';

// 探したときに出す候補の数
const MAX_CANDIDATES = 10;

function todayInput(offsetDays = 0): string {
  const d = new Date();
  d.setDate(d.getDate() + offsetDays);
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

// '2026-11-19' → '11/19 販売分'
function defaultNote(date: string): string {
  const [, m, d] = date.split('-');
  return m && d ? `${Number(m)}/${Number(d)} 販売分` : '';
}

type ListRow = { productId: number; quantityText: string };

export default function BulkOutPage() {
  const { products, validateBulkOut, recordBulkOut } = useStore();
  const navigate = useNavigate();
  const active = products.filter((p) => p.active).sort((a, b) => a.code.localeCompare(b.code));

  const [date, setDate] = useState(todayInput());
  const [note, setNote] = useState(defaultNote(todayInput()));
  const [query, setQuery] = useState('');
  // 出荷するリスト（追加した順）
  const [list, setList] = useState<ListRow[]>([]);
  const [rowErrors, setRowErrors] = useState<Record<number, string>>({});
  const [message, setMessage] = useState('');
  const [confirmLines, setConfirmLines] = useState<BulkLine[] | null>(null);
  // 二度押しで二重に記録しない（業務ルール 6 章）
  const saving = useRef(false);
  const [busy, setBusy] = useState(false);

  const q = query.trim().toLowerCase();
  // 探す欄が空のときは候補を出さない（商品が多いお店でも長くならないように）
  const candidates = q ? active.filter((p) => p.name.toLowerCase().includes(q) || p.code.toLowerCase().includes(q)).slice(0, MAX_CANDIDATES) : [];
  const inList = (id: number) => list.some((r) => r.productId === id);

  function changeDate(v: string) {
    // メモが初めの形のままなら、日付に合わせて変える
    if (note === defaultNote(date)) setNote(defaultNote(v));
    setDate(v);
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

  function step(id: number, delta: number, stock: number) {
    const now = parseCount(list.find((r) => r.productId === id)?.quantityText ?? '') ?? 0;
    setQty(id, String(Math.min(Math.max(1, now + delta), Math.max(stock, 1))));
  }

  function check() {
    const r = validateBulkOut(list);
    if (!r.ok) {
      setRowErrors(r.rowErrors);
      setMessage(r.message ?? '入力を直してください。記録はしていません。');
      return;
    }
    setRowErrors({});
    setMessage('');
    setConfirmLines(r.lines);
  }

  async function save() {
    if (saving.current) return;
    saving.current = true;
    setBusy(true);
    const r = await recordBulkOut(list, note, date);
    setBusy(false);
    if (!r.ok) {
      // 確かめたあとに在庫が変わったときなど
      setRowErrors(r.rowErrors);
      setMessage(r.message ?? '入力を直してください。記録はしていません。');
      setConfirmLines(null);
      saving.current = false;
      return;
    }
    navigate('/products', { state: { message: `${r.count} 件の出荷を記録しました（${note.trim()}）。${cheer('out')}` } });
  }
  if (confirmLines) {
    const total = confirmLines.reduce((s, l) => s + l.quantity, 0);
    return (
      <section className="narrow">
        <h1>出荷の内容を確かめる</h1>
        <p className="lead">{note.trim() || '（メモなし）'}・{confirmLines.length} 件・合計 {total} 個</p>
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
      <h1>まとめて出荷</h1>
      <p className="lead">レジの日報を見ながら、売れた商品を探して追加し、数を入れてください。</p>
      {message && <p className="error-summary" role="alert">{message}</p>}

      <div className="bulk-head">
        <div className="field">
          <label htmlFor="date">日付</label>
          <input id="date" type="date" value={date} min={todayInput(-31)} max={todayInput()} onChange={(e) => changeDate(e.target.value)} aria-describedby="date-hint" />
          <p className="hint" id="date-hint">売れた日。売上・粗利はこの日の月で数えます</p>
        </div>
        <div className="field">
          <label htmlFor="note">メモ<span className="opt">任意</span></label>
          <input id="note" value={note} onChange={(e) => setNote(e.target.value)} />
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

      <h2 className="bulk-list-title">出荷するリスト（{list.length} 件）</h2>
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
                  <button type="button" aria-label={`${p.name}を 1 増やす`} onClick={() => step(r.productId, 1, p.stock)} disabled={n !== null && n >= p.stock}>＋</button>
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