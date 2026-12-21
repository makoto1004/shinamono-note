// 発注書（2026-12-13。設計書 docs/superpowers/specs/2026-12-13-purchase-order-design.md）
// 未発注の商品を仕入れ先ごとにまとめ、メールに貼る文を作る。送ったら「発注済みにする」で印とたのんだ数を残す。
// PDF はブラウザの「印刷 → PDF に保存」で作る（印刷のときはメニュー・ボタンを隠す）
import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useStore, type Product } from '../store';
import { jstToday } from '../jst';
import { buildOrderMail, formatQtyError, groupBySupplier, parseOrderQty, UNREGISTERED_SUPPLIER, orderBlockReason } from '../purchaseOrder';
import { useSubmitting } from '../useSubmitting';

const EDITED_RESET = '直した文が元に戻ります。よろしいですか？';

export default function PurchaseOrderPage() {
  const { products, orderProducts, shopName } = useStore();
  const groups = groupBySupplier(products);

  const [supplier, setSupplier] = useState('');
  // 商品の番号 → 外したか（最初は全部 ☑）・数の欄（最初はいつもの発注数）
  const [unchecked, setUnchecked] = useState<Record<number, boolean>>({});
  const [qtyText, setQtyText] = useState<Record<number, string>>({});
  // 手で直したメールの文。null なら、選んだ商品と数から作った文を出す
  const [editedMail, setEditedMail] = useState<string | null>(null);
  const [flash, setFlash] = useState('');
  const [message, setMessage] = useState('');
  const [copyNote, setCopyNote] = useState('');
  // 二度押しで二重に発注済みにしない（#46 で共通のフックにした）
  const { busy: saving, run } = useSubmitting();

  const group = groups.find((g) => g.supplier === supplier) ?? groups[0];
  const qtyOf = (p: Product) => qtyText[p.id] ?? (p.usualOrderQty === null ? '' : String(p.usualOrderQty));
  const isChecked = (p: Product) => !unchecked[p.id];

  const checkedItems = group ? group.items.filter(isChecked) : [];
  const badIds = new Set(checkedItems.filter((p) => parseOrderQty(qtyOf(p)) === null).map((p) => p.id));
  const generated = group
    ? buildOrderMail({
        supplier: group.supplier,
        lines: checkedItems.filter((p) => !badIds.has(p.id)).map((p) => ({ name: p.name, code: p.code, qty: parseOrderQty(qtyOf(p))! })),
        shopName: shopName ?? '',
      })
    : '';
  const mail = editedMail ?? generated;
  // 品物のない・数の欠けた発注を出さないよう、コピー・印刷・発注済みにするを止める理由（#38）
  const blockReason = orderBlockReason(checkedItems.length, badIds.size);

  // ☑・数・仕入れ先を変える前に、手で直した文があれば確かめる（直した文は作り直しで消える）
  function beforeChange(): boolean {
    if (editedMail === null) return true;
    if (!window.confirm(EDITED_RESET)) return false;
    setEditedMail(null);
    return true;
  }

  async function copyMail() {
    try {
      await navigator.clipboard.writeText(mail);
      setCopyNote('コピーしました');
    } catch {
      setCopyNote('コピーできませんでした。文を選んでコピーしてください');
    }
  }

  async function markOrdered() {
    if (!group || checkedItems.length === 0 || badIds.size > 0) return;
    let question = `${group.supplier === UNREGISTERED_SUPPLIER ? '仕入れ先が未登録の商品' : group.supplier}の ${checkedItems.length} 件を発注済みにしますか？`;
    if (editedMail !== null) question += '\n\nたのんだ数は上の数の欄の値で記録します。文の中で数を変えたときは、欄も直してください。';
    if (!window.confirm(question)) return;
    setMessage('');
    setFlash('');
    const result = await run(() => orderProducts(checkedItems.map((p) => ({ id: p.id, qty: parseOrderQty(qtyOf(p))! }))));
    if (result.skipped) return;
    const r = result.value;
    if (r.ok) {
      setFlash(`${r.count} 件を発注済みにしました`);
      setEditedMail(null);
      setCopyNote('');
      return;
    }
    // 読み直しで商品や仕入れ先が変わるので、手で直した文は消して作り直す（古い商品・別の宛名の文を送らないように）
    setEditedMail(null);
    setCopyNote('');
    setMessage(r.conflictIds
      ? 'ほかの人がもう発注済みにした商品があります。画面を読み込み直しました。もう一度確かめてください'
      : r.message);
  }

  return (
    <section className="narrow purchase-order">
      <div className="page-head no-print">
        <h1>発注書</h1>
        <Link to="/products" className="button small ghost">商品一覧へ</Link>
      </div>
      {flash && <p className="flash no-print" role="status">{flash}</p>}
      {message && <p className="error-summary no-print" role="alert">{message}</p>}

      {!group ? (
        <p className="lead">発注が必要な商品はありません。</p>
      ) : (
        <>
          <p className="lead no-print">残り少なく、まだ発注していない商品です。仕入れ先を選ぶと、メールに貼る文ができます。</p>
          <div className="field no-print">
            <label htmlFor="po-supplier">仕入れ先</label>
            <select
              id="po-supplier"
              value={group.supplier}
              onChange={(e) => { if (beforeChange()) { setSupplier(e.target.value); setCopyNote(''); } }}
            >
              {groups.map((g) => <option key={g.supplier} value={g.supplier}>{g.supplier}（{g.items.length} 件）</option>)}
            </select>
            {group.supplier === UNREGISTERED_SUPPLIER && (
              <p className="hint">仕入れ先は、商品の編集で入れられます。入れると、仕入れ先ごとにまとまります。</p>
            )}
          </div>

          <ul className="po-list no-print">
            {group.items.map((p) => {
              const bad = badIds.has(p.id);
              return (
                <li key={p.id} className={`po-row ${isChecked(p) ? '' : 'off'}`}>
                  <label className="check po-check">
                    <input
                      type="checkbox"
                      checked={isChecked(p)}
                      onChange={(e) => { if (beforeChange()) setUnchecked((u) => ({ ...u, [p.id]: !e.target.checked })); }}
                    />
                    <span><span className="name">{p.name}</span>（<span className="code">{p.code}</span>）</span>
                  </label>
                  <span className="po-stock">在庫 {p.stock} / 発注点 {p.reorderPoint}</span>
                  <label className="po-qty">
                    数
                    <input
                      type="text"
                      inputMode="numeric"
                      value={qtyOf(p)}
                      aria-invalid={bad}
                      aria-label={`${p.name}の数`}
                      onChange={(e) => { if (beforeChange()) setQtyText((q) => ({ ...q, [p.id]: e.target.value })); }}
                    />
                    個
                  </label>
                  {bad && <p className="error po-error">{formatQtyError}</p>}
                </li>
              );
            })}
          </ul>

          <div className="field no-print">
            <label htmlFor="po-mail">メールの文（直せます）</label>
            <textarea id="po-mail" rows={12} value={mail} onChange={(e) => setEditedMail(e.target.value)} />
            {shopName === null && <p className="hint">お店の名前を読み込めませんでした。最後の行に入れてください。</p>}
          </div>

          <div className="form-actions po-actions no-print">
            <button type="button" className="button" disabled={blockReason !== null} aria-describedby={blockReason ? 'po-block' : undefined} onClick={() => void copyMail()}>コピーする</button>
            <button type="button" className="button ghost" disabled={blockReason !== null} aria-describedby={blockReason ? 'po-block' : undefined} onClick={() => window.print()}>印刷する</button>
            <button
              type="button"
              className="button primary"
              disabled={saving || blockReason !== null}
              onClick={() => void markOrdered()}
            >
              {saving ? '保存しています…' : '選んだ商品を発注済みにする'}
            </button>
          </div>
          {blockReason && <p className="hint no-print" id="po-block">{blockReason}</p>}
          {copyNote && <p className="hint no-print" role="status">{copyNote}</p>}

          {/* 印刷のときだけ出す発注書 */}
          <div className="print-only po-print">
            <h1>発注書</h1>
            <p>{jstToday()}</p>
            <p className="po-print-to">{group.supplier === UNREGISTERED_SUPPLIER ? '（仕入れ先）' : group.supplier} 御中</p>
            <table>
              <thead><tr><th>商品名</th><th>商品コード</th><th>数</th></tr></thead>
              <tbody>
                {checkedItems.filter((p) => !badIds.has(p.id)).map((p) => (
                  <tr key={p.id}><td>{p.name}</td><td>{p.code}</td><td>{parseOrderQty(qtyOf(p))} 個</td></tr>
                ))}
              </tbody>
            </table>
            <p className="po-print-from">{shopName ?? ''}</p>
          </div>
        </>
      )}
    </section>
  );
}
