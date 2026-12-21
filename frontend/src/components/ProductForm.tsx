// 商品の入力欄（登録と編集で共通）。編集では在庫数を入れさせない（R3）
import { useEffect, useRef, useState, type FormEvent } from 'react';
import type { FieldErrors, ProductInput } from '../store';
import { PRODUCT_ICONS, iconSrc } from '../productIcons';
import { LIMITS } from '../productLimits';
import { firstErrorField } from '../formErrors';

// 画面の上からの欄の並び（保存できなかったとき、最初のまちがった欄へ移るため）
const FIELD_ORDER = ['name', 'icon', 'code', 'stock', 'reorderPoint', 'supplier', 'usualOrderQty', 'costPrice', 'salePrice'] as const;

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
  // 保存を押して失敗した回数。増えたら、まちがった欄へ移る（スマホでは下の［保存］を押すと、上のエラーが見えないため。#34）
  const [failedTries, setFailedTries] = useState(0);
  const summaryRef = useRef<HTMLParagraphElement>(null);

  useEffect(() => {
    if (failedTries === 0) return;
    const key = firstErrorField(errors, FIELD_ORDER);
    // 絵はラジオボタンの集まりなので、選ばれているもの（なければ最初）へ
    const el = key === 'icon'
      ? document.querySelector<HTMLInputElement>('input[name="icon"]:checked') ?? document.querySelector<HTMLInputElement>('input[name="icon"]')
      : key ? document.getElementById(key) : summaryRef.current;
    if (!el) return;
    // 上の帯に隠れないよう、画面のまん中に出す
    el.scrollIntoView({ block: 'center' });
    if (key) el.focus({ preventScroll: true });
    // errors は failedTries と同時に変わるので、failedTries だけを見る
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [failedTries]);

  const set = (key: keyof ProductInput) => (e: { target: { value: string } }) => setInput({ ...input, [key]: e.target.value });

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (saving) return;
    setSaving(true);
    const result = await onSubmit(input);
    if (result) {
      setErrors(result);
      setSaving(false);
      setFailedTries((n) => n + 1);
    }
  }

  const field = (key: keyof ProductInput, label: string, opts: { required?: boolean; hint?: string; inputMode?: 'numeric'; maxLength?: number } = {}) => (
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
        maxLength={opts.maxLength}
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
        <p className="error-summary" role="alert" ref={summaryRef}>{errors.form ?? '入力を直してください。保存はしていません。'}</p>
      )}
      {/* 文字数の上限は DB・API と同じ（講師の指摘 3 回目 ⑦） */}
      {field('name', '商品名', { required: true, maxLength: LIMITS.name })}
      {/* 商品の絵（2026-12-05）。6 枚と「絵なし」から 1 つ。ラジオボタンなので矢印キーでも選べる */}
      <fieldset className={`field icon-picker ${errors.icon ? 'has-error' : ''}`} aria-describedby={errors.icon ? 'icon-error' : 'icon-hint'}>
        <legend>
          絵<span className="opt">任意</span>
        </legend>
        <div className="icon-options">
          {[...PRODUCT_ICONS, { key: '', label: '絵なし' }].map((o) => (
            <label key={o.key || 'none'} className={`icon-option ${input.icon === o.key ? 'on' : ''}`}>
              <input
                type="radio"
                name="icon"
                value={o.key}
                checked={input.icon === o.key}
                onChange={() => setInput({ ...input, icon: o.key })}
              />
              {o.key ? (
                <img src={iconSrc(o.key) ?? ''} alt="" width={48} height={48} />
              ) : (
                <span className="icon-none-mark" aria-hidden="true">―</span>
              )}
              <span className="icon-label">{o.label}</span>
            </label>
          ))}
        </div>
        {!errors.icon && <p className="hint" id="icon-hint">商品一覧の行の左に出ます</p>}
        {errors.icon && <p className="error" id="icon-error">{errors.icon}</p>}
      </fieldset>
      {field('code', '商品コード', { required: true, maxLength: LIMITS.code, hint: 'お店で決めるコード。ほかの商品と同じにはできません' })}
      {showStock && field('stock', '最初の在庫数', { required: true, inputMode: 'numeric', hint: '今ある数。あとから増やす・減らすときは「入出荷」で記録します' })}
      {field('reorderPoint', '発注点', { required: true, inputMode: 'numeric', hint: 'この数以下になったら「残り少ない」と表示します。目安：1 日に売れる数 × 届くまでの日数 ＋ 予備（例：2 × 3 ＋ 4 ＝ 10）' })}
      {field('supplier', '仕入れ先', { maxLength: LIMITS.supplier })}
      {field('usualOrderQty', 'いつもの発注数', { inputMode: 'numeric', hint: '発注書に最初から入る数。ケースで仕入れるなら 1 ケースの数など' })}
      {field('costPrice', '仕入れ価格（円・1個あたり）', { inputMode: 'numeric' })}
      {field('salePrice', '売値（円・1個あたり・税込）', { inputMode: 'numeric', hint: '売上・粗利の画面で使います' })}
      <div className="form-actions">
        <button type="submit" className="button primary" disabled={saving}>{saving ? '保存しています…' : submitLabel}</button>
      </div>
    </form>
  );
}
