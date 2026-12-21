// S8 記録の訂正（F10・R7。2026-11-28 追加、講師の指摘 5）
// もとの記録は消さず、「取り消しの記録」と「訂正後の記録」を API が 1 つのトランザクションで足す。
// 下に「この内容で記録されます」として、足す記録と在庫の変わり方をその場で出す
import { useState, type FormEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { canCorrect, isOutgoing, KIND_LABEL, MOVE_KIND_LABEL, parseCount, useStore, type FieldErrors, type MoveKind } from '../store';
import { LIMITS } from '../productLimits';

// '2026-11-12T17:10' → '11月12日 17:10'
function longDateTime(s: string): string {
  const [d, t] = s.split('T');
  const [, m, day] = d.split('-');
  return `${Number(m)}月${Number(day)}日 ${t}`;
}

export default function CorrectPage() {
  const { id } = useParams();
  const { movements } = useStore();
  const original = movements.find((m) => m.id === Number(id));

  if (!original || !canCorrect(original)) {
    return (
      <section className="narrow">
        <h1>記録の訂正</h1>
        <p className="error-summary" role="alert">この記録は訂正できません（訂正済み・取り消しの記録・登録の記録、または見つからない記録です）。</p>
        <p><Link to="/history">履歴に戻る</Link></p>
      </section>
    );
  }
  return <CorrectForm key={original.id} originalId={original.id} />;
}

function CorrectForm({ originalId }: { originalId: number }) {
  const { products, movements, correctMovement } = useStore();
  const navigate = useNavigate();
  const original = movements.find((m) => m.id === originalId)!;
  const origProduct = products.find((p) => p.id === original.productId);
  const active = products.filter((p) => p.active);

  // 正しい内容の初めは、もとの記録と同じ。もとの商品が販売終了なら、商品は選び直してもらう
  const [productId, setProductId] = useState(origProduct?.active ? String(original.productId) : '');
  // 種類は入荷・出荷（販売）・破損から選ぶ。販売と破損の取り違えも直せる（講師の指摘 3 回目 ②）
  const [kind, setKind] = useState<MoveKind>(original.kind === 'in' || original.kind === 'damage' ? original.kind : 'out');
  const [quantity, setQuantity] = useState(String(original.quantity));
  const [note, setNote] = useState('');
  const [cancelOnly, setCancelOnly] = useState(false);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [saving, setSaving] = useState(false);

  const q = parseCount(quantity);
  const reverseKind: MoveKind = original.kind === 'in' ? 'out' : 'in';

  // 足す記録と在庫の変わり方。API と同じく「取り消し → 訂正後」で途中の在庫がマイナスなら、
  // 「訂正後 → 取り消し」の順にする（入荷の数を直すとき、少し売れたあとでも直せるように）
  const nameOf = (pid: number) => products.find((p) => p.id === pid)?.name ?? '（不明）';
  type Step = { label: string; productId: number; kind: MoveKind; qty: number };
  type Row = Step & { before: number; after: number };
  const steps: Step[] = [{ label: '取り消し', productId: original.productId, kind: reverseKind, qty: original.quantity }];
  const replacementReady = !cancelOnly && productId !== '' && q !== null && q >= 1;
  if (replacementReady) steps.push({ label: '訂正後', productId: Number(productId), kind, qty: q });
  const run = (order: Step[]): Row[] => {
    const stocks = new Map(products.map((p) => [p.id, p.stock]));
    return order.map((s) => {
      const before = stocks.get(s.productId) ?? 0;
      const after = isOutgoing(s.kind) ? before - s.qty : before + s.qty;
      stocks.set(s.productId, after);
      return { ...s, before, after };
    });
  };
  let preview = run(steps);
  if (preview.some((p) => p.after < 0) && steps.length === 2) preview = run([steps[1], steps[0]]);
  const negative = preview.find((p) => p.after < 0);
  const noChange = !cancelOnly && Number(productId) === original.productId && kind === original.kind && q === original.quantity;

  function step(delta: number) {
    setQuantity(String(Math.max(1, (q ?? 0) + delta)));
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (saving) return;
    if (!cancelOnly && !productId) {
      setErrors({ productId: '正しい商品を選んでください' });
      return;
    }
    setSaving(true);
    const r = await correctMovement(original.id, { cancelOnly, productId: Number(productId), kind, quantityText: quantity, note });
    setSaving(false);
    if (!r.ok) {
      setErrors(r.errors);
      return;
    }
    navigate(`/history?product=${original.productId}`, { replace: true, state: { message: '訂正しました。もとの記録は「訂正済み」として残っています。' } });
  }

  return (
    <section className="narrow">
      <h1>記録の訂正</h1>
      <div className="correct-original">
        <p className="sample-label">もとの記録</p>
        <p>
          {longDateTime(original.createdAt)}　<span className={`badge kind-${original.kind}`}>{KIND_LABEL[original.kind]}</span>
          　{nameOf(original.productId)}　{original.quantity} 個（記録後の在庫 {original.stockAfter}）
        </p>
        {original.note && <p className="hint">メモ：{original.note}</p>}
      </div>

      <form className="form" onSubmit={handleSubmit} noValidate>
        {Object.keys(errors).length > 0 && (
          <p className="error-summary" role="alert">{errors.form ?? '入力を直してください。訂正はしていません。'}</p>
        )}

        <label className="check-row">
          <input type="checkbox" checked={cancelOnly} onChange={(e) => setCancelOnly(e.target.checked)} />
          記録そのものが間違い（取り消すだけ）
        </label>

        <fieldset className="field" disabled={cancelOnly}>
          <legend>正しい内容</legend>
          <div className={`field ${errors.productId ? 'has-error' : ''}`}>
            <label htmlFor="product">商品</label>
            <select id="product" value={productId} onChange={(e) => setProductId(e.target.value)} aria-describedby={errors.productId ? 'product-error' : undefined}>
              <option value="">選んでください</option>
              {active.map((p) => (
                <option key={p.id} value={p.id}>{p.code}　{p.name}（在庫 {p.stock}）</option>
              ))}
            </select>
            {errors.productId && <p className="error" id="product-error">{errors.productId}</p>}
          </div>
          <div className="segmented" role="group" aria-label="種類">
            {(['in', 'out', 'damage'] as const).map((k) => (
              <button key={k} type="button" aria-pressed={kind === k} className={kind === k ? (isOutgoing(k) ? 'on out' : 'on') : ''} onClick={() => setKind(k)}>{MOVE_KIND_LABEL[k]}</button>
            ))}
          </div>
          {kind === 'damage' && <p className="hint">破損は在庫だけ減らし、売上には入れません。</p>}
          <div className={`field ${errors.quantity ? 'has-error' : ''}`}>
            <label htmlFor="quantity">数</label>
            <div className="stepper">
              <button type="button" aria-label="1 減らす" onClick={() => step(-1)} disabled={q !== null && q <= 1}>−</button>
              <input id="quantity" inputMode="numeric" value={quantity} onChange={(e) => setQuantity(e.target.value)} aria-invalid={Boolean(errors.quantity)} aria-describedby={errors.quantity ? 'quantity-error' : undefined} />
              <button type="button" aria-label="1 増やす" onClick={() => step(1)}>＋</button>
            </div>
            {errors.quantity && <p className="error" id="quantity-error">{errors.quantity}</p>}
          </div>
        </fieldset>

        <div className="field">
          <label htmlFor="note">メモ<span className="opt">任意</span></label>
          <input id="note" value={note} onChange={(e) => setNote(e.target.value)} placeholder="例：日報の見間違い" maxLength={LIMITS.correctNote} />
          <p className="hint">記録には「訂正：{longDateTime(original.createdAt).replace('月', '/').replace('日', '')} の記録」が自動で付きます。</p>
        </div>

        <div className="correct-preview" aria-live="polite">
          <p className="sample-label">この内容で記録されます</p>
          <ul>
            {preview.map((p) => (
              <li key={p.label} className={p.after < 0 ? 'bad' : ''}>
                {nameOf(p.productId)} に {KIND_LABEL[p.kind]} {p.qty}（{p.label}）　在庫 {p.before} → {p.after}
              </li>
            ))}
          </ul>
          {negative && <p className="error">{nameOf(negative.productId)} の在庫が足りないため訂正できません。</p>}
          {/* 開いたばかりで、まだ何も変えていないのは「まちがい」ではないので、赤字ではなく案内にする（#37） */}
          {noChange && <p className="hint">商品・種類・数のどれかを変えるか、「取り消すだけ」を選ぶと記録できます。</p>}
        </div>

        <div className="form-actions stack">
          <button type="submit" className="button primary wide" disabled={saving || Boolean(negative) || noChange}>
            {saving ? '訂正しています…' : '訂正する'}
          </button>
          <Link to="/history" className="button ghost wide">やめる</Link>
        </div>
      </form>
    </section>
  );
}
