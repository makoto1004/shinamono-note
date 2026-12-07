// 手描きの挿絵（ブログと同じタッチ。画面設計 5-2）と、記録できたときの一言
import type { ReactNode } from 'react';

// 何もないとき（商品 0 件・記録 0 件・当てはまる商品がない）
export function EmptyState({ children }: { children: ReactNode }) {
  return (
    <div className="empty-state">
      <img src="/illust/empty.webp" alt="" width={320} height={180} loading="lazy" />
      <p className="empty">{children}</p>
    </div>
  );
}

// 記録できたときのお知らせ（小さな絵つき）
export function Flash({ children }: { children: ReactNode }) {
  return (
    <p className="flash" role="status">
      <img src="/illust/done.webp" alt="" width={44} height={44} />
      <span>{children}</span>
    </p>
  );
}

// 記録できたときの一言。毎回同じ文にし、ふざけすぎない
export function cheer(kind: 'in' | 'out' | 'damage'): string {
  if (kind === 'damage') return '記録しておけば、あとで原因を振り返れます。';
  return kind === 'in' ? '棚がにぎやかになりますね。' : '今日もおつかれさまでした。';
}
