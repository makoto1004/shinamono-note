import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import {
  authConfigFromEnv,
  buildAuthorizeUrl,
  buildLogoutUrl,
  pkcePair,
  finishLogin,
  getAccessToken,
  clearToken,
  rememberReturnPath,
  takeReturnPath,
  startLogin,
  isLeavingForLogin,
  type AuthConfig,
} from './auth.ts';
import { api } from '../api/client.ts';

const config: AuthConfig = {
  mode: 'cognito',
  domain: 'https://example.auth.ap-northeast-1.amazoncognito.com',
  clientId: 'client123',
  origin: 'https://shinamono.mise-register.com',
};

// sessionStorage の代わり（Node にはないので簡単なものを置く）
const store = new Map<string, string>();
Object.defineProperty(globalThis, 'sessionStorage', {
  configurable: true,
  value: {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => void store.set(k, v),
    removeItem: (k: string) => void store.delete(k),
    get length() {
      return store.size;
    },
  },
});

beforeEach(() => {
  store.clear();
  clearToken();
});

test('authConfigFromEnv: 未設定は dev、cognito を指定すると cognito', () => {
  assert.equal(authConfigFromEnv({}, 'http://localhost:5180').mode, 'dev');
  const c = authConfigFromEnv(
    { VITE_AUTH_MODE: 'cognito', VITE_COGNITO_DOMAIN: 'https://d.example', VITE_COGNITO_CLIENT_ID: 'abc' },
    'http://localhost:5180',
  );
  assert.deepEqual(c, { mode: 'cognito', domain: 'https://d.example', clientId: 'abc', origin: 'http://localhost:5180' });
});

test('buildAuthorizeUrl: 必要な値が入る', () => {
  const u = new URL(buildAuthorizeUrl(config, 'st', 'ch'));
  assert.equal(u.origin + u.pathname, `${config.domain}/oauth2/authorize`);
  assert.equal(u.searchParams.get('response_type'), 'code');
  assert.equal(u.searchParams.get('client_id'), 'client123');
  assert.equal(u.searchParams.get('redirect_uri'), 'https://shinamono.mise-register.com/auth/callback');
  assert.equal(u.searchParams.get('scope'), 'openid profile');
  assert.equal(u.searchParams.get('code_challenge_method'), 'S256');
  assert.equal(u.searchParams.get('code_challenge'), 'ch');
  assert.equal(u.searchParams.get('state'), 'st');
});

test('buildLogoutUrl: logout_uri がトップ', () => {
  const u = new URL(buildLogoutUrl(config));
  assert.equal(u.origin + u.pathname, `${config.domain}/logout`);
  assert.equal(u.searchParams.get('client_id'), 'client123');
  assert.equal(u.searchParams.get('logout_uri'), 'https://shinamono.mise-register.com/');
});

test('pkcePair: challenge は verifier の SHA-256 の base64url（= なし）', async () => {
  const { verifier, challenge } = await pkcePair();
  assert.equal(createHash('sha256').update(verifier).digest('base64url'), challenge);
  assert.ok(!challenge.includes('='));
  assert.ok(!verifier.includes('='));
  assert.ok(verifier.length >= 43);
});

function seed() {
  store.set('pkce_verifier', 'ver');
  store.set('pkce_state', 'st1');
}
const okFetch = (async () => new Response(JSON.stringify({ access_token: 't' }), { status: 200 })) as typeof fetch;

test('finishLogin: error 付きは失敗', async () => {
  seed();
  const r = await finishLogin(config, '?error=access_denied', okFetch);
  assert.equal(r.ok, false);
  if (!r.ok) assert.equal(r.message, 'ログインできませんでした。もう一度ためしてください');
  assert.equal(getAccessToken(), null);
});

test('finishLogin: state 違いは失敗', async () => {
  seed();
  const r = await finishLogin(config, '?code=c&state=other', okFetch);
  assert.equal(r.ok, false);
  assert.equal(getAccessToken(), null);
});

test('finishLogin: verifier がなければ失敗', async () => {
  const r = await finishLogin(config, '?code=c&state=st1', okFetch);
  assert.equal(r.ok, false);
});

test('finishLogin: 成功すると通行証はメモリだけ・sessionStorage は空', async () => {
  seed();
  let captured: { url: string; init?: RequestInit } | null = null;
  const f = (async (url: string, init?: RequestInit) => {
    captured = { url, init };
    return new Response(JSON.stringify({ access_token: 't' }), { status: 200 });
  }) as unknown as typeof fetch;
  const r = await finishLogin(config, '?code=c1&state=st1', f);
  assert.deepEqual(r, { ok: true });
  assert.equal(getAccessToken(), 't');
  assert.equal(store.size, 0);
  assert.equal(captured!.url, `${config.domain}/oauth2/token`);
  assert.equal(captured!.init?.method, 'POST');
  const body = new URLSearchParams(String(captured!.init?.body));
  assert.equal(body.get('grant_type'), 'authorization_code');
  assert.equal(body.get('client_id'), 'client123');
  assert.equal(body.get('code'), 'c1');
  assert.equal(body.get('redirect_uri'), 'https://shinamono.mise-register.com/auth/callback');
  assert.equal(body.get('code_verifier'), 'ver');
});

test('finishLogin: token が 400 なら失敗・sessionStorage は消す', async () => {
  seed();
  const f = (async () => new Response('{"error":"invalid_grant"}', { status: 400 })) as typeof fetch;
  const r = await finishLogin(config, '?code=c&state=st1', f);
  assert.equal(r.ok, false);
  assert.equal(getAccessToken(), null);
  assert.equal(store.size, 0);
});

test('api: 401 は UNAUTHORIZED、通行証があれば Bearer を付ける', async () => {
  const orig = globalThis.fetch;
  try {
    let auth: string | null = null;
    globalThis.fetch = (async (_u: string, init?: RequestInit) => {
      auth = new Headers(init?.headers).get('Authorization');
      return new Response('{}', { status: 401 });
    }) as unknown as typeof fetch;
    seed();
    await finishLogin(config, '?code=c&state=st1', okFetch);
    const r = await api('GET', '/api/products');
    assert.equal(auth, 'Bearer t');
    assert.equal(r.ok, false);
    if (!r.ok) {
      assert.equal(r.status, 401);
      assert.equal(r.error.code, 'UNAUTHORIZED');
      assert.equal(r.error.message, 'ログインの期限が切れました。もう一度ログインしてください');
    }
  } finally {
    globalThis.fetch = orig;
  }
});

// ログインし直したあと、元の画面（棚卸しなど）へ戻す（2026-12-24）
test('takeReturnPath: 覚えた画面を 1 回だけ返す・なければ商品一覧', () => {
  rememberReturnPath('/stocktake');
  assert.equal(takeReturnPath(), '/stocktake');
  assert.equal(takeReturnPath(), '/products');
});

test('takeReturnPath: ほかのサイトやログインの戻り先は使わない', () => {
  for (const bad of ['//evil.example/x', 'https://evil.example/', '/\\evil.example', '/auth/callback', 'stocktake', '']) {
    rememberReturnPath(bad);
    assert.equal(takeReturnPath(), '/products', bad);
  }
});

test('startLogin: 移る前に「ログインへ移るところ」の印が付く', async () => {
  const assigned: string[] = [];
  const original = globalThis.location;
  Object.defineProperty(globalThis, 'location', { configurable: true, value: { assign: (u: string) => assigned.push(u) } });
  try {
    assert.equal(isLeavingForLogin(), false);
    await startLogin(config);
    assert.equal(isLeavingForLogin(), true);
    assert.equal(assigned.length, 1);
  } finally {
    Object.defineProperty(globalThis, 'location', { configurable: true, value: original });
  }
});