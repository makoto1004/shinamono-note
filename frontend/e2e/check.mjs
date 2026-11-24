// 画面を操作して確かめる（画面設計書 2026-11-19 の見直し分）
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

async function login(page) {
  await page.goto(`${BASE}/login`);
  await page.getByRole('button', { name: 'ログイン' }).click();
  await page.waitForURL(`${BASE}/`);
}

const browser = await chromium.launch({ channel: 'chrome', headless: true });
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
  await login(page);

  // 1. 一覧のタブの件数（初めのデータ）
  const tabText = async (name) => (await page.locator('.tabs button', { hasText: name }).innerText()).replace(/\s/g, '');
  check('タブ：すべて 5', (await tabText('すべて')) === 'すべて5');
  check('タブ：未発注 2', (await tabText('未発注')) === '未発注2');
  check('タブ：入荷待ち 1', (await tabText('入荷待ち')) === '入荷待ち1');

  // 2. CF-002（入荷待ち）を 5 個入荷 → 印が外れる（R9）
  await go(page, '/moves/new?product=2');
  await page.getByRole('button', { name: /入荷（増やす）/ }).click();
  await page.locator('#quantity').fill('5');
  await page.getByRole('button', { name: '記録する' }).click();
  const flash = await page.locator('.flash').innerText();
  check('入荷で「発注済みの印を外しました」', flash.includes('発注済みの印を外しました'), flash);
  await go(page, '/');
  check('入荷待ちが 0 になる', (await tabText('入荷待ち')) === '入荷待ち0');

  // 3. 出荷で［＋］が在庫の数で止まる（GD-102 は在庫 7）
  await go(page, '/moves/new?product=5');
  await page.getByRole('button', { name: /出荷（減らす）/ }).click();
  await page.locator('#quantity').fill('6');
  const plus = page.getByRole('button', { name: '1 増やす' });
  await plus.click();
  check('［＋］で 7 になる', (await page.locator('#quantity').inputValue()) === '7');
  check('在庫 7 で［＋］が押せない', await plus.isDisabled());

  // 4. S7：1 行でも在庫が足りなければ、どれも記録しない
  await go(page, '/moves/bulk');
  await page.locator('#q-1').fill('3');   // CF-001 在庫 24
  await page.locator('#q-3').fill('99');  // TE-010 在庫 15
  await page.getByRole('button', { name: '確かめる' }).click();
  check('足りない行にエラー', (await page.locator('.bulk-row.has-error').count()) === 1);
  await go(page, '/history?product=1');
  check('エラーのときは記録されない', (await page.locator('.history-item.out').count()) === 1);

  // 5. S7：2 行を記録 → 一覧にお知らせ、在庫が減る
  await go(page, '/moves/bulk');
  await page.locator('#q-1').fill('3');
  await page.locator('#q-3').fill('2');
  await page.getByRole('button', { name: '確かめる' }).click();
  check('確認の画面に 2 行', (await page.locator('.confirm-list li').count()) === 2);
  await page.getByRole('button', { name: 'まとめて記録する' }).click();
  await page.waitForURL(`${BASE}/`);
  const flash2 = await page.locator('.flash').innerText();
  check('「2 件の出荷を記録しました」', flash2.includes('2 件の出荷を記録しました'), flash2);
  const cf001 = page.locator('.product', { hasText: 'CF-001' }).locator('.stock-number');
  check('CF-001 の在庫が 21', (await cf001.innerText()) === '21');

  // 6. 履歴の［訂正］→ 反対の種類で開き、記録すると「訂正済み」になり［訂正］が消える
  await go(page, '/history?product=4'); // GD-101：11/11 に 5 個出荷
  await page.getByRole('link', { name: '訂正' }).first().click();
  check('訂正の案内が出る', await page.getByText('訂正の記録です').isVisible());
  check('種類が入荷になっている', (await page.getByRole('button', { name: /入荷（増やす）/ }).getAttribute('aria-pressed')) === 'true');
  check('数が 5', (await page.locator('#quantity').inputValue()) === '5');
  await page.getByRole('button', { name: '記録する' }).click();
  await go(page, '/history?product=4');
  check('もとの記録が「訂正済み」', (await page.locator('.badge.fixed').count()) === 1);
  check('［訂正］が消える', (await page.getByRole('link', { name: '訂正' }).count()) === 0);
  // 6b. 訂正済みの記録の URL をもう一度開くと、訂正の形では開かない（記録 7 は上で訂正した）
  await go(page, '/moves/new?corrects=7');
  check('訂正済みの記録は「訂正できない」と出る', await page.getByText('この記録は訂正済みか').isVisible());

  // 6c. 入荷待ちの商品の出荷を訂正（入荷）しても、発注済みの印は外れない（R9）。GD-102 は在庫 7・発注点 7
  await go(page, '/');
  await page.locator('.product', { hasText: 'GD-102' }).getByRole('button', { name: '発注済みにする' }).click();
  await go(page, '/moves/new?product=5');
  await page.getByRole('button', { name: /出荷（減らす）/ }).click();
  await page.locator('#quantity').fill('1');
  await page.getByRole('button', { name: '記録する' }).click();
  await go(page, '/history?product=5');
  await page.getByRole('link', { name: '訂正' }).first().click();
  await page.getByRole('button', { name: '記録する' }).click();
  await go(page, '/');
  check('訂正の入荷では印が外れない', (await page.locator('.product', { hasText: 'GD-102' }).locator('.badge.waiting').count()) === 1);

  // 6c2. 編集画面で、残り少なくない商品にも発注済みの印を付けられる（TE-010 在庫 15・発注点 8）
  await go(page, '/products/3/edit');
  await page.getByRole('button', { name: '発注済みにする' }).click();
  check('編集画面で印を付けると「発注済み」と出る', await page.locator('.order-row').getByText('発注済み').isVisible());
  // 6c3. 訂正がある日の合計に「（訂正を含む）」と出る
  await go(page, '/history');
  check('訂正がある日に「（訂正を含む）」', (await page.locator('.sum-note').count()) >= 1);

  // 6d. ［記録する］の二度押しで「保存はしていません」が出ない
  await go(page, '/moves/new?product=3');
  await page.getByRole('button', { name: /入荷（増やす）/ }).click();
  await page.getByRole('button', { name: '記録する' }).dblclick();
  await page.locator('.flash, [role="status"]').first().waitFor().catch(() => {});
  check('二度押しでエラーが出ない', (await page.locator('.error-summary').count()) === 0);
  await go(page, '/history?product=3');
  check('二度押しでも記録は 1 件だけ', (await page.locator('.history-item.in').count()) === 1);

  // 6e. S7 で絞り込みで隠れた行のエラーが見える
  await go(page, '/moves/bulk');
  await page.locator('#q-1').fill('999');
  await page.locator('.bulk-search').fill('ほうじ');
  await page.getByRole('button', { name: '確かめる' }).click();
  check('隠れていたエラーの行が見える', await page.locator('.bulk-row.has-error').isVisible());

  // 6f. 登録・編集・販売終了・再開が、API を通して保存される
  const item = (text) => page.locator('.product', { hasText: text });
  await go(page, '/products/new');
  await page.locator('#name').fill('深煎りコーヒー豆 200g');
  await page.locator('#code').fill('CF-001');
  await page.locator('#stock').fill('１，２３４');
  await page.locator('#reorderPoint').fill('5');
  await page.getByRole('button', { name: '登録する' }).click();
  check('同じ商品コードは登録できない', await page.locator('#code-error').isVisible());
  await page.locator('#code').fill('CF-003');
  await page.getByRole('button', { name: '登録する' }).click();
  await item('CF-003').waitFor();
  check('登録すると一覧に出る（全角とカンマの数も読む）', (await item('CF-003').locator('.stock-number').innerText()) === '1234');
  await item('CF-003').locator('.name').click();
  await page.locator('#name').fill('深煎りコーヒー豆 300g');
  await page.locator('#costPrice').fill('900');
  await page.getByRole('button', { name: '保存する' }).click();
  await item('300g').waitFor();
  check('編集が一覧に出る', (await item('CF-003').innerText()).includes('深煎りコーヒー豆 300g'));
  page.on('dialog', (d) => d.accept());
  await item('CF-003').locator('.name').click();
  await page.getByRole('button', { name: '販売終了にする' }).click();
  await page.getByText('を販売終了にしました').waitFor();
  check('販売終了にすると一覧から隠れる', (await item('CF-003').count()) === 0);
  await page.getByLabel('販売終了も表示').check();
  await item('CF-003').locator('.name').click();
  await page.getByRole('button', { name: '販売を再開する' }).click();
  await page.getByText('の販売を再開しました').waitFor();
  check('再開すると一覧に戻る', (await item('CF-003').count()) === 1);

  // 6g. 再読み込みしてログインし直しても、データが残っている（データベースに保存されている）
  await login(page);
  await item('CF-003').waitFor();
  check('再読み込みしてもデータが残る', (await item('CF-003').innerText()).includes('300g') && (await item('CF-001').locator('.stock-number').innerText()) === '21');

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
  page.on('dialog', (d) => { alertText = d.message(); });
  await go(page, '/products/1/edit');
  await page.getByRole('button', { name: '発注済みにする' }).click();
  await page.waitForTimeout(500);
  check('発注済みにできなかったとき、理由が出る', alertText.includes('サーバーにつながりません'), alertText);
  await page.goto(`${BASE}/login`);
  await page.getByRole('button', { name: 'ログイン' }).click();
  await page.getByText('サーバーにつながりません').first().waitFor();
  check('読み込めないとき「まだ商品がありません」と出さない', (await page.getByText('まだ商品がありません').count()) === 0);
  await page.unroute(isApi);
  await page.getByRole('button', { name: '読み直す' }).click();
  await item('CF-003').waitFor();
  check('［読み直す］で一覧が出る', (await item('CF-003').count()) === 1);
  await page.close();

  // 7. 幅 375px で横にはみ出さない
  const sp = await browser.newPage({ viewport: { width: 375, height: 800 } });
  await login(sp);
  for (const path of ['/', '/moves/new', '/moves/bulk', '/history', '/products/new', '/products/2/edit']) {
    await go(sp, path);
    const w = await sp.evaluate(() => document.documentElement.scrollWidth);
    check(`幅 375px：${path}`, w <= 375, `scrollWidth ${w}`);
    // 押せる所の高さは 44px 以上（画面設計書 4 章）
    const low = await sp.evaluate(() => [...document.querySelectorAll('button, a, input, select')]
      .filter((el) => el.offsetParent !== null && !el.closest('.product-title'))
      // チェックボックスは、包んでいるラベル全体を押せるので、ラベルの高さで測る
      .filter((el) => (el.matches('input[type=checkbox]') && el.closest('label') ? el.closest('label') : el).getBoundingClientRect().height < 44)
      .map((el) => (el.textContent || el.getAttribute('aria-label') || el.tagName).trim().slice(0, 12)));
    check(`高さ 44px 以上：${path}`, low.length === 0, low.join('・'));
  }
} finally {
  await browser.close();
}

console.log(failed ? `\n${failed} 個が違いました` : '\nすべて期待どおり');
process.exit(failed ? 1 : 0);
