// 画面を操作して確かめる（画面設計書 2026-11-19 の見直し分 ＋ 2026-11-28 講師の指摘への対応）
// 使い方（stock-app で）：pwsh frontend/e2e/run.ps1
//   確かめ専用の DB（database/seed/e2e_data.sql の内容）と本物の API・Vite を起動してから、このファイルを動かす
// Playwright は PC に入っているもの（%APPDATA%\npm\node_modules\playwright）を使う
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { chromium } = require(`${process.env.APPDATA}/npm/node_modules/playwright`);
const BASE = process.env.E2E_BASE ?? 'http://localhost:5180';

let failed = 0;
function check(label, ok, detail = '') {
  console.log(`${ok ? 'OK  ' : 'NG  '}${label}${detail ? `（${detail}）` : ''}`);
  if (!ok) failed++;
}

// 画面の中で移動する（再読み込みするとログインが外れるため。ログインは Cognito を付けるまでの仮）
async function go(page, path) {
  await page.evaluate((p) => { history.pushState({}, '', p); dispatchEvent(new PopStateEvent('popstate')); }, path);
  await page.waitForTimeout(300);
}

// トップページのヘッダーの［ログイン］から入る（2026-11-28）
async function login(page) {
  await page.goto(`${BASE}/`);
  await page.getByRole('banner').getByRole('button', { name: 'ログイン', exact: true }).click();
  await page.waitForURL(`${BASE}/products`);
}

// まとめて出荷：探して追加し、数を入れる
async function addBulk(page, query, code, qty) {
  await page.locator('.bulk-search').fill(query);
  await page.locator('.bulk-candidate', { hasText: code }).getByRole('button').click();
  const row = page.locator('.bulk-list .bulk-row', { hasText: code });
  await row.locator('.bulk-qty').fill(String(qty));
}

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });

  // 0. トップページ（講師の指摘 1）：ヘッダーに［ログイン］、ログインしないと中の画面に入れない
  await page.goto(`${BASE}/`);
  check('トップに店名の看板', await page.getByRole('heading', { level: 1, name: 'mise & しなものノート' }).isVisible());
  check('ヘッダーに［ログイン］', await page.getByRole('banner').getByRole('button', { name: 'ログイン', exact: true }).isVisible());
  await page.goto(`${BASE}/history`);
  await page.waitForURL(`${BASE}/`);
  check('ログインしないで中の画面を開くとトップに戻る', page.url() === `${BASE}/`);
  await page.goto(`${BASE}/login`);
  await page.waitForURL(`${BASE}/`);
  check('前のログインの URL はトップに移る', page.url() === `${BASE}/`);
  await login(page);
  check('ログインすると商品一覧', page.url() === `${BASE}/products`);

  // 1. 一覧のタブの件数（初めのデータ）
  const tabText = async (name) => (await page.locator('.tabs button', { hasText: name }).innerText()).replace(/\s/g, '');
  check('タブ：すべて 5', (await tabText('すべて')) === 'すべて5');
  check('タブ：未発注 2', (await tabText('未発注')) === '未発注2');
  check('タブ：入荷待ち 1', (await tabText('入荷待ち')) === '入荷待ち1');

  // 2. CF-002（入荷待ち）を 5 個入荷 → 印が外れる（R9）。履歴に残ることと［履歴を見る］（講師の指摘 3）
  await go(page, '/moves/new?product=2');
  // 種類は最初は選ばれていない（#36）。選ばずに記録すると、種類の欄にエラー
  await page.getByRole('button', { name: '記録する', exact: true }).click();
  check('種類を選ばないと「どれかを選んでください」（入出荷）', await page.getByText('入荷・出荷（販売）・破損のどれかを選んでください').isVisible());
  check('「記録は履歴に残ります」と出る', await page.getByText('記録は履歴に残ります').isVisible());
  await page.getByRole('button', { name: '入荷', exact: true }).click();
  check('種類を選び直すと「入力を直してください」の帯が消える（入出荷）', (await page.locator('.error-summary').count()) === 0);
  await page.locator('#quantity').fill('5');
  await page.getByRole('button', { name: '記録する' }).click();
  const flash = await page.locator('.flash').innerText();
  check('入荷で「発注済みの印を外しました」', flash.includes('発注済みの印を外しました'), flash);
  await page.locator('.flash').getByRole('link', { name: '履歴を見る' }).click();
  check('［履歴を見る］でその商品の履歴が開く', page.url().endsWith('/history?product=2') && (await page.locator('.history-item.in').count()) === 1);
  await go(page, '/products');
  check('入荷待ちが 0 になる', (await tabText('入荷待ち')) === '入荷待ち0');

  // 3. 出荷で［＋］が在庫の数で止まる（GD-102 は在庫 7）
  await go(page, '/moves/new?product=5');
  await page.getByRole('button', { name: /出荷（販売）/ }).click();
  check('まだ記録していないのに種類を選んでも「入力を直してください」が出ない', (await page.locator('.error-summary').count()) === 0);
  await page.locator('#quantity').fill('6');
  const plus = page.getByRole('button', { name: '1 増やす' });
  await plus.click();
  check('［＋］で 7 になる', (await page.locator('#quantity').inputValue()) === '7');
  check('在庫 7 で［＋］が押せない', await plus.isDisabled());

  // 4. S7（講師の指摘 4）：全部は並ばない・探して追加・削除・空なら記録しない・1 行でも足りなければ記録しない
  await go(page, '/moves/bulk');
  check('探す前は商品が並ばない', (await page.locator('.bulk-candidate').count()) === 0);
  await page.getByRole('button', { name: '確かめる' }).click();
  check('種類を選ばないと「どれかを選んでください」（まとめて）', await page.getByText('入荷・出荷（販売）・破損のどれかを選んでください').isVisible());
  check('まとめての種類のボタンの並びが入出荷と同じ', (await page.locator('.segmented button').allInnerTexts()).join('/') === '入荷/出荷（販売）/破損');
  await page.getByRole('button', { name: '出荷（販売）', exact: true }).click();
  await page.getByRole('button', { name: '確かめる' }).click();
  check('リストが空なら「記録する商品を追加してください」', await page.getByText('記録する商品を追加してください').isVisible());
  await addBulk(page, 'ブレンド', 'CF-001', 3);
  check('追加した商品は「追加済み」', await page.locator('.bulk-candidate', { hasText: 'CF-001' }).getByRole('button', { name: /追加済み/ }).isDisabled());
  await addBulk(page, 'ほうじ', 'TE-010', 99);
  await addBulk(page, 'フィルター', 'GD-102', 1);
  await page.locator('.bulk-list .bulk-row', { hasText: 'GD-102' }).getByRole('button', { name: /削除/ }).click();
  check('［削除］でリストから消える', (await page.locator('.bulk-list .bulk-row').count()) === 2);
  // 4b. 控え（2026-12-24）：再読み込みしてログインし直しても、種類・リスト・数が戻る（ログイン切れで［ログインし直す］を押したときと同じ形）
  await page.reload();
  await login(page);
  await go(page, '/moves/bulk');
  check('ログインし直すと「前に入れた 2 件の商品を元に戻しました」', await page.getByText('前に入れた 2 件の商品を元に戻しました').isVisible());
  check('戻したリストは 2 行・数もそのまま（TE-010 は 99）', (await page.locator('.bulk-list .bulk-row').count()) === 2 && (await page.locator('.bulk-list .bulk-row', { hasText: 'TE-010' }).locator('.bulk-qty').inputValue()) === '99');
  check('種類も戻る（出荷（販売））', (await page.getByRole('button', { name: '出荷（販売）', exact: true }).getAttribute('aria-pressed')) === 'true');
  await page.getByRole('button', { name: '確かめる' }).click();
  check('足りない行にエラー', (await page.locator('.bulk-row.has-error').count()) === 1);
  await go(page, '/history?product=1');
  check('エラーのときは記録されない', (await page.locator('.history-item.out').count()) === 1);

  // 4c. 控え（2026-12-25）：ログインし直したあと商品の読み込みが 401 で失敗しても、控えを空で上書きしない
  //    （商品が 0 件のまま画面を開くと、戻せる商品がなく「数が空」として控えを消していた。棚卸し・まとめての両方）
  await page.evaluate(() => {
    const now = Date.now();
    sessionStorage.setItem('stocktake_draft', JSON.stringify({ savedAt: now, draft: { date: '2026-12-25', counts: { 1: '5' }, bookAt: {}, notes: {}, stocktakeNote: '' } }));
    sessionStorage.setItem('bulk_move_draft', JSON.stringify({ savedAt: now, draft: { kind: 'out', date: '2026-12-25', note: '', list: [{ productId: 1, quantityText: '2' }] } }));
  });
  const isProductList = (url, request) => request.method() === 'GET' && new URL(url).pathname === '/api/products';
  const failProducts = (route) => (isProductList(route.request().url(), route.request()) ? route.fulfill({ status: 401, contentType: 'application/json', body: '{}' }) : route.continue());
  await page.route('**/api/products**', failProducts);
  await page.reload();
  await login(page);
  await go(page, '/stocktake');
  await page.waitForTimeout(500);
  check('商品の読み込みが 401 でも、棚卸しの控えは残る', (await page.evaluate(() => sessionStorage.getItem('stocktake_draft'))) !== null);
  await go(page, '/moves/bulk');
  await page.waitForTimeout(500);
  check('商品の読み込みが 401 でも、まとめての控えは残る', (await page.evaluate(() => sessionStorage.getItem('bulk_move_draft'))) !== null);
  await page.unroute('**/api/products**', failProducts);
  await page.evaluate(() => { sessionStorage.removeItem('stocktake_draft'); sessionStorage.removeItem('bulk_move_draft'); });
  await page.reload();
  await login(page);

  // 5. S7：2 行を記録 → 一覧にお知らせ、在庫が減る
  await go(page, '/moves/bulk');
  check('ほかの画面へ移ったあとは控えが消え、リストは空・お知らせも出ない', (await page.locator('.bulk-list .bulk-row').count()) === 0 && (await page.getByText('元に戻しました').count()) === 0);
  await page.getByRole('button', { name: '出荷（販売）', exact: true }).click();
  await addBulk(page, 'CF-001', 'CF-001', 3);
  await addBulk(page, 'TE-010', 'TE-010', 2);
  await page.getByRole('button', { name: '確かめる' }).click();
  check('確認の画面に 2 行', (await page.locator('.confirm-list li').count()) === 2);
  await page.getByRole('button', { name: 'まとめて記録する' }).click();
  await page.waitForURL(`${BASE}/products`);
  const flash2 = await page.locator('.flash').innerText();
  check('「2 件の出荷（販売）を記録しました」', flash2.includes('2 件の出荷（販売）を記録しました'), flash2);
  check('記録できたら控えが消える', (await page.evaluate(() => sessionStorage.getItem('bulk_move_draft'))) === null);
  const cf001 = page.locator('.product', { hasText: 'CF-001' }).locator('.stock-number');
  check('CF-001 の在庫が 21', (await cf001.innerText()) === '21');

  // 5b. S5 の破損と日付（講師の指摘 3 回目 ②④）：日付の初めは今日（日本時間）。破損は在庫だけ減らす
  const jstToday = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date());
  await go(page, '/moves/new?product=3');
  check('日付の初めは今日', (await page.locator('#move-date').inputValue()) === jstToday, await page.locator('#move-date').inputValue());
  check('未来の日は選べない（max が今日）', (await page.locator('#move-date').getAttribute('max')) === jstToday);
  const min31 = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date(Date.now() - 31 * 24 * 60 * 60 * 1000));
  check('31 日より前は選べない（min が 31 日前）', (await page.locator('#move-date').getAttribute('min')) === min31, String(await page.locator('#move-date').getAttribute('min')));
  await page.getByRole('button', { name: '破損', exact: true }).click();
  check('破損を選ぶと「売上には入りません」', await page.getByText('売上には入りません', { exact: false }).first().isVisible());
  await page.locator('#quantity').fill('2');
  await page.locator('#note').fill('試食');
  await page.getByRole('button', { name: '記録する' }).click();
  const flashD = await page.locator('.flash').innerText();
  check('「破損を記録しました」', flashD.includes('破損を記録しました'), flashD);
  await go(page, '/products');
  check('破損で TE-010 の在庫が 13 → 11', (await page.locator('.product', { hasText: 'TE-010' }).locator('.stock-number').innerText()) === '11');

  // 5c. S7 でまとめて入荷（講師の指摘 3 回目 ⑤）：追加・削除して記録 → 在庫が増え、入荷待ちの印が外れる
  await page.locator('.product', { hasText: 'GD-102' }).getByRole('button', { name: '発注済みにする' }).click();
  check('発注済みにすると下に知らせが出る（#39）', await page.locator('.toast').filter({ hasText: '発注済みにしました' }).waitFor({ timeout: 5000 }).then(() => true, () => false));
  await page.locator('.product', { hasText: 'GD-102' }).locator('.badge.waiting').waitFor();
  await go(page, '/moves/bulk');
  await page.getByRole('button', { name: '入荷', exact: true }).click();
  check('入荷を選ぶと見出しが「入荷するリスト」', await page.getByRole('heading', { name: /入荷するリスト/ }).isVisible());
  await addBulk(page, 'GD-102', 'GD-102', 3);
  await addBulk(page, 'TE-010', 'TE-010', 1);
  await page.locator('.bulk-list .bulk-row', { hasText: 'TE-010' }).getByRole('button', { name: /削除/ }).click();
  await page.getByRole('button', { name: '確かめる' }).click();
  check('確認の画面は「入荷の内容を確かめる」・1 行', await page.getByRole('heading', { name: '入荷の内容を確かめる' }).isVisible() && (await page.locator('.confirm-list li').count()) === 1);
  check('入荷待ちの印が外れると知らせる', await page.getByText('発注済みの印が外れます').isVisible());
  await page.getByRole('button', { name: 'まとめて記録する' }).click();
  await page.waitForURL(`${BASE}/products`);
  check('「1 件の入荷を記録しました」', (await page.locator('.flash').innerText()).includes('1 件の入荷を記録しました'));
  const gd102 = page.locator('.product', { hasText: 'GD-102' });
  check('まとめて入荷で GD-102 の在庫が 7 → 10・印が外れる', (await gd102.locator('.stock-number').innerText()) === '10' && (await gd102.locator('.badge.waiting').count()) === 0);

  // 5d. S7 でまとめて破損：在庫が減る（GD-102 を 7 に戻す）
  await go(page, '/moves/bulk');
  await page.getByRole('button', { name: '破損', exact: true }).click();
  check('破損のメモの初めは「破損分」', (await page.locator('#note').inputValue()).endsWith('破損分'));
  await addBulk(page, 'GD-102', 'GD-102', 3);
  await page.getByRole('button', { name: '確かめる' }).click();
  check('確認の画面に「売上には入れません」', await page.getByText('売上には入れません').isVisible());
  await page.getByRole('button', { name: 'まとめて記録する' }).click();
  await page.waitForURL(`${BASE}/products`);
  check('「1 件の破損を記録しました」・GD-102 の在庫が 7', (await page.locator('.flash').innerText()).includes('1 件の破損を記録しました') && (await page.locator('.product', { hasText: 'GD-102' }).locator('.stock-number').innerText()) === '7');
  // 5e. 在庫なし（講師の指摘 3 回目 ⑥）：GD-101 は在庫 0。「残り少ない」ではなく「在庫なし」。まとめの行に件数
  const gd101 = page.locator('.product', { hasText: 'GD-101' });
  check('在庫 0 に「在庫なし」があり「残り少ない」がない', (await gd101.locator('.badge.empty-stock', { hasText: '在庫なし' }).count()) === 1 && (await gd101.locator('.badge.low').count()) === 0);
  check('まとめの行に「在庫なし 1 件」', (await page.locator('.summary-line').innerText()).includes('在庫なし 1 件'));
  check('在庫あり・発注点以下は「残り少ない」のまま', (await page.locator('.product', { hasText: 'GD-102' }).locator('.badge.low').count()) === 1);
  await gd101.getByRole('button', { name: '発注済みにする' }).click();
  await gd101.locator('.badge.waiting').waitFor();
  check('在庫 0 で発注済みなら「在庫なし」と「入荷待ち」', (await gd101.locator('.badge.empty-stock').count()) === 1 && (await gd101.locator('.badge.waiting').count()) === 1);
  page.once('dialog', (d) => d.accept());
  await gd101.getByRole('button', { name: '発注を取り消す' }).click();
  await gd101.locator('.badge.waiting').waitFor({ state: 'detached' });

  // 5f. 履歴（講師の指摘 3 回目 ②④）：破損の印、前の日の分はその日の見出しの下
  await go(page, '/history?product=3');
  const dmg = page.locator('.history-item.damage');
  check('履歴に「破損」の行（−2）', (await dmg.count()) === 1 && (await dmg.innerText()).includes('破損') && (await dmg.innerText()).includes('−2'));
  const yday = new Date(Date.now() - 24 * 60 * 60 * 1000);
  const ydayIso = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo', year: 'numeric', month: '2-digit', day: '2-digit' }).format(yday);
  const [, ym, yd] = ydayIso.split('-').map(Number);
  await go(page, '/moves/new?product=3');
  await page.getByRole('button', { name: '入荷', exact: true }).click();
  await page.locator('#move-date').fill(ydayIso);
  await page.locator('#quantity').fill('1');
  await page.getByRole('button', { name: '記録する' }).click();
  await page.locator('.flash').waitFor();
  await go(page, '/history?product=3');
  const ydaySection = page.locator('section.day', { has: page.locator('.day-head', { hasText: `${ym}月${yd}日` }) });
  check('前の日の分は、その日の見出しの下（「…に記録」を添える）', (await ydaySection.locator('.history-item.in', { hasText: 'に記録' }).count()) === 1);

  // 5g. 訂正で破損 → 販売（GD-102 のまとめて破損 3 を、出荷（販売）に直す）
  await go(page, '/history?product=5');
  await page.locator('.history-item.damage').getByRole('link', { name: '訂正' }).click();
  check('破損の訂正は種類の初めが「破損」', (await page.getByRole('button', { name: '破損', exact: true }).getAttribute('aria-pressed')) === 'true');
  await page.getByRole('button', { name: '出荷（販売）', exact: true }).click();
  await page.getByRole('button', { name: '訂正する' }).click();
  await page.waitForURL(/\/history\?product=5/);
  await page.locator('.history-item.damage .badge.fixed').waitFor({ timeout: 15000 }).catch(() => {});
  check('破損を販売に直せる', (await page.locator('.history-item.out', { hasText: '訂正後' }).count()) === 1 && (await page.locator('.history-item.damage .badge.fixed').count()) === 1);
  // 6. 訂正（講師の指摘 5）：S8 で正しい数を入れる → 取り消し＋訂正後、もとは訂正済みで残る
  await go(page, '/history?product=4'); // GD-101：11/11 に 5 個出荷（在庫 0）
  await page.getByRole('link', { name: '訂正' }).first().click();
  check('訂正の画面が開く', page.url().endsWith('/history/7/correct'));
  check('開いただけでは赤字のエラーが出ない（#37）', (await page.locator('form .error').count()) === 0 && await page.getByText('どれかを変えるか、「取り消すだけ」を選ぶと記録できます').isVisible());
  check('正しい内容の数の初めはもとと同じ 5', (await page.locator('#quantity').inputValue()) === '5');
  check('もとと同じなら［訂正する］が押せない', await page.getByRole('button', { name: '訂正する' }).isDisabled());
  await page.locator('#quantity').fill('3');
  const preview = await page.locator('.correct-preview').innerText();
  check('「この内容で記録されます」に取り消しと訂正後', preview.includes('入荷 5（取り消し）') && preview.includes('出荷 3（訂正後）') && preview.includes('在庫 5 → 2'), preview);
  await page.getByRole('button', { name: '訂正する' }).click();
  await page.waitForURL(/\/history\?product=4/);
  check('「訂正しました」と出る', (await page.locator('.flash').innerText()).includes('訂正しました'));
  check('もとの記録が「訂正済み」', (await page.locator('.badge.fixed').count()) === 1);
  check('「訂正の取り消し」と「訂正後」の印', (await page.getByText('訂正の取り消し').count()) === 1 && (await page.locator('.badge.fix', { hasText: '訂正後' }).count()) === 1);
  check('訂正後の記録にだけ［訂正］が残る', (await page.getByRole('link', { name: '訂正' }).count()) === 1);
  // 6b. 訂正済みの記録の URL をもう一度開くと、訂正できないと出る
  await go(page, '/history/7/correct');
  check('訂正済みの記録は「訂正できません」と出る', await page.getByText('この記録は訂正できません').isVisible());

  // 6b2. 商品の間違い：CF-002 の 11/12 の出荷 6 を、TE-010 の出荷に直す
  await go(page, '/history/4/correct');
  await page.locator('#product').selectOption('3');
  await page.getByRole('button', { name: '訂正する' }).click();
  await page.waitForURL(/\/history\?product=2/);
  await go(page, '/history?product=3');
  check('別の商品に「訂正後」の記録', (await page.locator('.badge.fix', { hasText: '訂正後' }).count()) === 1);

  // 6b3. 入荷のあと少し売れても、入荷の数を直せる（点検の指摘 2）。TE-010 に入荷 10 → 出荷 3 → 入荷を 8 に直す
  await go(page, '/moves/new?product=3');
  await page.getByRole('button', { name: '入荷', exact: true }).click();
  await page.locator('#quantity').fill('10');
  await page.getByRole('button', { name: '記録する' }).click();
  await page.locator('.flash').waitFor();
  // 記録したあとは商品が空に戻る（続けて入れるため）ので、選び直す
  await page.locator('#product').selectOption('3');
  await page.getByRole('button', { name: /出荷（販売）/ }).click();
  await page.locator('#quantity').fill('3');
  await page.getByRole('button', { name: '記録する' }).click();
  await page.locator('.flash').waitFor();
  await go(page, '/history?product=3');
  await page.locator('.history-item.in', { hasText: '+10' }).or(page.locator('.history-item.in', { hasText: '＋10' })).first().getByRole('link', { name: '訂正' }).click();
  await page.locator('#quantity').fill('8');
  check('売れたあとでも入荷の訂正が押せる', !(await page.getByRole('button', { name: '訂正する' }).isDisabled()), await page.locator('.correct-preview').innerText());
  await page.getByRole('button', { name: '訂正する' }).click();
  await page.waitForURL(/\/history\?product=3/);
  check('入荷の数を直せた', (await page.locator('.flash').innerText()).includes('訂正しました'));

  // 6c. 入荷待ちの商品の出荷を「取り消すだけ」で訂正しても、発注済みの印は外れない（R9）。GD-102 は在庫 7・発注点 7
  await go(page, '/products');
  await page.locator('.product', { hasText: 'GD-102' }).getByRole('button', { name: '発注済みにする' }).click();
  await go(page, '/moves/new?product=5');
  await page.getByRole('button', { name: /出荷（販売）/ }).click();
  await page.locator('#quantity').fill('1');
  await page.getByRole('button', { name: '記録する' }).click();
  await go(page, '/history?product=5');
  await page.getByRole('link', { name: '訂正' }).first().click();
  await page.getByLabel('記録そのものが間違い（取り消すだけ）').check();
  await page.getByRole('button', { name: '訂正する' }).click();
  await page.waitForURL(/\/history\?product=5/);
  await go(page, '/products');
  check('訂正の入荷では印が外れない', (await page.locator('.product', { hasText: 'GD-102' }).locator('.badge.waiting').count()) === 1);

  // 6c2. 編集画面：発注済みにする → 発注を取り消す（講師の指摘 2）。取り消した日が出る
  page.on('dialog', (d) => d.accept());
  await go(page, '/products/3/edit');
  await page.getByRole('button', { name: '発注済みにする' }).click();
  check('編集画面で印を付けると「発注済み」と出る', await page.locator('.order-row').getByText('発注済み').isVisible());
  await page.getByRole('button', { name: '発注を取り消す' }).click();
  await page.locator('.order-canceled').waitFor();
  check('「発注を取り消しました」と出る', (await page.locator('.order-canceled').innerText()).includes('に発注を取り消しました'));
  check('「印を外す」という言葉はもうない', (await page.getByText('印を外す').count()) === 0);
  // 6c3. 訂正がある日の合計に「（訂正を含む）」と出る
  await go(page, '/history');
  check('訂正がある日に「（訂正を含む）」', (await page.locator('.sum-note').count()) >= 1);

  // 6d. ［記録する］の二度押しで「保存はしていません」が出ない
  await go(page, '/moves/new?product=1');
  await page.getByRole('button', { name: '入荷', exact: true }).click();
  await page.getByRole('button', { name: '記録する' }).dblclick();
  await page.locator('.flash, [role="status"]').first().waitFor().catch(() => {});
  check('二度押しでエラーが出ない', (await page.locator('.error-summary').count()) === 0);
  await go(page, '/history?product=1');
  check('二度押しでも記録は 1 件だけ', (await page.locator('.history-item.in').count()) === 1);

  // 6e. 売上・粗利（講師の指摘 6）。売れた時の値段で数える（講師の指摘 3 回目 ①）
  // CF-001 の売値はもともと 1404。売れたあとで 1500 に上げても、今月の売上は変わらない
  await go(page, '/products/1/edit');
  await page.locator('#salePrice').fill('1500');
  await page.getByRole('button', { name: '保存する' }).click();
  await page.waitForURL(`${BASE}/products`);
  await go(page, '/sales');
  // 今月（見本の出荷もまとめて出荷も今月に入る。今日の日付に左右されない）
  // SQL の見本と同じ日本時間で今月を決める
  const ymd = Object.fromEntries(
    new Intl.DateTimeFormat('ja-JP', { timeZone: 'Asia/Tokyo', year: 'numeric', month: 'numeric' }).formatToParts(new Date()).map((p) => [p.type, p.value]),
  );
  const thisMonth = `${ymd.year}年${ymd.month}月`;
  for (let i = 0; i < 36 && !(await page.locator('.month-label').innerText()).includes(thisMonth); i++) {
    await page.getByRole('button', { name: '前の月' }).click();
    await page.waitForTimeout(200);
  }
  await page.locator('.sales-table').waitFor();
  // CF-001：見本の 6 個＋まとめて出荷の 3 個＝9 個、売上 9 × 1404 ＝ 12,636 円（今の売値 1500 ではない）、原価 9 × 780 ＝ 7,020 円
  const row = page.locator('.sales-table tbody tr', { hasText: 'CF-001' });
  const rowText = (await row.innerText()).replace(/\s/g, '');
  check('値段を変えても売れた時の値段で 9 個・12,636 円・粗利 5,616 円', rowText.includes('12,636円') && rowText.includes('5,616円'), rowText);
  check('「売れた時の値段で計算します」と書いてある', await page.getByText('売れた時の値段で計算します', { exact: false }).isVisible());
  check('売れた時に売値がなかった記録の注記', await page.getByText(/売値が入っていなかった記録を含む商品が \d+ 件/).isVisible());
  check('次の月（未来）へ進める', !(await page.getByRole('button', { name: '次の月' }).isDisabled()) || (await page.locator('.month-label').innerText()).includes(thisMonth));
  // 見本の出荷（2026 年 10 月以降）より前の月まで戻る。何年後に動かしても、見本のある月に当たらない
  for (let i = 0; i < 240 && !(await page.locator('.month-label').innerText()).includes('2026年8月'); i++) {
    await page.getByRole('button', { name: '前の月' }).click();
  }
  await page.getByText('この月の出荷はまだありません').waitFor();
  check('出荷のない月は「この月の出荷はまだありません」', true);

  // 6e2. 書き込みが 401（ログインの期限切れ）：移らず、入力を残したまま［ログインし直す］が出る
  await go(page, '/products/new');
  await page.locator('#name').fill('期限切れの確かめ');
  await page.locator('#code').fill('ZZ-401');
  await page.locator('#stock').fill('1');
  await page.locator('#reorderPoint').fill('1');
  await page.route('**/api/products', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 401, contentType: 'application/json', body: '{}' }) : route.continue()));
  await page.getByRole('button', { name: '登録する' }).click();
  await page.getByRole('button', { name: 'ログインし直す' }).waitFor();
  check('401 で［ログインし直す］が出る', true);
  check('401 のお知らせの文', await page.getByText('ログインの期限が切れました。もう一度ログインしてください').first().isVisible());
  check('401 でも画面は移らず、入力が残る', page.url() === `${BASE}/products/new` && (await page.locator('#name').inputValue()) === '期限切れの確かめ');
  await page.unroute('**/api/products');
  await page.getByRole('button', { name: 'ログインし直す' }).click();
  await page.getByRole('button', { name: 'ログインし直す' }).waitFor({ state: 'detached' });
  check('［ログインし直す］で読み直され、知らせが消える', (await page.locator('.error-summary').count()) === 0 || !(await page.getByRole('button', { name: 'ログインし直す' }).isVisible()));

  // 6f. 登録・編集・販売終了・再開が、API を通して保存される
  const item =(text) => page.locator('.product', { hasText: text });
  await go(page, '/products/new');
  await page.locator('#name').fill('深煎りコーヒー豆 200g');
  check('商品名・商品コード・仕入れ先の文字数の上限（100・32・100）', (await page.locator('#name').getAttribute('maxlength')) === '100' && (await page.locator('#code').getAttribute('maxlength')) === '32' && (await page.locator('#supplier').getAttribute('maxlength')) === '100');
  await page.locator('#reorderPoint').fill('1000000');
  await page.locator('#name').fill('深煎りコーヒー豆 200g');
  await page.getByRole('button', { name: '登録する' }).click();
  check('発注点が 999,999 を超えると欄の下にエラー', (await page.locator('#reorderPoint-error').innerText()).includes('999,999'));
  await page.locator('#code').fill('CF-001');
  await page.locator('#stock').fill('１，２３４');
  await page.locator('#reorderPoint').fill('5');
  await page.getByRole('button', { name: '登録する' }).click();
  check('同じ商品コードは登録できない', await page.locator('#code-error').isVisible());
  await page.locator('#code').fill('CF-003');
  await page.locator('#salePrice').fill('千円');
  await page.getByRole('button', { name: '登録する' }).click();
  check('売値が数でなければエラー', await page.locator('#salePrice-error').isVisible());
  await page.locator('#salePrice').fill('1,800');
  await page.getByRole('button', { name: '登録する' }).click();
  await item('CF-003').waitFor();
  check('登録すると一覧に出る（全角とカンマの数も読む）', (await item('CF-003').locator('.stock-number').innerText()) === '1234');
  await item('CF-003').locator('.name').click();
  check('売値が保存されている', (await page.locator('#salePrice').inputValue()) === '1800');
  await page.locator('#name').fill('深煎りコーヒー豆 300g');
  await page.locator('#costPrice').fill('900');
  await page.getByRole('button', { name: '保存する' }).click();
  await item('300g').waitFor();
  check('編集が一覧に出る', (await item('CF-003').innerText()).includes('深煎りコーヒー豆 300g'));
  await item('CF-003').locator('.name').click();
  await page.getByRole('button', { name: '販売終了にする' }).click();
  await page.getByText('を販売終了にしました').waitFor();
  check('販売終了にすると一覧から隠れる', (await item('CF-003').count()) === 0);
  await page.getByLabel('販売終了も表示').check();
  await item('CF-003').locator('.name').click();
  await page.getByRole('button', { name: '販売を再開する' }).click();
  await page.getByText('の販売を再開しました').waitFor();
  check('再開すると一覧に戻る', (await item('CF-003').count()) === 1);

  // 6f2. 商品の絵（2026-12-05）：登録で選ぶ → 一覧の行の左に出る。「絵なし」に戻すと名前の 1 文字の丸。キーボードでも選べる
  await go(page, '/products/new');
  await page.locator('#name').fill('バターサブレ');
  await page.locator('#code').fill('SW-001');
  await page.locator('#stock').fill('6');
  await page.locator('#reorderPoint').fill('2');
  await page.getByRole('radio', { name: '焼き菓子' }).check();
  await page.getByRole('button', { name: '登録する' }).click();
  await item('SW-001').waitFor();
  check('選んだ絵が一覧に出る', (await item('SW-001').locator('img.product-icon[src="/icons/products/sweets.webp"]').count()) === 1);
  await item('SW-001').locator('.name').click();
  check('編集の画面で選んだ絵が選ばれている', await page.getByRole('radio', { name: '焼き菓子' }).isChecked());
  await page.getByRole('radio', { name: '絵なし' }).check();
  await page.getByRole('button', { name: '保存する' }).click();
  await item('SW-001').waitFor();
  check('「絵なし」に戻すと絵が消える', (await item('SW-001').locator('img.product-icon').count()) === 0);
  check('絵なしは名前の 1 文字の丸', (await item('SW-001').locator('.product-icon-none').innerText()) === 'バ');
  await item('SW-001').locator('.name').click();
  await page.getByRole('radio', { name: '絵なし' }).focus();
  await page.keyboard.press('ArrowLeft');
  check('矢印キーで絵を選び直せる', await page.getByRole('radio', { name: '焼き菓子' }).isChecked());
  await page.getByRole('button', { name: '保存する' }).click();
  await item('SW-001').waitFor();
  check('キーボードで選んだ絵が保存される', (await item('SW-001').locator('img.product-icon[src="/icons/products/sweets.webp"]').count()) === 1);
  if (process.env.E2E_SHOTS) await page.screenshot({ path: `${process.env.E2E_SHOTS}/list-1280.png`, fullPage: true });

  // 6g. 再読み込みしてログインし直しても、データが残っている（データベースに保存されている）
  await login(page);
  await item('CF-003').waitFor();
  check('再読み込みしてもデータが残る', (await item('CF-003').innerText()).includes('300g') && (await item('CF-001').locator('.stock-number').innerText()) === '22');

  // 6g2. 履歴の［もっと見る］（2026-12-02）：最初の読み込みを 3 件だけに見せかけて、前の記録を読み足せるか
  const firstPage = (u) => u.pathname === '/api/stock-movements' && !u.searchParams.has('before_id');
  let allCount = 0;
  await page.route(firstPage, async (route) => {
    const res = await route.fetch();
    const j = await res.json();
    allCount = j.items.length;
    const items = j.items.slice(0, 3);
    await route.fulfill({ response: res, json: { ...j, items, next_before_id: items[2].id } });
  });
  await login(page);
  await go(page, '/history');
  // 重いときは読み込みが遅れるので、出るまで待ってから判定する（待たずに外すと「Route is already handled」になる。2026-12-03）
  await page.getByRole('button', { name: /もっと見る/ }).waitFor({ timeout: 15000 }).catch(() => {});
  check('前の記録があると［もっと見る］が出る', await page.getByRole('button', { name: /もっと見る/ }).isVisible());
  check('最初は 3 件だけ', (await page.locator('.history-item').count()) === 3);
  await page.unroute(firstPage);
  await page.getByRole('button', { name: /もっと見る/ }).click();
  await page.waitForTimeout(800);
  const afterMore = await page.locator('.history-item').count();
  check('［もっと見る］で前の記録が足され、全部そろう', afterMore === allCount && allCount > 3, `${afterMore}/${allCount}`);
  check('全部読んだら［もっと見る］が消える', (await page.getByRole('button', { name: /もっと見る/ }).count()) === 0);

  // 6g3. CSV の書き出し（2026-12-02）：3 つのボタンでファイルが保存され、名前と見出しの行が正しい
  const { readFile } = await import('node:fs/promises');
  const jstMonth = new Intl.DateTimeFormat('sv-SE', { timeZone: 'Asia/Tokyo', year: 'numeric', month: '2-digit' }).format(new Date()).slice(0, 7);
  const [cy, cm] = jstMonth.split('-').map(Number);
  const nowLabel = `${cy}年${cm}月`;
  async function saveCsv(buttonName) {
    const [dl] = await Promise.all([page.waitForEvent('download'), page.getByRole('button', { name: buttonName }).click()]);
    const text = await readFile(await dl.path(), 'utf8');
    return { name: dl.suggestedFilename(), text };
  }
  await go(page, '/products');
  const stockCsv = await saveCsv('在庫を CSV で書き出す');
  check('在庫の CSV のファイル名', /^在庫_\d{4}-\d{2}-\d{2}\.csv$/.test(stockCsv.name), stockCsv.name);
  check('在庫の CSV の見出し（BOM つき）', stockCsv.text.startsWith('﻿商品コード,商品名,在庫,'));
  check('在庫の CSV に販売終了も入る', stockCsv.text.includes('CF-003') && stockCsv.text.includes('\r\n'));
  await go(page, '/sales');
  const salesCsv = await saveCsv('この月を CSV で書き出す');
  check('売上の CSV のファイル名', salesCsv.name === `売上_${nowLabel}.csv`, salesCsv.name);
  check('売上の CSV の見出し', salesCsv.text.startsWith('﻿月,商品コード,商品名,販売数,'));
  await go(page, '/history');
  check('書き出す月は初め今月', (await page.getByLabel('書き出す月').inputValue()) === jstMonth);
  const moveCsv = await saveCsv('この月を CSV で書き出す');
  check('入出荷の CSV のファイル名', moveCsv.name === `入出荷_${nowLabel}.csv`, moveCsv.name);
  check('入出荷の CSV の見出しと今月の記録', moveCsv.text.startsWith('﻿記録した日時,営業日,種類,') && moveCsv.text.split('\r\n').length > 2);

  // 書き出しの途中でログインの期限が切れた（401）：移らず、理由と［ログインし直す］
  await go(page, '/products');
  await page.route('**/api/exports/products.csv', (route) => route.fulfill({ status: 401, contentType: 'application/json', body: '{}' }));
  await page.getByRole('button', { name: '在庫を CSV で書き出す' }).click();
  await page.getByRole('button', { name: 'ログインし直す' }).waitFor();
  check('書き出しが 401 なら［ログインし直す］が出る', true);
  check('書き出しが 401 でも画面は移らず、ボタンの近くに理由', page.url() === `${BASE}/products` && (await page.locator('.export-bar .error').innerText()).includes('ログインの期限が切れました'));
  check('書き出しが終わればボタンの文言が戻る', await page.getByRole('button', { name: '在庫を CSV で書き出す' }).isEnabled());
  await page.unroute('**/api/exports/products.csv');
  await page.getByRole('button', { name: 'ログインし直す' }).click();
  await page.getByRole('button', { name: 'ログインし直す' }).waitFor({ state: 'detached' });

  // 6g4. 棚卸し（S10・S11。2026-12-03）
  await page.getByRole('navigation').getByRole('link', { name: '棚卸し' }).click();
  await page.getByRole('heading', { name: '棚卸し', level: 1 }).waitFor();
  const stRows = page.locator('.stocktake-row');
  const stTotal = await stRows.count();
  check('棚卸し：販売中の商品が全部並ぶ', stTotal >= 5, `${stTotal}`);
  check('棚卸し：倉庫の絵が読み込まれる', await page.locator('img.stocktake-illust').evaluate((img) => img.complete && img.naturalWidth > 0));
  check('棚卸し：初めは「入れた数 0 / N」', (await page.locator('.stocktake-progress').innerText()).includes(`入れた数 0 / ${stTotal}`));
  await page.getByRole('button', { name: '確かめる' }).click();
  check('何も入れずに確かめると「数えた数を入れてください」', await page.getByText('数えた数を入れてください', { exact: true }).isVisible());

  const row1 = stRows.nth(0);
  const row2 = stRows.nth(1);
  const row1Name = await row1.locator('.stocktake-name').innerText();
  const row1Id = await row1.getAttribute('data-product-id');
  const book1 = Number(await row1.locator('.stocktake-book').innerText());
  const book2 = Number(await row2.locator('.stocktake-book').innerText());
  await row1.locator('input').fill(String(book1 - 1));
  await row2.locator('input').fill(String(book2));
  check('入れたそばにズレが出る', (await row1.locator('.stocktake-diff').innerText()).includes('−1'));
  check('「入れた数 2 / N」', (await page.locator('.stocktake-progress').innerText()).includes(`入れた数 2 / ${stTotal}`));

  // 離れるときの確認（キャンセルすると残る）
  let leaveMessage = '';
  // 前に付けた「ダイアログは OK」の処理を、この確認の間だけ外す
  page.removeAllListeners('dialog');
  page.once('dialog', (d) => { leaveMessage = d.message(); void d.dismiss(); });
  await page.getByRole('navigation').getByRole('link', { name: '履歴' }).click();
  await page.waitForTimeout(500);
  check('入れた数があるまま離れると確認が出る', leaveMessage === '入れた数は保存されていません。離れますか？', leaveMessage);
  check('キャンセルすると棚卸しの画面のまま・数が残る', page.url().endsWith('/stocktake') && (await row1.locator('input').inputValue()) === String(book1 - 1));
  page.on('dialog', (d) => d.accept());

  // 確かめる → 確認の画面
  await page.getByRole('button', { name: '確かめる' }).click();
  await page.getByText('ズレのある商品（1 件）').waitFor();
  check('確認の画面に数えていない商品の数', await page.getByText(`数えていない商品が ${stTotal - 2} 件あります（在庫は変えません）`).isVisible());

  // 帳簿が変わった（409）→ その行に知らせ、画面は移らない
  await page.route('**/api/stocktakes', (route) => (route.request().method() === 'POST'
    ? route.fulfill({ status: 409, contentType: 'application/json', body: JSON.stringify({ error: { code: 'STOCK_CHANGED', message: '数えている間に在庫が変わった商品があります。どれも記録していません', fields: { [row1Id]: String(book1 - 3) } } }) })
    : route.continue()));
  await page.getByRole('button', { name: '棚卸しを確定する' }).click();
  await page.getByText('在庫が変わりました。もう一度数えてください').waitFor();
  check('帳簿が変わったらその行に知らせが出る', true);
  check('帳簿が変わっても画面は棚卸しのまま', page.url().endsWith('/stocktake'));
  await page.unroute('**/api/stocktakes');

  // 401 → ［ログインし直す］
  await page.route('**/api/stocktakes', (route) => (route.request().method() === 'POST' ? route.fulfill({ status: 401, contentType: 'application/json', body: '{}' }) : route.continue()));
  await row1.locator('input').fill(String(book1 - 1));
  await page.getByRole('button', { name: '確かめる' }).click();
  await page.getByRole('button', { name: '棚卸しを確定する' }).click();
  await page.getByRole('button', { name: 'ログインし直す' }).waitFor();
  check('棚卸しの確定が 401 なら［ログインし直す］', page.url().endsWith('/stocktake'));
  await page.unroute('**/api/stocktakes');
  await page.getByRole('button', { name: 'ログインし直す' }).click();
  await page.getByRole('button', { name: 'ログインし直す' }).waitFor({ state: 'detached' });

  // 確定 → S11 の詳細（ログインし直すと読み込み直すので、入れた数はもう一度入れる）
  await stRows.first().waitFor();
  await row1.locator('input').fill(String(book1 - 1));
  await page.getByRole('button', { name: '確かめる' }).click();
  check('確かめの画面に棚卸しのメモ（200 文字まで）', (await page.locator('#stocktake-note').getAttribute('maxlength')) === '200');
  await page.locator('#stocktake-note').fill('月末の棚卸し');
  await page.getByRole('button', { name: '棚卸しを確定する' }).click();
  await page.getByText('棚卸しを記録しました').waitFor();
  check('確定すると棚卸しの記録（詳細）へ', /\/stocktakes\/\d+$/.test(page.url()), page.url());
  check('詳細に棚卸しのメモ', (await page.locator('.stocktake-note').innerText()).includes('月末の棚卸し'));
  await page.locator('.stocktake-line').first().waitFor({ timeout: 15000 }).catch(() => {});
  check('詳細にズレのあった商品', (await page.locator('.stocktake-line').count()) === 1 && (await page.locator('.stocktake-line').innerText()).includes(row1Name));
  await go(page, '/stocktakes');
  await page.locator('.stocktake-item').first().waitFor({ timeout: 15000 }).catch(() => {});
  check('棚卸しの記録の一覧に今の回', (await page.locator('.stocktake-item').count()) >= 1);
  await go(page, '/products');
  check('商品一覧の在庫が数えた数になる', (await page.locator('.product', { hasText: row1Name }).locator('.stock-number').innerText()) === String(book1 - 1));
  await go(page, '/history');
  const countItem = page.locator('.history-item.count').first();
  check('履歴に「棚卸し」の行', (await countItem.innerText()).includes('棚卸し') && (await countItem.innerText()).includes(`${book1} → ${book1 - 1}（−1）`));
  check('棚卸しの行に［訂正］がない', (await countItem.getByRole('link', { name: '訂正' }).count()) === 0);
  check('日の見出しに「（棚卸しを含む）」', await page.getByText('（棚卸しを含む）').first().isVisible());

  // 6g5. 棚卸しの最終点検の指摘（2026-12-03）：ほかの端末で在庫が動いたとき・販売終了になったとき
  // ほかの端末の操作は、画面を通さずに API を直接呼んでまねる
  const apiCall = (method, path, body) => page.evaluate(async ([m, p, b]) => {
    const r = await fetch(p, { method: m, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(b) });
    return r.status;
  }, [method, path, body]);
  const rowOf = (id) => page.locator(`.stocktake-row[data-product-id="${id}"]`);
  const bookOf = async (id) => Number(await rowOf(id).locator('.stocktake-book').innerText());
  const stockInList = async (id) => {
    const r = await page.evaluate(async () => (await (await fetch('/api/products?include_ended=true')).json()).items);
    return r.find((p) => p.id === id)?.stock;
  };

  // I-2：画面を開いたときに読み直す（ほかの端末の出荷が帳簿に入っている）
  await go(page, '/products');
  const allProducts = await page.evaluate(async () => (await (await fetch('/api/products')).json()).items);
  const movable = allProducts.filter((p) => p.status === 'active' && p.stock >= 3).sort((a, b) => a.code.localeCompare(b.code));
  const [pa, pb] = movable;
  const pc = allProducts.find((p) => p.status === 'active' && p.id !== pa.id && p.id !== pb.id);
  await apiCall('POST', '/api/stock-movements', { product_id: pa.id, kind: 'out', quantity: 1 });
  await page.getByRole('navigation').getByRole('link', { name: '棚卸し' }).click();
  await page.getByRole('heading', { name: '棚卸し', level: 1 }).waitFor();
  await page.waitForTimeout(800);
  check('棚卸しを開くと帳簿を読み直す（ほかの端末の出荷が入る）', (await bookOf(pa.id)) === pa.stock - 1, `${await bookOf(pa.id)} / ${pa.stock - 1}`);

  // I-1：A はズレあり、B はズレなしで入れる → ほかの端末で両方 1 個出荷 → 確定は 409
  const bookA = await bookOf(pa.id);
  const bookB = await bookOf(pb.id);
  await rowOf(pa.id).locator('input').fill(String(bookA - 1));
  await rowOf(pb.id).locator('input').fill(String(bookB));
  await apiCall('POST', '/api/stock-movements', { product_id: pa.id, kind: 'out', quantity: 1 });
  await apiCall('POST', '/api/stock-movements', { product_id: pb.id, kind: 'out', quantity: 1 });
  await page.getByRole('button', { name: '確かめる' }).click();
  await page.getByRole('button', { name: '棚卸しを確定する' }).click();
  await rowOf(pa.id).getByText('在庫が変わりました。もう一度数えてください').waitFor();
  check('409 のあと、ズレのなかった商品は数えたときの帳簿のまま（ズレなし）', (await bookOf(pb.id)) === bookB && (await rowOf(pb.id).locator('.stocktake-diff').innerText()) === '', `${await bookOf(pb.id)} / ${bookB}`);
  // A を数え直して確定 → B の在庫は（出荷のあとの）bookB − 1 のまま変わらない
  await rowOf(pa.id).locator('input').fill(String((await bookOf(pa.id)) - 1));
  await page.getByRole('button', { name: '確かめる' }).click();
  await page.getByRole('button', { name: '棚卸しを確定する' }).click();
  await page.getByText('棚卸しを記録しました').waitFor();
  check('ズレのなかった商品の在庫を、古い帳簿で書き換えない', (await stockInList(pb.id)) === bookB - 1, `${await stockInList(pb.id)} / ${bookB - 1}`);

  // I-3：数えている間に販売終了になった商品 → その商品を外して、もう一度確かめてもらう
  await page.getByRole('navigation').getByRole('link', { name: '棚卸し' }).click();
  await page.getByRole('heading', { name: '棚卸し', level: 1 }).waitFor();
  await page.waitForTimeout(800);
  const bookC = await bookOf(pc.id);
  await rowOf(pc.id).locator('input').fill(String(bookC + 1));
  await rowOf(pa.id).locator('input').fill(String(await bookOf(pa.id)));
  await apiCall('PATCH', `/api/products/${pc.id}/status`, { status: 'ended' });
  await page.getByRole('button', { name: '確かめる' }).click();
  await page.getByRole('button', { name: '棚卸しを確定する' }).click();
  await page.getByText('販売終了になった商品を一覧から外しました。もう一度確かめてください').waitFor({ timeout: 15000 }).catch(() => {});
  check('販売終了になった商品は、知らせて一覧から外す', (await page.getByText('販売終了になった商品を一覧から外しました。もう一度確かめてください').count()) === 1 && (await rowOf(pc.id).count()) === 0);
  check('外したあとも、ほかの商品の入れた数は残る', (await rowOf(pa.id).locator('input').inputValue()) === String(await bookOf(pa.id)));
  await page.getByRole('button', { name: '確かめる' }).click();
  await page.getByRole('button', { name: '棚卸しを確定する' }).click();
  await page.getByText('棚卸しを記録しました').waitFor({ timeout: 15000 }).catch(() => {});
  check('外したあとは確定できる', /\/stocktakes\/\d+$/.test(page.url()));
  await apiCall('PATCH', `/api/products/${pc.id}/status`, { status: 'active' }); // あとの確認のために戻す

  // 6g6. 棚卸しのズレの原因を AI に聞く（2026-12-04。e2e の API はにせものの AI：AI_FAKE=1）
  const apiJson = (method, path, body) => page.evaluate(async ([m, p, b]) => {
    const r = await fetch(p, { method: m, headers: { 'Content-Type': 'application/json' }, body: b === undefined ? undefined : JSON.stringify(b) });
    return { status: r.status, json: await r.json().catch(() => null) };
  }, [method, path, body]);
  // ズレのある回を API で作る（商品名は引数で決める）
  async function diffStocktake(name) {
    const p = await apiJson('POST', '/api/products', { code: `AI-${Date.now()}`, name, initial_stock: 10, reorder_point: 1, cost_price: 100 });
    const st = await apiJson('POST', '/api/stocktakes', { items: [{ product_id: p.json.id, book_stock: 10, counted: 8 }] });
    return st.json.id;
  }
  const aiBtn = () => page.getByRole('button', { name: /ズレの原因を AI に聞く/ });
  const stOk = await diffStocktake('AI確かめ豆 <script>window.__x=1</script>');
  await go(page, `/stocktakes/${stOk}`);
  await aiBtn().waitFor({ timeout: 15000 }).catch(() => {});
  check('AI：ボタンと送る旨の文', await aiBtn().isVisible() && await page.getByText('※ 商品名・数・メモを AI（Anthropic の Claude）に送ります').isVisible());
  check('AI：初めの残りの回数', await page.getByText('（この回あと 3 回・今月あと 20 回）').isVisible());
  const scriptsBefore = await page.evaluate(() => document.scripts.length);
  await aiBtn().click();
  await page.getByText(/AI の考え（.*に聞いた・候補です。決めるのはお店の人です）/).waitFor({ timeout: 30000 }).catch(() => {});
  check('AI：答えが出る', await page.getByText('出荷の記録漏れ').first().isVisible());
  check('AI：確かめることが出る', await page.getByText(/レジの日報と入出荷の記録を見比べてください/).first().isVisible());
  check('AI：残りの回数が減る', await page.getByText('（この回あと 2 回・今月あと 19 回）').isVisible());
  check('AI：答えの中の <script> は文字のまま', (await page.evaluate(() => document.scripts.length)) === scriptsBefore
    && (await page.evaluate(() => window.__x)) === undefined && await page.getByText(/<script>window.__x=1<\/script>/).first().isVisible());
  await aiBtn().click();
  await page.getByText('（この回あと 1 回・今月あと 18 回）').waitFor({ timeout: 30000 }).catch(() => {});
  check('AI：前の答えを見るのボタン', await page.getByRole('button', { name: '前の答えを見る（1）' }).isVisible());
  await aiBtn().click();
  await page.getByText('（この回あと 0 回・今月あと 17 回）').waitFor({ timeout: 30000 }).catch(() => {});
  check('AI：上限に達したらボタンを押せない', await aiBtn().isDisabled());

  // AI の失敗：文が出て、回数は減らない
  const stFail = await diffStocktake('AI失敗の豆');
  await go(page, `/stocktakes/${stFail}`);
  await aiBtn().waitFor({ timeout: 15000 }).catch(() => {});
  await aiBtn().click();
  await page.getByText('AI が答えられませんでした。少し待ってからもう一度押してください').waitFor({ timeout: 30000 }).catch(() => {});
  check('AI：失敗の文が出る', await page.getByText('AI が答えられませんでした。少し待ってからもう一度押してください').isVisible());
  check('AI：失敗では回数が減らない', await page.getByText('（この回あと 3 回・今月あと 17 回）').isVisible());

  // 401 → ［ログインし直す］
  await page.route('**/api/stocktakes/*/advice', (route) => route.fulfill({ status: 401, contentType: 'application/json', body: '{}' }));
  await aiBtn().click();
  await page.getByRole('button', { name: 'ログインし直す' }).waitFor({ timeout: 15000 }).catch(() => {});
  check('AI：401 なら［ログインし直す］', await page.getByRole('button', { name: 'ログインし直す' }).isVisible());
  await page.unroute('**/api/stocktakes/*/advice');
  await page.getByRole('button', { name: 'ログインし直す' }).click();
  await page.getByRole('button', { name: 'ログインし直す' }).waitFor({ state: 'detached' });

  // 6h. サーバーにつながらないとき、理由が出て、入力は消えない
  await go(page, '/products/new');
  // 画面のプログラム（/src/api/…）は止めず、API への通信だけを止める
  const isApi = (u) => u.pathname.startsWith('/api/');
  await page.route(isApi, (r) => r.abort());
  await page.locator('#name').fill('つながらない商品');
  await page.locator('#code').fill('NG-001');
  await page.locator('#stock').fill('1');
  await page.locator('#reorderPoint').fill('1');
  await page.getByRole('button', { name: '登録する' }).click();
  await page.getByText('サーバーにつながりません').first().waitFor();
  check('つながらないとき理由が出て、入力が残る', (await page.locator('#name').inputValue()) === 'つながらない商品');
  let alertText = '';
  page.removeAllListeners('dialog');
  page.on('dialog', (d) => { alertText = d.message(); void d.accept(); });
  await go(page, '/products/1/edit');
  await page.getByRole('button', { name: '発注済みにする' }).click();
  await page.waitForTimeout(500);
  check('発注済みにできなかったとき、理由が出る', alertText.includes('サーバーにつながりません'), alertText);
  await page.goto(`${BASE}/`);
  await page.getByRole('banner').getByRole('button', { name: 'ログイン', exact: true }).click();
  await page.getByText('サーバーにつながりません').first().waitFor();
  check('読み込めないとき「まだ商品がありません」と出さない', (await page.getByText('まだ商品がありません').count()) === 0);
  await page.unroute(isApi);
  await page.getByRole('button', { name: '読み直す' }).click();
  await item('CF-003').waitFor();
  check('［読み直す］で一覧が出る', (await item('CF-003').count()) === 1);
  await page.close();

  // 8. 発注書（2026-12-13）。ほかの確かめと混ざらないよう、ログインの前に API で新しい商品を入れて使う
  {
    const op = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    await op.goto(`${BASE}/`);
    const call = (method, path, body) => op.evaluate(async ([m, p, b]) => {
      const r = await fetch(p, { method: m, headers: { 'Content-Type': 'application/json' }, body: b === null ? undefined : JSON.stringify(b) });
      return { status: r.status, body: await r.json().catch(() => null) };
    }, [method, path, body ?? null]);
    const a = (await call('POST', '/api/products', { code: 'PO-001', name: '発注の試し 紙袋', initial_stock: 1, reorder_point: 5, supplier: 'e2e 紙工', usual_order_qty: 12 })).body;
    const b = (await call('POST', '/api/products', { code: 'PO-002', name: '発注の試し 紙ひも', initial_stock: 0, reorder_point: 3, supplier: 'e2e 紙工 ' })).body;
    const dialogs = [];
    op.on('dialog', (d) => { dialogs.push(d.message()); void d.accept(); });
    await login(op);

    // 読み込みが終わるまで待ってから数える
    const sheetLink = op.getByRole('link', { name: /件の発注書を作る/ });
    await sheetLink.first().waitFor({ timeout: 5000 }).catch(() => {});
    check('一覧に「発注書を作る」のリンク', (await sheetLink.count()) === 1, String(await sheetLink.count()));
    await go(op, '/orders');
    const options = await op.locator('#po-supplier option').allInnerTexts();
    check('空白だけ違う仕入れ先は 1 つにまとまる', options.includes('e2e 紙工（2 件）'), options.join('・'));
    await op.locator('#po-supplier').selectOption('e2e 紙工');
    const qty = (name) => op.getByLabel(`${name}の数`);
    const mail = () => op.locator('#po-mail').inputValue();
    check('いつもの発注数が数の欄に入る', (await qty('発注の試し 紙袋').inputValue()) === '12');
    check('いつもの発注数がない商品は空', (await qty('発注の試し 紙ひも').inputValue()) === '');
    const markButton = op.getByRole('button', { name: '選んだ商品を発注済みにする' });
    check('数が空なら発注済みにできない', await markButton.isDisabled());
    const faded = await markButton.evaluate((el) => Number(getComputedStyle(el).opacity));
    check('押せないボタンは薄い色になる', faded < 0.7, 'opacity ' + faded);
    check('数が空の行にエラー', (await op.locator('.po-error').count()) === 1);
    await qty('発注の試し 紙ひも').fill('30');
    let text = await mail();
    check('メールの宛名', text.startsWith('e2e 紙工 御中'), text.split('\n')[0]);
    check('メールに商品と数', text.includes('・発注の試し 紙袋（PO-001）12 個') && text.includes('・発注の試し 紙ひも（PO-002）30 個'));
    check('メールの最後にお店の名前', text.trimEnd().endsWith('みどりの小店'));
    await op.locator('.po-row', { hasText: '紙ひも' }).getByRole('checkbox').uncheck();
    check('☑ を外すとメールから消える', !(await mail()).includes('紙ひも'));
    await op.locator('.po-row', { hasText: '紙ひも' }).getByRole('checkbox').check();

    // 文を手で直したあとで数を変えると、確認が出て作り直す
    await op.locator('#po-mail').fill(`${await mail()}\n追伸：よろしくお願いします`);
    await qty('発注の試し 紙ひも').fill('31');
    check('直した文があるときは確認が出る', dialogs.some((m) => m.includes('直した文が元に戻ります')), dialogs.join(' / '));
    text = await mail();
    check('確認のあと文が作り直される', text.includes('紙ひも（PO-002）31 個') && !text.includes('追伸'));

    await op.getByRole('button', { name: 'コピーする' }).click();
    await op.getByText(/コピーしました|コピーできませんでした/).waitFor();
    check('コピーの結果が出る', true);
    if (process.env.E2E_SHOTS) {
      await op.screenshot({ path: `${process.env.E2E_SHOTS}/orders-1280.png`, fullPage: true });
      await op.emulateMedia({ media: 'print' });
      await op.screenshot({ path: `${process.env.E2E_SHOTS}/orders-print.png`, fullPage: true });
      await op.emulateMedia({ media: 'screen' });
    }

    // ほかの人が先に 1 件を発注済みにしていたら、何も変えずに理由を出す。手で直した文は、古い商品が残らないよう作り直す
    await op.locator('#po-mail').fill(`追伸つきの古い文
${await mail()}`);
    await call('PATCH', `/api/products/${b.id}/order`, { ordered: true });
    await markButton.click();
    await op.getByText('ほかの人がもう発注済みにした商品があります').waitFor();
    check('先に発注済みにされていたら理由が出る', true);
    text = await mail();
    check('食い違いのあと、手で直した文は作り直される', !text.includes('追伸つきの古い文') && !text.includes('紙ひも'), text.split('\n')[0]);
    const afterConflict = (await call('GET', `/api/products/${a.id}`)).body;
    check('食い違いのときは 1 件も発注済みにしない', afterConflict.ordered_at === null);

    // 残った 1 件を発注済みにする → 一覧の入荷待ちに数が出る → 入荷で数が消える
    check('読み直すと発注済みの商品は消える', (await op.locator('.po-row').count()) === 1);
    await markButton.click();
    await op.getByText('1 件を発注済みにしました').waitFor();
    check('発注済みにできた', true);
    const ordered = (await call('GET', `/api/products/${a.id}`)).body;
    check('たのんだ数が残る', ordered.ordered_qty === 12, String(ordered.ordered_qty));
    await go(op, '/products');
    const rowA = op.locator('.product', { hasText: 'PO-001' });
    check('一覧の入荷待ちにたのんだ数', (await rowA.locator('.order-mark').innerText()).includes('12 個'));
    await call('POST', '/api/stock-movements', { product_id: a.id, kind: 'in', quantity: 12 });
    const received = (await call('GET', `/api/products/${a.id}`)).body;
    check('入荷するとたのんだ数が消える', received.ordered_qty === null && received.ordered_at === null);
    await op.close();
  }

  // 7. 幅 375px・320px で横にはみ出さない（トップページはログインの前に測る）
  for (const width of [375, 320]) {
    const sp = await browser.newPage({ viewport: { width, height: 800 } });
    await sp.goto(`${BASE}/`);
    const tw = await sp.evaluate(() => document.documentElement.scrollWidth);
    check(`幅 ${width}px：/（トップ）`, tw <= width, `scrollWidth ${tw}`);
    await login(sp);
    for (const path of ['/products', '/moves/new', '/moves/bulk', '/history', '/history/2/correct', '/products/new', '/products/2/edit', '/sales', '/orders', '/stocktake', '/stocktakes']) {
      await go(sp, path);
      if (path === '/moves/bulk') await sp.locator('.bulk-search').fill('豆');
      const w = await sp.evaluate(() => document.documentElement.scrollWidth);
      check(`幅 ${width}px：${path}`, w <= width, `scrollWidth ${w}`);
      // E2E_SHOTS（フォルダ）を付けて動かすと、絵の見え方を確かめる画面写真を残す（2026-12-05）
      if (process.env.E2E_SHOTS && (path === '/products' || path === '/products/new' || path === '/orders')) {
        await sp.screenshot({ path: `${process.env.E2E_SHOTS}/${width}${path.replaceAll('/', '-')}.png`, fullPage: true });
      }
      if (width !== 375) continue;
      // 押せる所の高さは 44px 以上（画面設計書 4 章）
      const low = await sp.evaluate(() => [...document.querySelectorAll('button, a, input, select')]
        .filter((el) => el.offsetParent !== null && !el.closest('.product-title') && !el.closest('.hint'))
        // チェックボックスは、包んでいるラベル全体を押せるので、ラベルの高さで測る
        .filter((el) => (el.matches('input[type=checkbox], input[type=radio]') && el.closest('label') ? el.closest('label') : el).getBoundingClientRect().height < 44)
        .map((el) => (el.textContent || el.getAttribute('aria-label') || el.tagName).trim().slice(0, 12)));
      check(`高さ 44px 以上：${path}`, low.length === 0, low.join('・'));
    }
    await sp.close();
  }
} finally {
  await browser.close();
}

console.log(failed ? `\n${failed} 個が違いました` : '\nすべて期待どおり');
process.exit(failed ? 1 : 0);
