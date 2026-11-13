// 入荷・出荷の記録（F4）。在庫より多くは出荷できない（R1）。数は 1 以上（R6）
import { useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { useStore, type FieldErrors } from '../mock/store';

export default function StockMovePage() {
  const { products, recordMovement } = useStore();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const active = products.filter((p) => p.active);

  const [productId, setProductId] = useState(params.get('product') ?? '');
  const [kind, setKind] = useState<'in' | 'out'>('in');
  const [quantity, setQuantity] = useState('1');
  const [note, setNote] = useState('');
  const [errors, setErrors] = useState<FieldErrors>({});

  const product = active.find((p) => p.id === Number(productId));
  const q = /^\d+$/.test(quantity.trim()) ? Number(quantity.trim()) : null;
  const after = product && q !== null ? (kind === 'in' ? product.stock + q : product.stock - q) : null;

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    const r = recordMovement(Number(productId), kind, quantity, note);
    if (!r.ok) {
      setErrors(r.errors);
      return;
    }
    navigate('/', { state: { message: `「${product?.name}」を${kind === 'in' ? '入荷' : '出荷'}しました（${quantity.trim()} 個）` } });
  }

  return (
    <section className="narrow">
      <h1>入荷・出荷を記録</h1>
      <form className="form" onSubmit={handleSubmit} noValidate>
        {Object.keys(errors).length > 0 && <p className="error-summary" role="alert">入力を直してください。保存はしていません。</p>}

        <div className={`field ${errors.productId ? 'has-error' : ''}`}>
          <label htmlFor="product">商品<span className="req">必須</span></label>
          <select id="product" value={productId} onChange={(e) => setProductId(e.target.value)}>
            <option value="">選んでください</option>
            {active.map((p) => (
              <option key={p.id} value={p.id}>{p.code}　{p.name}（在庫 {p.stock}）</option>
            ))}
          </select>
          {errors.productId && <p className="error">{errors.productId}</p>}
        </div>

        <fieldset className="field kind">
          <legend>種類<span className="req">必須</span></legend>
          <label className={`kind-option ${kind === 'in' ? 'on' : ''}`}>
            <input type="radio" name="kind" value="in" checked={kind === 'in'} onChange={() => setKind('in')} />
            入荷（増やす）
          </label>
          <label className={`kind-option ${kind === 'out' ? 'on' : ''}`}>
            <input type="radio" name="kind" value="out" checked={kind === 'out'} onChange={() => setKind('out')} />
            出荷（減らす）
          </label>
        </fieldset>

        <div className={`field ${errors.quantity ? 'has-error' : ''}`}>
          <label htmlFor="quantity">数<span className="req">必須</span></label>
          <input id="quantity" inputMode="numeric" value={quantity} onChange={(e) => setQuantity(e.target.value)} aria-invalid={Boolean(errors.quantity)} />
          {errors.quantity && <p className="error">{errors.quantity}</p>}
        </div>

        <div className="field">
          <label htmlFor="note">メモ<span className="opt">任意</span></label>
          <input id="note" value={note} onChange={(e) => setNote(e.target.value)} placeholder="例：店頭販売、〇〇商店から入荷" />
        </div>

        {product && (
          <p className={`preview ${after !== null && after < 0 ? 'bad' : ''}`}>
            在庫：{product.stock} 個 → {after === null ? '？' : `${after} 個`}
            {after !== null && after < 0 && '（足りません）'}
          </p>
        )}

        <div className="form-actions">
          <button type="submit" className="button primary">記録する</button>
        </div>
      </form>
    </section>
  );
}
