// 棚卸しの途中の数の控え（2026-12-24）
// ログインの期限が切れて［ログインし直す］を押すと、Cognito の画面へ移ってページが読み直され、メモリの中の数が消える。
// そこで、数を入れるたびに sessionStorage（このタブの中だけ・タブを閉じると消える）に控え、戻ってきたら元に戻す。
// 控えるのは数・帳簿の数・メモだけ。通行証は今までどおりメモリの中だけ（auth.ts）。ログアウトしたら消す（store.tsx）
export type StocktakeDraft = {
  date: string;
  counts: Record<number, string>;
  bookAt: Record<number, number>;
  notes: Record<number, string>;
  stocktakeNote: string;
};

type StorageLike = Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;

export const DRAFT_KEY = 'stocktake_draft';
// 12 時間より古い控えは使わない（前の日の数をまちがえて確定しないように）
export const DRAFT_MAX_AGE_MS = 12 * 60 * 60 * 1000;

function hasCount(counts: Record<number, string>): boolean {
  return Object.values(counts).some((v) => v.trim() !== '');
}

// 数が 1 つも入っていなければ控えを消す
export function saveDraft(storage: StorageLike, draft: StocktakeDraft, now = Date.now()): void {
  if (!hasCount(draft.counts)) {
    storage.removeItem(DRAFT_KEY);
    return;
  }
  try {
    storage.setItem(DRAFT_KEY, JSON.stringify({ savedAt: now, draft }));
  } catch {
    // 保存の場所がいっぱいなどで控えられなくても、入力はそのまま続けられる
  }
}

export function clearDraft(storage: StorageLike): void {
  storage.removeItem(DRAFT_KEY);
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

// 今の一覧にある商品（販売中）の分だけを取り出す。値の形がちがうものは外す
function pick<T>(src: unknown, ids: Set<number>, ok: (v: unknown) => v is T): Record<number, T> {
  const out: Record<number, T> = {};
  if (!isRecord(src)) return out;
  for (const [k, v] of Object.entries(src)) {
    const id = Number(k);
    if (ids.has(id) && ok(v)) out[id] = v;
  }
  return out;
}

const isString = (v: unknown): v is string => typeof v === 'string';
const isNumber = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);

// 控えを読む。ない・読めない・古い・一覧の商品に当てはまる数がないときは null（読めない・古い控えは消す）
export function loadDraft(storage: StorageLike, activeIds: Set<number>, now = Date.now()): StocktakeDraft | null {
  const text = storage.getItem(DRAFT_KEY);
  if (text === null) return null;
  let saved: unknown;
  try {
    saved = JSON.parse(text);
  } catch {
    clearDraft(storage);
    return null;
  }
  const d = isRecord(saved) ? saved.draft : null;
  if (!isRecord(saved) || !isNumber(saved.savedAt) || !isRecord(d) || !isString(d.date) || !isRecord(d.counts)) {
    clearDraft(storage);
    return null;
  }
  if (now - saved.savedAt > DRAFT_MAX_AGE_MS) {
    clearDraft(storage);
    return null;
  }
  const counts = pick(d.counts, activeIds, isString);
  if (!hasCount(counts)) return null;
  return {
    date: d.date,
    counts,
    bookAt: pick(d.bookAt, activeIds, isNumber),
    notes: pick(d.notes, activeIds, isString),
    stocktakeNote: isString(d.stocktakeNote) ? d.stocktakeNote : '',
  };
}
