// 商品登録（F2）
import { useNavigate } from 'react-router-dom';
import ProductForm from '../components/ProductForm';
import { useStore } from '../store';

const EMPTY = { code: '', name: '', stock: '0', reorderPoint: '0', supplier: '', costPrice: '', salePrice: '', icon: '', usualOrderQty: '' };

export default function ProductNewPage() {
  const { addProduct } = useStore();
  const navigate = useNavigate();

  return (
    <section className="narrow">
      <h1>商品を登録</h1>
      <ProductForm
        initial={EMPTY}
        showStock
        submitLabel="登録する"
        onSubmit={async (input) => {
          const r = await addProduct(input);
          if (!r.ok) return r.errors;
          navigate('/products', { state: { message: `「${input.name.trim()}」を登録しました` } });
          return null;
        }}
      />
    </section>
  );
}
