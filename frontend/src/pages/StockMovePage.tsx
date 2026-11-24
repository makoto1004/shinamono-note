// 入荷・出荷の記録（F4）。在庫より多くは出荷できない（R1）。数は 1 以上（R6）
// 記録したあとも画面に残り、続けて記録できる（R10）。訂正から開いたときは反対の記録を入れておく（R7）
import { useRef, useState, type FormEvent } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { canCorrect, KIND_LABEL, parseCount, useStore, type FieldErrors } from '../store';
import { cheer, Flash } from '../components/Illust';

// '2026-11-12T17:10' → '11/12 17:10'
function shortDateTime(s: string): string {
  const [d, t] = s.split('T');
  const [, m, day] = d.split('-');
  return `${Number(m)}/${Number(day)} ${t}`;
}

// URL の ?product= や ?corrects= が変わったら、入力を作り直す
export default function StockMovePage() {
  const [params] = useSearchParams();
  return <StockMoveForm key={params.toString()} params={params} />;
}

function StockMoveForm({ params }: { params: URLSearchParams }) {
  const { products, movements, recordMovement } = useStore();
  const active = products.filter((p) => p.active);

  // 訂正から開いたとき（?corrects=記録の id）
  // 訂正済み・販売終了などで訂正できない記録なら、訂正の形では開かない（ブラウザの「戻る」で開いたときなど）
  const correctsParam = params.get('corrects');
  const original = movements.find((m) => m.id === Number(correctsParam));
  const correcting = original && canCorrect(original, movements, products) ? original : undefined;
  const cannotCorrect = correctsParam !== null && !correcting;
  // 二度押しで、空の商品のまま送られないようにする（業務ルール 6 章）
  const submitting = useRef(false);

  const [productId, setProductId] = useState(correcting ? String(correcting.productId) : (params.get('product') ?? ''));
  const [kind, setKind] = useState<'in' | 'out'>(correcting ? (correcting.kind === 'in' ? 'out' : 'in') : 'in');
  const [quantity, setQuantity] = useState(correcting ? String(correcting.quantity) : '1');
  const [note, setNote] = useState(correcting ? `訂正：${shortDateTime(correcting.createdAt)} の記録` : '');
  const [correctsId, setCorrectsId] = useState<number | null>(correcting ? correcting.id : null);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [message, setMessage] = useState('');
  const [saving, setSaving] = useState(false);

  const product = active.find((p) => p.id === Number(productId));
  const q = parseCount(quantity);
  const after = product && q !== null ? (kind === 'in' ? product.stock + q : product.stock - q) : null;
  // 出荷では、在庫の数より上に［＋］で増やせない
  const plusDisabled = kind === 'out' && product !== undefined && q !== null && q >= product.stock;

  function step(delta: number) {
    const next = Math.max(1, (q ?? 0) + delta);
    setQuantity(String(next));
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    // API の返事を待つあいだは、次の送信を受け付けない（二度押しで二重に記録しない）
    if (submitting.current) return;
    submitting.current = true;
    setSaving(true);
    const r = await recordMovement(Number(productId), kind, quantity, note, correctsId);
    submitting.current = false;
    setSaving(false);
    if (!r.ok) {
      setErrors(r.errors);
      setMessage('');
      return;
    }
    const text = `「${product?.name}」を${KIND_LABEL[kind]}しました（${q} 個）。`;
    setMessage((r.unmarked ? `${text}発注済みの印を外しました。` : text) + (correctsId === null ? cheer(kind) : ''));
    setErrors({});
    // 続けて記録できるように、商品と数だけ空に戻す。種類とメモは残す（R10）
    setProductId('');
    setQuantity('1');
    if (correctsId !== null) {
      setCorrectsId(null);
      setNote('');
    }
  }

  return (
    <section className="narrow">
      <h1>入荷・出荷を記録</h1>
      {message && <Flash>{message}</Flash>}
      {cannotCorrect && (
        <p className="notice" role="note">
          この記録は訂正済みか、訂正できない記録です。<Link to="/history">履歴で確かめる</Link>
        </p>
      )}
      {correctsId !== null && (
        <p className="notice" role="note">訂正の記録です。数を確かめてから記録してください。</p>
      )}
      <form className="form" onSubmit={handleSubmit} noValidate>
        {Object.keys(errors).length > 0 && (
          <p className="error-summary" role="alert">{errors.form ?? '入力を直してください。保存はしていません。'}</p>
        )}

        <div className={`field ${errors.productId ? 'has-error' : ''}`}>
          <label htmlFor="product">商品<span className="req">必須</span></label>
          <select id="product" aria-describedby={errors.productId ? 'product-error' : undefined} value={productId} onChange={(e) => setProductId(e.target.value)} disabled={correctsId !== null}>
            <option value="">選んでください</option>
            {active.map((p) => (
              <option key={p.id} value={p.id}>{p.code}　{p.name}（在庫 {p.stock}）</option>
            ))}
          </select>
          {errors.productId && <p className="error" id="product-error">{errors.productId}</p>}
        </div>

        <fieldset className="field">
          <legend>種類<span className="req">必須</span></legend>
          <div className="segmented">
            <button type="button" aria-pressed={kind === 'in'} className={kind === 'in' ? 'on' : ''} onClick={() => setKind('in')} disabled={correctsId !== null}>
              入荷（増やす）
            </button>
            <button type="button" aria-pressed={kind === 'out'} className={kind === 'out' ? 'on out' : ''} onClick={() => setKind('out')} disabled={correctsId !== null}>
              出荷（減らす）
            </button>
          </div>
        </fieldset>

        <div className={`field ${errors.quantity ? 'has-error' : ''}`}>
          <label htmlFor="quantity">数<span className="req">必須</span></label>
          <div className="stepper">
            <button type="button" aria-label="1 減らす" onClick={() => step(-1)} disabled={q !== null && q <= 1}>−</button>
            <input id="quantity" inputMode="numeric" value={quantity} onChange={(e) => setQuantity(e.target.value)} aria-invalid={Boolean(errors.quantity)} aria-describedby={errors.quantity ? 'quantity-error' : undefined} />
            <button type="button" aria-label="1 増やす" onClick={() => step(1)} disabled={plusDisabled}>＋</button>
          </div>
          {errors.quantity && <p className="error" id="quantity-error">{errors.quantity}</p>}
        </div>

        <div className="field">
          <label htmlFor="note">メモ<span className="opt">任意</span></label>
          <input id="note" value={note} onChange={(e) => setNote(e.target.value)} placeholder="例：11/19 販売分、〇〇商店から入荷" />
        </div>

        {product && (
          <p className={`preview ${after !== null && after < 0 ? 'bad' : ''}`}>
            在庫：{product.stock} 個 → {after === null ? '？' : `${after} 個`}
            {after !== null && after < 0 && '（足りません）'}
          </p>
        )}

        <div className="form-actions">
          <button type="submit" className="button primary wide" disabled={saving}>{saving ? '記録しています…' : '記録する'}</button>
        </div>
      </form>
    </section>
  );
}
