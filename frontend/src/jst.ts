// 日本時間の日付・月（API の区切りと同じ。2026-12-02 に SalesPage から移した）

// 今日（'2026-12-02'）
export function jstToday(): string {
  return new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date());
}

// 今日（日本時間）から days 日前（'2026-11-06'）。入出荷・棚卸しの日付の下限に使う（API は 31 日前まで）
export function jstDaysAgo(days: number): string {
  const [y, m, d] = jstToday().split('-').map(Number);
  const t = new Date(Date.UTC(y, m - 1, d - days));
  return t.toISOString().slice(0, 10);
}

// 今月（'2026-12'）
export function thisMonth(): string {
  return jstToday().slice(0, 7);
}

// '2026-03' → '2026年3月'
export function monthLabel(month: string): string {
  const [y, m] = month.split('-').map(Number);
  return `${y}年${m}月`;
}

// '2026-11-18' や '2026-11-18 18:30' → '11/18'（履歴・商品一覧の短い日付。#45 でまとめた）
export function shortDate(dateOrDateTime: string): string {
  const [, m, d] = dateOrDateTime.slice(0, 10).split('-');
  return `${Number(m)}/${Number(d)}`;
}
