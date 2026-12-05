// 商品の絵（見た目の 2 回目。2026-12-05）。絵がない商品は、名前の最初の 1 文字を丸に入れて出す
// 商品名がすぐ横にあるので、読み上げでは読ませない（alt="" ・aria-hidden）
import { iconSrc, initialOf } from '../productIcons';

export default function ProductIcon({ icon, name, size }: { icon: string | null; name: string; size: number }) {
  const src = iconSrc(icon);
  if (src) {
    return <img className="product-icon" src={src} alt="" width={size} height={size} loading="lazy" />;
  }
  return (
    <span className="product-icon product-icon-none" aria-hidden="true" style={{ width: size, height: size }}>
      {initialOf(name)}
    </span>
  );
}
