// ログインの部品（Cognito・PKCE）。import.meta.env は使わず、設定は引数で受け取る
// 通行証（access_token）はメモリの中だけに持つ。localStorage・sessionStorage・cookie には置かない
// sessionStorage に置くのは、ログイン画面へ行って戻るまでの PKCE の verifier と state、戻る画面だけ（戻ったらすぐ消す）

export type AuthConfig = {
  mode: 'dev' | 'cognito';
  domain: string;
  clientId: string;
  origin: string;
};

const VERIFIER_KEY = 'pkce_verifier';
const STATE_KEY = 'pkce_state';
const LOGIN_FAILED = 'ログインできませんでした。もう一度ためしてください';

// VITE_AUTH_MODE がないときは dev（開発サーバーだけ。公開用のビルドは check-build-env が止める）
export function authConfigFromEnv(env: Record<string, string | undefined>, origin: string): AuthConfig {
  return {
    mode: env.VITE_AUTH_MODE === 'cognito' ? 'cognito' : 'dev',
    domain: (env.VITE_COGNITO_DOMAIN ?? '').replace(/\/+$/, ''),
    clientId: env.VITE_COGNITO_CLIENT_ID ?? '',
    origin,
  };
}

function redirectUri(c: AuthConfig): string {
  return `${c.origin}/auth/callback`;
}

export function buildAuthorizeUrl(c: AuthConfig, state: string, challenge: string): string {
  const q = new URLSearchParams({
    response_type: 'code',
    client_id: c.clientId,
    redirect_uri: redirectUri(c),
    scope: 'openid profile',
    state,
    code_challenge: challenge,
    code_challenge_method: 'S256',
  });
  return `${c.domain}/oauth2/authorize?${q.toString()}`;
}

export function buildLogoutUrl(c: AuthConfig): string {
  const q = new URLSearchParams({ client_id: c.clientId, logout_uri: `${c.origin}/` });
  return `${c.domain}/logout?${q.toString()}`;
}

function base64url(bytes: Uint8Array): string {
  let s = '';
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export async function pkcePair(): Promise<{ verifier: string; challenge: string }> {
  const verifier = base64url(crypto.getRandomValues(new Uint8Array(32)));
  const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(verifier));
  return { verifier, challenge: base64url(new Uint8Array(digest)) };
}

// ログインへ移るところか（2026-12-24）。棚卸しの画面は、数を控えてあるので「離れますか？」を出さない
let leavingForLogin = false;

export function isLeavingForLogin(): boolean {
  return leavingForLogin;
}

export async function startLogin(c: AuthConfig): Promise<void> {
  const { verifier, challenge } = await pkcePair();
  const state = base64url(crypto.getRandomValues(new Uint8Array(16)));
  sessionStorage.setItem(VERIFIER_KEY, verifier);
  sessionStorage.setItem(STATE_KEY, state);
  leavingForLogin = true;
  globalThis.location.assign(buildAuthorizeUrl(c, state, challenge));
}

// ログインし直したあとに戻る画面（2026-12-24）。期限切れで［ログインし直す］を押した画面へ戻し、控えた数を元に戻す
const RETURN_KEY = 'return_path';
const DEFAULT_RETURN = '/products';

export function rememberReturnPath(path: string): void {
  sessionStorage.setItem(RETURN_KEY, path);
}

// 1 回だけ使う。このアプリの中の画面（/ で始まり、// や /\ ではない）だけを返す。ログインの戻り先は使わない
export function takeReturnPath(): string {
  const path = sessionStorage.getItem(RETURN_KEY) ?? '';
  sessionStorage.removeItem(RETURN_KEY);
  const safe = /^\/(?![/\\])/.test(path) && !path.startsWith('/auth/');
  return safe ? path : DEFAULT_RETURN;
}

let accessToken: string | null = null;

export function getAccessToken(): string | null {
  return accessToken;
}

export function clearToken(): void {
  accessToken = null;
}

export async function finishLogin(
  c: AuthConfig,
  search: string,
  fetchFn: typeof fetch = fetch,
): Promise<{ ok: true } | { ok: false; message: string }> {
  const fail = { ok: false, message: LOGIN_FAILED } as const;
  // 戻ってきたらすぐ消す（成功でも失敗でも）
  const verifier = sessionStorage.getItem(VERIFIER_KEY);
  const savedState = sessionStorage.getItem(STATE_KEY);
  sessionStorage.removeItem(VERIFIER_KEY);
  sessionStorage.removeItem(STATE_KEY);

  const q = new URLSearchParams(search);
  const code = q.get('code');
  if (q.get('error') || !code || !verifier || !savedState || q.get('state') !== savedState) return fail;

  try {
    const res = await fetchFn(`${c.domain}/oauth2/token`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: new URLSearchParams({
        grant_type: 'authorization_code',
        client_id: c.clientId,
        code,
        redirect_uri: redirectUri(c),
        code_verifier: verifier,
      }).toString(),
    });
    if (res.status !== 200) return fail;
    const json = (await res.json()) as { access_token?: unknown };
    if (typeof json.access_token !== 'string' || json.access_token === '') return fail;
    accessToken = json.access_token;
    return { ok: true };
  } catch {
    return fail;
  }
}
