// ロゴ「mise & しなものノート」。ブログ mise & register と同じ形（軒先テントの線画＋飾り文字の &）にそろえる（画面設計 5-2）
export function AwningMark() {
  return (
    <svg className="logo-mark" viewBox="0 0 32 32" aria-hidden="true" focusable="false">
      <g fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
        {/* テントの屋根とひだ */}
        <path d="M4 9h24l-2 6H6z" />
        <path d="M6 15c0 2 3.3 2 3.3 0 0 2 3.4 2 3.4 0 0 2 3.3 2 3.3 0 0 2 3.4 2 3.4 0 0 2 3.3 2 3.3 0 0 2 3.3 2 3.3 0" />
        <path d="M12 9l-.7 6 M20 9l.7 6" />
        {/* お店の入り口 */}
        <path d="M7 18v9h18v-9 M13 27v-6h6v6" />
      </g>
    </svg>
  );
}

export default function Logo({ large = false }: { large?: boolean }) {
  return (
    <span className={large ? 'logo logo-large' : 'logo'}>
      <AwningMark />
      <span className="logo-text">
        <span className="logo-mise">mise</span>
        <span className="logo-amp">&amp;</span>
        <span className="logo-name">しなものノート</span>
      </span>
    </span>
  );
}
