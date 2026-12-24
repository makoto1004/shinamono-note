// まとめて入出荷の途中の控え（2026-12-24）
// ログインの期限が切れて［ログインし直す］を押すと、Cognito の画面へ移ってページが読み直され、追加した商品と数が消える。
// そこで、入れるたびに sessionStorage（このタブの中だけ・タブを閉じると消える）に控え、戻ってきたら元に戻す。
// 控えるのは種類・日付・メモ・リストだけ。記録できたとき・ログアウトしたとき・ほかの画面へ移ったときに消す
// 考え方は棚卸しの控え（stocktakeDraft.ts）と同じ
import type { MoveKind } from './store';

export type BulkMoveDraftRow = { productId: number; quantityText: string };

export type BulkMoveDraft = {
  kind: MoveKind | null;
  date: string;
  note: string;
  list: BulkMoveDraftRow[];
};

type StorageLike = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;

export const BULK_DRAFT_KEY = 'bulk_move_draft';
// 12 時間より古い控えは使わない（前の日のリストをまちがえて記録しないように）
export const BULK_DRAFT_MAX_AGE_MS = 12 * 60 * 60 * 1000;

const KINDS: readonly MoveKind[] = ['in', 'out', 'damage'];

// リストが空なら控えを消す
export function saveBulkDraft(storage: StorageLike, draft: BulkMoveDraft, now = Date.now()): void {
  if (draft.list.length === 0) {
    storage.removeItem(BULK_DRAFT_KEY);
    return;
  }
  try {
    storage.setItem(BULK_DRAFT_KEY, JSON.stringify({ savedAt: now, draft }));
  } catch {
    // 保存の場所がいっぱいなどで控えられなくても、入力はそのまま続けられる
  }
}

export function clearBulkDraft(storage: StorageLike): void {
  storage.removeItem(BULK_DRAFT_KEY);
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const isString = (v: unknown): v is string => typeof v === 'string';
const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);
const isKind = (v: unknown): v is MoveKind => KINDS.includes(v as MoveKind);

// 今の一覧にある商品（販売中）の行だけを、追加した順のまま取り出す。形のちがう行・同じ商品の 2 つ目は外す
function pickRows(src: unknown[], ids: Set<number>): BulkMoveDraftRow[] {
  const out: BulkMoveDraftRow[] = [];
  for (const r of src) {
    if (!isRecord(r) || !isNumber(r.productId) || !isString(r.quantityText)) continue;
    if (!ids.has(r.productId) || out.some((x) => x.productId === r.productId)) continue;
    out.push({ productId: r.productId, quantityText: r.quantityText });
  }
  return out;
}

// 控えを読む。ない・読めない・古い・一覧の商品に当てはまる行がないときは null（読めない・古い控えは消す）
export function loadBulkDraft(storage: StorageLike, activeIds: Set<number>, now = Date.now()): BulkMoveDraft | null {
  const text = storage.getItem(BULK_DRAFT_KEY);
  if (text === null) return null;
  let saved: unknown;
  try {
    saved = JSON.parse(text);
  } catch {
    clearBulkDraft(storage);
    return null;
  }
  const d = isRecord(saved) ? saved.draft : null;
  if (!isRecord(saved) || !isNumber(saved.savedAt) || !isRecord(d) || !isString(d.date) || !Array.isArray(d.list)) {
    clearBulkDraft(storage);
    return null;
  }
  if (now - saved.savedAt > BULK_DRAFT_MAX_AGE_MS) {
    clearBulkDraft(storage);
    return null;
  }
  const list = pickRows(d.list, activeIds);
  if (list.length === 0) return null;
  return {
    // 知らない種類は「選んでいない」にする（反対の記録をしないように）
    kind: isKind(d.kind) ? d.kind : null,
    date: d.date,
    note: isString(d.note) ? d.note : '',
    list,
  };
}
