// S7 まとめて出荷（F4・R10）。閉店後に、その日に売れた数をまとめて入れ、確かめてから一度に記録する
// 全部か、1つも記録しない（1行でもエラーなら記録しない）
import { useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useStore, type BulkLine } from '../store';
import { cheer } from '../components/Illust';

function todayInput(): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

// '2026-11-19' → '11/19 販売分'
function defaultNote(date: string): string {
  const [, m, d] = date.split('-');
  return m && d ? `${Number(m)}/${Number(d)} 販売分` : '';
}

export default function BulkOutPage() {
  const { products, validateBulkOut, recordBulkOut } = useStore();
  const navigate = useNavigate();
  const active = products.filter((p) => p.active).sort((a, b) => a.code.localeCompare(b.code));

  const [date, setDate] = useState(todayInput());
  const [note, setNote] = useState(defaultNote(todayInput()));
  const [query, setQuery] = useState('');
  const [quantities, setQuantities] = useState<Record<number, string>>({});
  const [rowErrors, setRowErrors] = useState<Record<number, string>>({});
  const [message, setMessage] = useState('');
  const [confirmLines, setConfirmLines] = useState<BulkLine[] | null>(null);
  // 二度押しで二重に記録しない（業務ルール 6 章）
  const saving = useRef(false);
  const [busy, setBusy] = useState(false);

  const rows = () => active.map((p) => ({ productId: p.id, quantityText: quantities[p.id] ?? '' }));
  const q = query.trim().toLowerCase();
  const shown = active.filter((p) => !q || p.name.toLowerCase().includes(q) || p.code.toLowerCase().includes(q));

  function changeDate(v: string) {
    // メモが初めの形のままなら、日付に合わせて変える
    if (note === defaultNote(date)) setNote(defaultNote(v));
    setDate(v);
  }

  function check() {
    const r = validateBulkOut(rows());
    if (!r.ok) {
      setRowErrors(r.rowErrors);
      setMessage(r.message ?? '入力を直してください。記録はしていません。');
      // 絞り込みで隠れたエラーの行も見えるように、検索を空にする
      if (Object.keys(r.rowErrors).length) setQuery('');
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
    const r = await recordBulkOut(rows(), note);
    setBusy(false);
    if (!r.ok) {
      // 確かめたあとに在庫が変わったときなど
      setRowErrors(r.rowErrors);
      setMessage(r.message ?? '入力を直してください。記録はしていません。');
      setConfirmLines(null);
      saving.current = false;
      return;
    }
    navigate('/', { state: { message: `${r.count} 件の出荷を記録しました（${note.trim()}）。${cheer('out')}` } });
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
      <p className="lead">レジの日報を見ながら、売れた数を入れてください。空の商品は記録しません。</p>
      {message && <p className="error-summary" role="alert">{message}</p>}

      <div className="bulk-head">
        <div className="field">
          <label htmlFor="date">日付</label>
          <input id="date" type="date" value={date} onChange={(e) => changeDate(e.target.value)} />
        </div>
        <div className="field">
          <label htmlFor="note">メモ<span className="opt">任意</span></label>
          <input id="note" value={note} onChange={(e) => setNote(e.target.value)} />
        </div>
      </div>
      <input type="search" className="bulk-search" placeholder="商品名・商品コードで探す" value={query} onChange={(e) => setQuery(e.target.value)} aria-label="商品を探す" />

      <ul className="bulk-list">
        {shown.map((p) => (
          <li key={p.id} className={`bulk-row ${rowErrors[p.id] ? 'has-error' : ''}`}>
            <label htmlFor={`q-${p.id}`} className="bulk-name">
              <span className="name">{p.name}</span>
              <span className="code">{p.code}・在庫 {p.stock}</span>
            </label>
            <input
              id={`q-${p.id}`}
              inputMode="numeric"
              className="bulk-qty"
              placeholder="0"
              value={quantities[p.id] ?? ''}
              onChange={(e) => setQuantities({ ...quantities, [p.id]: e.target.value })}
              aria-invalid={Boolean(rowErrors[p.id])}
              aria-describedby={rowErrors[p.id] ? `err-${p.id}` : undefined}
            />
            {rowErrors[p.id] && <p className="error bulk-error" id={`err-${p.id}`}>{rowErrors[p.id]}</p>}
          </li>
        ))}
      </ul>

      <div className="form-actions">
        <button type="button" className="button primary wide" onClick={check}>確かめる</button>
      </div>
    </section>
  );
}
