// 資料用の画面の写真を撮る（2026-12-05。講師への進捗の報告で使う。12/23 提出用に発注書を足した）
// 使い方（stock-app で）：pwsh frontend/e2e/run.ps1 screens.mjs
// 見本のデータ（database/seed/e2e_data.sql、架空のお店）と、にせものの AI（AI_FAKE=1）で撮る。本物の Claude は呼ばない
import { createRequire } from 'node:module';
import { mkdirSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
const { chromium } = require(`${process.env.APPDATA}/npm/node_modules/playwright`);
const BASE = process.env.E2E_BASE ?? 'http://localhost:5180';
const here = path.dirname(fileURLToPath(import.meta.url));
const outDir = path.resolve(here, '../../docs/report-images');
mkdirSync(outDir, { recursive: true });

const browser = await chromium.launch();
// スマホの幅（iPhone の大きさに近い）
const page = await browser.newPage({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2 });
const shot = async (name) => {
  // 入力欄から外し、いちばん上に戻してから撮る（上の帯がずれないように）
  await page.evaluate(() => { document.activeElement?.blur(); window.scrollTo(0, 0); });
  await page.waitForTimeout(600);
  await page.screenshot({ path: path.join(outDir, `${name}.png`), fullPage: true });
  console.log(`撮った：${name}.png`);
};
const go = async (p) => {
  await page.evaluate((x) => { history.pushState({}, '', x); dispatchEvent(new PopStateEvent('popstate')); }, p);
  await page.waitForTimeout(500);
};

// トップ（ログインの前）
await page.goto(`${BASE}/`);
await shot('01-top');

// ログイン（開発用：押すだけ）→ 商品一覧
await page.getByRole('banner').getByRole('button', { name: 'ログイン', exact: true }).click();
await page.waitForURL(`${BASE}/products`);
await shot('02-products');

// 入出荷：商品を選んで、出荷 3 個を入れたところ
await go('/moves/new');
await page.getByRole('heading', { level: 1 }).first().waitFor();
const select = page.locator('select').first();
// 在庫のある商品（見本のブレンドコーヒー豆）を選ぶ
const optLabel = await select.locator('option', { hasText: 'ブレンドコーヒー豆' }).first().innerText();
await select.selectOption({ label: optLabel });
await page.getByRole('button', { name: '出荷（販売）', exact: true }).click();
await page.locator('#quantity').fill('3');
await shot('03-move');

// 在庫の履歴
await go('/history');
await shot('04-history');

// 棚卸し：2 つの商品に数を入れたところ
await go('/stocktake');
await page.getByRole('heading', { name: '棚卸し', level: 1 }).waitFor();
const rows = page.locator('.stocktake-row');
const book0 = Number(await rows.nth(0).locator('.stocktake-book').innerText());
const book1 = Number(await rows.nth(1).locator('.stocktake-book').innerText());
await rows.nth(0).locator('input').fill(String(book0 - 2));
await rows.nth(1).locator('input').fill(String(book1));
await shot('05-stocktake');

// 確かめる → 確定 → 棚卸しの記録の詳細 → AI に聞く
await page.getByRole('button', { name: '確かめる' }).click();
await page.getByRole('button', { name: '棚卸しを確定する' }).click();
await page.getByText('棚卸しを記録しました').waitFor();
await page.getByRole('button', { name: /ズレの原因を AI に聞く/ }).click();
await page.getByText(/AI の考え（/).waitFor({ timeout: 30000 });
await shot('06-stocktake-ai');

// 売上・粗利
await go('/sales');
await shot('07-sales');

// 発注書（2026-12-13 に追加した画面）
await go('/orders');
await page.getByRole('heading', { level: 1 }).first().waitFor();
await page.locator('.po-qty input').first().fill('12');
await page.waitForTimeout(800);
await shot('08-orders');

await browser.close();
