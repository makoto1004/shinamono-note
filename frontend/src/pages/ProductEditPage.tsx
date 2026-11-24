// 商品編集・販売終了（F3）。在庫数はここでは変えない（R3）。削除はしない（R5）
import { Link, useNavigate, useParams } from 'react-router-dom';
import ProductForm from '../components/ProductForm';
import { productToInput, useStore } from '../store';

export default function ProductEditPage() {
  const { id } = useParams();
  const { products, updateProduct, discontinueProduct, resumeProduct, setOrdered } = useStore();
  const navigate = useNavigate();
  const product = products.find((p) => p.id === Number(id));

  // 発注済みの印を付ける・外す。できなかったら理由を出す
  async function changeOrdered(productId: number, on: boolean) {
    const err = await setOrdered(productId, on);
    if (err) window.alert(err);
  }

  if (!product) {
    return (
      <section className="narrow">
        <h1>商品が見つかりません</h1>
        <p><Link to="/">商品一覧に戻る</Link></p>
      </section>
    );
  }

  return (
    <section className="narrow">
      <h1>商品を編集</h1>
      <div className="current-stock">
        <span>{product.code}　{product.name}</span>
        <span>今の在庫：<strong>{product.stock} 個</strong>（在庫はここでは直せません）</span>
        <div className="edit-actions">
          {product.active && <Link to={`/moves/new?product=${product.id}`} className="button small">入出荷</Link>}
          <Link to={`/history?product=${product.id}`} className="button small ghost">履歴を見る</Link>
        </div>
        {/* 発注済みの印（R9）。残り少なくない商品にも、早めに頼んだとき・一部だけ届いたときに付けられる */}
        {product.active && (
          <div className="order-row">
            {product.orderedAt ? (
              <>
                <span>発注済み {product.orderedAt.slice(5).replace('-', '/').replace(/^0/, '')}</span>
                <button
                  type="button"
                  className="button small ghost"
                  onClick={() => { if (window.confirm(`「${product.name}」の発注済みの印を外しますか？`)) void changeOrdered(product.id, false); }}
                >
                  印を外す
                </button>
              </>
            ) : (
              <button type="button" className="button small ghost" onClick={() => void changeOrdered(product.id, true)}>発注済みにする</button>
            )}
          </div>
        )}
      </div>
      <ProductForm
        key={product.id}
        initial={productToInput(product)}
        showStock={false}
        submitLabel="保存する"
        onSubmit={async (input) => {
          const r = await updateProduct(product.id, input);
          if (!r.ok) return r.errors;
          navigate('/', { state: { message: `「${input.name.trim()}」を保存しました` } });
          return null;
        }}
      />

      <div className="danger-zone">
        {product.active ? (
          <>
            <h2>販売終了にする</h2>
            <p>一覧から隠します。入出荷の履歴は消えません。あとで販売を再開できます。</p>
            <button
              type="button"
              className="button danger"
              onClick={async () => {
                if (window.confirm(`「${product.name}」を販売終了にしますか？`)) {
                  const err = await discontinueProduct(product.id);
                  navigate('/', { state: { message: err ?? `「${product.name}」を販売終了にしました` } });
                }
              }}
            >
              販売終了にする
            </button>
          </>
        ) : (
          <>
            <h2>販売を再開する</h2>
            <p>この商品は販売終了になっています。</p>
            <button
              type="button"
              className="button"
              onClick={async () => {
                const err = await resumeProduct(product.id);
                navigate('/', { state: { message: err ?? `「${product.name}」の販売を再開しました` } });
              }}
            >
              販売を再開する
            </button>
          </>
        )}
      </div>
    </section>
  );
}
