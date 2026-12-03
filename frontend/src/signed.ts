// ＋1・−2 や ＋300円・−1,200円 の形（棚卸しのズレ。2026-12-03）
import { yen } from './store';

// 0 は空
export function signedCount(n: number): string {
  return n > 0 ? `＋${n}` : n < 0 ? `−${-n}` : '';
}

export function signedYen(n: number): string {
  return n > 0 ? `＋${yen(n)}` : n < 0 ? `−${yen(-n)}` : yen(0);
}
