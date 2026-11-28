// 商品の入力欄（登録と編集で共通）。編集では在庫数を入れさせない（R3）
import { useState, type FormEvent } from 'react';
import type { FieldErrors, ProductInput } from '../store';

type Props = {
  initial: ProductInput;
  showStock: boolean;
  submitLabel: string;
  // 保存できたら null、だめなら項目ごとの理由を返す（API の返事を待つ）
  onSubmit: (input: ProductInput) => Promise<FieldErrors | null>;
};

export default function ProductForm({ initial, showStock, submitLabel, onSubmit }: Props) {
  const [input, setInput] = useState<ProductInput>(initial);
  const [errors, setErrors] = useState<FieldErrors>({});
  // 返事を待つあいだはボタンを押せなくする（二度押しで二重に登録しない）
  const [saving, setSaving] = useState(false);

  const set = (key: keyof ProductInput) => (e: { target: { value: string } }) => setInput({ ...input, [key]: e.target.value });

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (saving) return;
    setSaving(true);
    const result = await onSubmit(input);
    if (result) {
      setErrors(result);
      setSaving(false);
    }
  }

  const field = (key: keyof ProductInput, label: string, opts: { required?: boolean; hint?: string; inputMode?: 'numeric' } = {}) => (
    <div className={`field ${errors[key] ? 'has-error' : ''}`}>
      <label htmlFor={key}>
        {label}
        <span className={opts.required ? 'req' : 'opt'}>{opts.required ? '必須' : '任意'}</span>
      </label>
      <input
        id={key}
        value={input[key]}
        onChange={set(key)}
        inputMode={opts.inputMode}
        aria-invalid={Boolean(errors[key])}
        aria-describedby={errors[key] ? `${key}-error` : opts.hint ? `${key}-hint` : undefined}
      />
      {opts.hint && !errors[key] && <p className="hint" id={`${key}-hint`}>{opts.hint}</p>}
      {errors[key] && <p className="error" id={`${key}-error`}>{errors[key]}</p>}
    </div>
  );

  return (
    <form className="form" onSubmit={handleSubmit} noValidate>
      {Object.keys(errors).length > 0 && (
        <p className="error-summary" role="alert">{errors.form ?? '入力を直してください。保存はしていません。'}</p>
      )}
      {field('name', '商品名', { required: true })}
      {field('code', '商品コード', { required: true, hint: 'お店で決めるコード。ほかの商品と同じにはできません' })}
      {showStock && field('stock', '最初の在庫数', { required: true, inputMode: 'numeric', hint: '今ある数。あとから増やす・減らすときは「入出荷」で記録します' })}
      {field('reorderPoint', '発注点', { required: true, inputMode: 'numeric', hint: 'この数以下になったら「残り少ない」と表示します。目安：1 日に売れる数 × 届くまでの日数 ＋ 予備（例：2 × 3 ＋ 4 ＝ 10）' })}
      {field('supplier', '仕入れ先')}
      {field('costPrice', '仕入れ価格（円・1個あたり）', { inputMode: 'numeric' })}
      {field('salePrice', '売値（円・1個あたり・税込）', { inputMode: 'numeric', hint: '売上・粗利の画面で使います' })}
      <div className="form-actions">
        <button type="submit" className="button primary" disabled={saving}>{saving ? '保存しています…' : submitLabel}</button>
      </div>
    </form>
  );
}
