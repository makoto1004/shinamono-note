// 日本時間の日付・月（API の区切りと同じ。2026-12-02 に SalesPage から移した）

// 今日（'2026-12-02'）
export function jstToday(): string {
  return new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date());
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
