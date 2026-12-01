# ログイン（Cognito）と AWS への公開 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 店主が Cognito でログインして使えるようにし、Lightsail 1 台（shinamono.mise-register.com）に載せるためのコード・設定・手順書をそろえる。

**Architecture:** API（Go）は要求ごとに「利用者（sub・お店）」を決める仕組み（ミドルウェア）を持ち、`AUTH_MODE=dev` では今の仮の利用者、`cognito` では通行証（JWT）を確かめて shop_users からお店を引く。画面は PKCE でログインし、通行証をメモリだけに持つ。本番は Caddy・api・db の 3 つを Docker で動かし、ビルドは運営者の PC で行う。

**Tech Stack:** Go 1.27（net/http・lib/pq・golang-jwt/jwt/v5・MicahParks/keyfunc/v3）、React 19＋TS＋Vite 8、PostgreSQL 17、Caddy 2、Docker Compose、AWS Cognito（Essentials）・Lightsail。

**Spec:** `docs/superpowers/specs/2026-12-01-login-and-publish-design.md`（必ず読む）

## Global Constraints

- 回答・コメント・画面の文言・コミットメッセージは日本語。
- 通行証・リフレッシュトークンを localStorage・sessionStorage・Cookie に**保存しない**（PKCE の code_verifier と state だけは、ログイン画面へ移ってから戻るまでの間 sessionStorage に置いてよく、戻ったらすぐ消す）。リフレッシュトークンは使わない。
- `AUTH_MODE` は `dev` か `cognito` だけ。ない・ほかの値 → 起動しない。`dev` なのに `COGNITO_USER_POOL_ID`・`COGNITO_CLIENT_ID`・`COGNITO_REGION` のどれかが入っている → 起動しない。
- 通行証の確かめ：署名（JWKS）・`iss = https://cognito-idp.<region>.amazonaws.com/<poolId>`・`token_use = access`・`client_id = COGNITO_CLIENT_ID`・`exp`。失敗は 401 `UNAUTHORIZED`、shop_users にない sub は 403 `NO_SHOP`（文：「このアカウントにはお店が登録されていません。管理者に連絡してください」）。
- Cognito の scope は `openid profile`。戻り先は `<origin>/auth/callback`、ログアウト後は `<origin>/`。
- ページを読み込み直したとき（通行証が消える）は、中の画面ならトップページ（S0）に戻す。［ログイン］を押せば、Cognito のログインが続いている間は ID とパスワードを入れずに戻ってくる（設計書 6 の 6 を、1 回押す形にする。計画での判断。自動で移すと、初めて来た人も Cognito に飛ばされるため）。
- 401 のときは自動では移らず、「ログインの期限が切れました。もう一度ログインしてください」と［ログインし直す］を出す（入力中の内容を消さないため。計画での判断）。
- 本番では `database/migrations` の 0001・0002 だけを流す。schema.sql・seed は使わない。
- AWS・Vercel の操作はしない（手順書を書くだけ）。キー・アカウント ID・メール・請求額・本番の .env の値をリポジトリやチャットに出さない。
- 既存のテスト（`backend\run-tests.ps1`・`database\run-db-tests.ps1`・`pwsh frontend/e2e/run.ps1` の 84 項目）は `AUTH_MODE=dev` で全部通ったままにする。
- `git add -A` は使わない。ブランチ `feature/login-publish` で作業し、main への取り込みは運営者の OK のあと。リモートはない（プッシュしない）。

## Review Focus

1. 通行証が切れたあとに入力中の画面で保存を押す → 入力は残り、期限切れの知らせと［ログインし直す］が出る（Task 4 の e2e は dev なので、`client.ts` の 401 の扱いを Task 3 の単体テストで押さえる）。
2. Cognito の画面で［キャンセル］したり、`/auth/callback` を読み込み直したり、state が合わない → 落ちずにトップページに「ログインできませんでした。もう一度ためしてください」（Task 3 のテスト）。
3. 起動時に JWKS を取れない（ネットが不安定）→ 分かる文をログに出して終わり、Docker の再起動で取り直す（Task 2 のテスト・Task 5 の `restart: unless-stopped`）。
4. `sub` が UUID の形でない通行証 → 500 にせず 401（Task 2 のテスト）。
5. 本番用ビルドで Cognito の値が空・`VITE_AUTH_MODE=dev` → ビルドが失敗する（Task 3 のテスト）。

---

### Task 1: API の動き方（AUTH_MODE）と「要求ごとの利用者」

**Files:**
- Create: `backend/identity.go`, `backend/identity_test.go`
- Modify: `backend/main.go`（config・loadConfig・newHandler）, `backend/main_test.go`（testConfig）, `backend/products.go`, `backend/product_edit.go`, `backend/movements.go`, `backend/movement_create.go`, `backend/movement_bulk.go`, `backend/movement_correct.go`, `backend/report_sales.go`, `backend/products_test.go`（`cfg.DevShopID`・`cfg.DevUserSub` を使っている全 24 か所）

**Interfaces:**
- Produces:
  - `type config struct { DatabaseURL, Addr, AuthMode string; DevShopID int64; DevUserSub string; CognitoRegion, CognitoUserPoolID, CognitoClientID string }`
  - `func loadConfig() (config, error)`（Global Constraints の AUTH_MODE の決まり。dev のときだけ DEV_* を必須にする）
  - `type identity struct { ShopID int64; Sub string; Username string }`
  - `type authenticator interface { Authenticate(r *http.Request) (sub, username string, err error) }`（失敗は `errUnauthorized`）
  - `type shopResolver func(ctx context.Context, sub string) (shopID int64, err error)`（見つからないとき `errNoShop`）
  - `func requireIdentity(a authenticator, shop shopResolver, next http.Handler) http.Handler`（401 / 403 を既存の errors.go の形で返す）
  - `func identityFrom(r *http.Request) identity`
  - `func newHandler(db *sql.DB, cfg config, a authenticator, shop shopResolver) http.Handler`
  - `type devAuth struct{ sub string }` と `func devShop(id int64) shopResolver`

- [ ] **Step 1: テストを書く**（`identity_test.go`）
  - `TestLoadConfig_AuthMode`：表で `AUTH_MODE` なし → エラー、`"oauth"` → エラー、`dev`＋`COGNITO_CLIENT_ID=x` → エラー、`dev`（DEV_* あり）→ OK、`cognito`（3 つの値あり・DEV_* なし）→ OK、`cognito` で `COGNITO_USER_POOL_ID` なし → エラー。`t.Setenv` を使い、.env を読まないよう `loadConfig` に読むファイルを渡せる内部関数 `loadConfigFrom(files []string)` を作ってテストでは空にする。
  - `TestRequireIdentity`：authenticator が `errUnauthorized` → 401 で本文に `UNAUTHORIZED`。shopResolver が `errNoShop` → 403 で `NO_SHOP` と決まった文。成功 → next の中で `identityFrom(r)` が `{ShopID:7, Sub:"…", Username:"u"}`。
- [ ] **Step 2: 走らせて失敗を見る** — `pwsh backend/run-tests.ps1`（未定義で失敗）
- [ ] **Step 3: 実装** — `identity.go` に上の型と関数。context のキーは非公開の型。`main.go` は `AUTH_MODE` で `devAuth`＋`devShop(cfg.DevShopID)` を選ぶ（cognito は Task 2 まで「未実装で起動しない」エラー）。起動ログに「動き方：dev（ログインなし。本番では使わない）」/「動き方：cognito」。各ハンドラーの `h.cfg.DevShopID` → `identityFrom(r).ShopID`、`h.cfg.DevUserSub` → `identityFrom(r).Sub`。`testConfig()` は `AuthMode:"dev"`、テストの `newHandler` 呼び出しは `devAuth{testUserSub}`・`devShop(testShopID)` を渡すヘルパー `testHandler()` に寄せる。
- [ ] **Step 4: 走らせて全部通るのを見る** — `pwsh backend/run-tests.ps1`（既存 45 本＋新しいもの全部 PASS）。`grep -n "cfg.Dev" backend/*.go` が `main.go`・`main_test.go` 以外で 0 件。
- [ ] **Step 5: コミット** — `git add backend/` の変えたファイルだけ。「API：AUTH_MODE と要求ごとの利用者（dev は今までどおり）」

### Task 2: Cognito の通行証の確かめ・お店の割り当て・/api/me

**Files:**
- Create: `backend/cognito.go`, `backend/cognito_test.go`, `backend/me.go`, `backend/me_test.go`
- Modify: `backend/main.go`, `backend/go.mod`・`go.sum`（`github.com/golang-jwt/jwt/v5`・`github.com/MicahParks/keyfunc/v3`）

**Interfaces:**
- Consumes: Task 1 の `authenticator`・`shopResolver`・`requireIdentity`・`identityFrom`・`config`
- Produces:
  - `func newCognitoAuth(ctx context.Context, issuer, jwksURL, clientID string) (*cognitoAuth, error)`（起動時に JWKS を取る。取れなければエラー。知らない kid は keyfunc の取り直しに任せる）
  - `func cognitoIssuer(region, poolID string) string` → `https://cognito-idp.<region>.amazonaws.com/<poolID>`、JWKS は `issuer + "/.well-known/jwks.json"`
  - `func dbShop(db *sql.DB) shopResolver`（`SELECT shop_id FROM shop_users WHERE user_sub = $1`。行なし → `errNoShop`）
  - `GET /api/me` → `{"sub":"…","username":"…"}`。**通行証だけ確かめ、お店は引かない**（`requireToken(a, next)` を用意して /api/me だけに使う）

- [ ] **Step 1: テストを書く**（`cognito_test.go`）：テストの中で RSA 鍵を作り、`httptest.Server` で JWKS を出し、自分で通行証を署名する。表：正しい通行証 → sub・username が返る／別の鍵の署名 → `errUnauthorized`／`iss` 違い／`token_use:"id"`／`client_id` 違い／`exp` が過去／`sub:"not-a-uuid"`／`Authorization` なし／`Bearer ` のあと空 → どれも `errUnauthorized`。`newCognitoAuth` に JWKS が 500 のサーバーを渡す → エラー。
  `me_test.go`：正しい通行証で `GET /api/me` → 200 と sub・username。shop_users にない sub でも 200。`dbShop` のテスト：testDB に shop_users を 1 行入れて引ける・ない sub → `errNoShop`。
- [ ] **Step 2: 失敗を見る** — `pwsh backend/run-tests.ps1`
- [ ] **Step 3: 実装** — jwt/v5 の `ParseWithClaims` に keyfunc の `Keyfunc`、`jwt.WithIssuer`・`jwt.WithExpirationRequired`・`jwt.WithValidMethods([]string{"RS256"})`。`token_use`・`client_id`・`sub`（`uuid` の形を正規表現で確かめる）は自分で確かめる。`main.go`：`cognito` のとき `newCognitoAuth`（失敗 → `log.Fatalf("Cognito の公開鍵を取れませんでした（%v）。ネットと COGNITO_* の値を確かめてください", err)`）と `dbShop(db)`。`/api/me` を `newHandler` に足す。
- [ ] **Step 4: 通るのを見る** — `pwsh backend/run-tests.ps1` 全部 PASS
- [ ] **Step 5: コミット** — 「API：Cognito の通行証を確かめる・shop_users でお店を決める・/api/me」

### Task 3: 画面のログインの部品（純粋な関数＋テスト）

**Files:**
- Create: `frontend/src/auth/auth.ts`, `frontend/src/auth/auth.test.ts`, `frontend/scripts/check-build-env.mjs`, `frontend/scripts/check-build-env.test.mjs`
- Modify: `frontend/src/api/client.ts`, `frontend/package.json`（`"test": "node --test src/auth/ scripts/"`、`"build": "node scripts/check-build-env.mjs && tsc -b && vite build"`、開発用の `"build:dev"` は作らない）

**Interfaces:**
- Produces（`auth.ts`）：
  - `type AuthConfig = { mode: 'dev' | 'cognito'; domain: string; clientId: string; origin: string }`、`function authConfigFromEnv(env: Record<string,string|undefined>, origin: string): AuthConfig`（`VITE_AUTH_MODE`・`VITE_COGNITO_DOMAIN`・`VITE_COGNITO_CLIENT_ID`）
  - `function buildAuthorizeUrl(c: AuthConfig, state: string, challenge: string): string`（`/oauth2/authorize`、`response_type=code`、`scope=openid profile`、`code_challenge_method=S256`、`redirect_uri=<origin>/auth/callback`）
  - `function buildLogoutUrl(c: AuthConfig): string`（`/logout?client_id=…&logout_uri=<origin>/`）
  - `async function pkcePair(): Promise<{ verifier: string; challenge: string }>`（crypto.subtle の SHA-256、base64url）
  - `async function startLogin(c: AuthConfig): Promise<void>`（verifier・state を sessionStorage に置いて移る）
  - `async function finishLogin(c: AuthConfig, search: string, fetchFn = fetch): Promise<{ ok: true } | { ok: false; message: string }>`（`error` 付き・state 違い・verifier なし・token の返事が 200 でない → `ok:false` と「ログインできませんでした。もう一度ためしてください」。成功時は access_token だけをメモリに置き、sessionStorage の 2 つを消す）
  - `function getAccessToken(): string | null`、`function clearToken(): void`
- Produces（`client.ts`）：`api()` は `getAccessToken()` があれば `Authorization: Bearer` を付ける。401 → `error.code = 'UNAUTHORIZED'`・`message = 'ログインの期限が切れました。もう一度ログインしてください'`（移らない）。
- Produces（`check-build-env.mjs`）：`export function checkBuildEnv(env): string[]`（問題の文の配列。`VITE_AUTH_MODE !== 'cognito'`・`VITE_COGNITO_DOMAIN` 空・`VITE_COGNITO_CLIENT_ID` 空）。直接実行すると、配列が空でなければ文を出して `process.exit(1)`。

- [ ] **Step 1: テストを書く**（`node:test`。Node 24 は .ts をそのまま動かす）
  - `buildAuthorizeUrl`：`redirect_uri` が `https://shinamono.mise-register.com/auth/callback`、`scope` が `openid profile`、`code_challenge_method` が `S256`。
  - `buildLogoutUrl`：`logout_uri` が `https://shinamono.mise-register.com/`。
  - `pkcePair`：verifier の SHA-256 の base64url が challenge と一致・`=` を含まない。
  - `finishLogin`：`?error=access_denied` → ok:false／state 違い → ok:false／正しい state と code で偽の fetch が `{access_token:"t"}` → ok:true・`getAccessToken()==="t"`・sessionStorage が空／fetch が 400 → ok:false。（sessionStorage は `globalThis` に簡単な代わりを置く）
  - `client.ts` の 401：偽の fetch が 401 → `error.code==='UNAUTHORIZED'`（`client.ts` から fetch を差し替えられる引数を足すか、`globalThis.fetch` を差し替える）
  - `checkBuildEnv`：`{VITE_AUTH_MODE:'dev'}` → 問題あり／3 つそろった cognito → `[]`。
- [ ] **Step 2: 失敗を見る** — `cd frontend; npm test`
- [ ] **Step 3: 実装**
- [ ] **Step 4: 通るのを見る** — `npm test` 全部 PASS。`npx tsc -b` エラーなし。
- [ ] **Step 5: コミット** — 「画面：ログインの部品（PKCE・通行証はメモリだけ・ビルドの守り）」

### Task 4: 画面のつなぎ込み

**Files:**
- Create: `frontend/src/pages/AuthCallbackPage.tsx`
- Modify: `frontend/src/App.tsx`（`/auth/callback` を足す）, `frontend/src/store.tsx`（`login`・`logout`）, `frontend/src/pages/TopPage.tsx`, `frontend/src/components/Layout.tsx`, `frontend/.env.example`（新規なら作る。`VITE_AUTH_MODE=dev` と cognito の 2 つの値の形だけ）, `frontend/e2e/run.ps1`（Vite に `VITE_AUTH_MODE=dev`、API に `AUTH_MODE=dev`）

**Interfaces:**
- Consumes: Task 3 の `authConfigFromEnv`・`startLogin`・`finishLogin`・`clearToken`・`buildLogoutUrl`
- Produces: `store.login()`＝dev なら今までどおり、cognito なら `startLogin`。`store.signedIn()`＝callback 成功後に呼ぶ（`loggedIn=true` と読み込み）。`store.logout()`＝`clearToken()` と state を空にし、cognito なら `location.assign(buildLogoutUrl(c))`、dev なら `/` へ。

- [ ] **Step 1: 実装** — `AuthCallbackPage`：`finishLogin` → 成功で `signedIn()` と `/products` へ、失敗で `/` へ（TopPage に文を出すため `navigate('/', { state: { loginError: message } })`）。TopPage：`loginError` を見出しの下に出す。dev のときだけ「試作品：押すとそのまま入れます」の文を出す。Layout のフッターの文を「データはお店のデータベースに保存されます。」に（dev のときは今の文）。読み込みエラーが `UNAUTHORIZED` のとき、Layout のお知らせに［ログインし直す］（`store.login()`）を出す。403 `NO_SHOP` の文はそのまま出す。
- [ ] **Step 2: 確かめる** — `npm test`・`npx tsc -b`・`npm run lint` がエラーなし。`pwsh frontend/e2e/run.ps1` が 84 項目すべて OK。
- [ ] **Step 3: 確かめる（本番の形のビルド）** — `$env:VITE_AUTH_MODE='dev'; npm run build` が失敗し、問題の文が出る。
- [ ] **Step 4: コミット** — 「画面：Cognito のログイン・ログアウト・callback・期限切れの知らせ（e2e 84 合格）」

### Task 5: 公開の形（ファイル）

**Files:**
- Create: `backend/Dockerfile`, `deploy/compose.prod.yaml`, `deploy/Caddyfile`, `deploy/build.ps1`, `deploy/backup.sh`, `deploy/.env.prod.example`, `deploy/README.md`（このフォルダーのファイルの役目を数行）
- Modify: `.gitignore`（`deploy/out/` と `deploy/.env.prod`）

**Interfaces:**
- Consumes: Task 1・2 の環境変数名（`DATABASE_URL`・`API_ADDR`・`AUTH_MODE`・`COGNITO_*`）、Task 3 の `VITE_*`
- Produces: `deploy/build.ps1` → `deploy/out/shinamono-<日時>.tar.gz`（中身：`api`（linux/amd64 の実行ファイル）・`web/`（frontend の dist）・`compose.prod.yaml`・`Caddyfile`・`backend.Dockerfile`・`migrations/0001_init.sql`・`migrations/0002_feedback.sql`・`backup.sh`）

- [ ] **Step 1: 書く**
  - `backend/Dockerfile`：`FROM gcr.io/distroless/static-debian12`（または alpine）に、PC でビルドした `api` をコピーして動かすだけ。サーバーで Go をビルドしない。
  - `compose.prod.yaml`：`db`（postgres:17、ポートを出さない、ボリューム、`./migrations` を initdb に、healthcheck、`restart: unless-stopped`）／`api`（上のイメージを `build:` で作る、`environment: AUTH_MODE: cognito` を直接書く、そのほかは `env_file: .env.prod`、`API_ADDR: 0.0.0.0:8080`、ポートを出さない、db の healthy を待つ、`restart: unless-stopped`）／`caddy`（caddy:2、80・443 を出す、`./web` を配る、`caddy_data` ボリューム、`restart: unless-stopped`）。
  - `Caddyfile`：`shinamono.mise-register.com { encode gzip; handle /api/* { reverse_proxy api:8080 }; handle { root * /srv/web; try_files {path} /index.html; file_server } }`、ヘッダー `Strict-Transport-Security`・`X-Content-Type-Options nosniff`・`Referrer-Policy same-origin`。
  - `build.ps1`：`deploy/.env.build`（Git に入れない。`VITE_*` の 3 つ）を読んで `npm run build`（Task 3 の守りが効く）→ `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o out/api`→ tar.gz にまとめ、ファイル名と大きさを出す。`.gitignore` に `deploy/.env.build` も足す。
  - `backup.sh`：`docker compose exec -T db pg_dump -U <user> -Fc <db> > ~/backups/shinamono-$(date +%F).dump`、7 日より古いものを消す、失敗したら終了コードを 0 以外に。
  - `.env.prod.example`：`POSTGRES_PASSWORD=`・`DATABASE_URL=postgres://sorosoro:<パスワード>@db:5432/sorosoro?sslmode=disable`・`COGNITO_REGION=ap-northeast-1`・`COGNITO_USER_POOL_ID=`・`COGNITO_CLIENT_ID=`（値は空）。
- [ ] **Step 2: 確かめる** — `pwsh deploy/build.ps1`（`deploy/.env.build` に架空の値で）で tar.gz ができ、中身の一覧に上のファイルがそろう。`docker compose -f deploy/compose.prod.yaml config` が通る（Docker が動かないときは、そのことを報告して先へ進む）。`deploy/out` と `.env.*` が `git status` に出ない。
- [ ] **Step 3: コミット** — 「公開の形：PC でビルドして送る・Caddy・本番の compose・毎晩の書き出し」

### Task 6: 手順書と資料の更新

**Files:**
- Create: `docs/deploy.md`
- Modify: `.env.example`（`AUTH_MODE=dev` を足し、COGNITO_* は「本番だけ」と書く）, `docs/openapi.yaml`（401 `UNAUTHORIZED`・403 `NO_SHOP` を全 API に、/api/me の説明）, `docs/business-rules.md`（7 章：通行証が切れたときの動き、未決定の 2 つの状態）, `docs/requirements.md`（公開先：Lightsail・shinamono.mise-register.com・月の費用の目安。2026-12-01 決定）

- [ ] **Step 1: `docs/deploy.md` を書く**（運営者が上から順に行える形。各操作に「費用」「確かめ方」を書く。値は `<…>` の形で、本物の値を書かない）
  1. Cognito：ユーザープールを作る（東京・Essentials・自分で登録させない・ログイン ID の形）、ドメイン（Cognito のプレフィックス）、アプリのクライアント（公開クライアント・秘密なし・authorization code＋PKCE・scope openid profile・callback `https://shinamono.mise-register.com/auth/callback` と `http://localhost:5180/auth/callback`・ログアウト後 `https://shinamono.mise-register.com/` と `http://localhost:5180/`）、店主のアカウントを作って sub を控える。日本語表示とパスワードの決まりはこの画面で確かめて、business-rules に結果を書く欄を作る。
  2. Lightsail：東京・Linux（Ubuntu の LTS）・x86・月 7 ドル、固定 IP、ファイアウォール 80・443、22 は「Lightsail のブラウザの SSH に限る」、Docker の入れ方。
  3. Vercel の DNS：`shinamono` の A レコード → 固定 IP。`Resolve-DnsName shinamono.mise-register.com` で確かめる。
  4. PC：`deploy/.env.build` を作る → `pwsh deploy/build.ps1`。
  5. サーバー：ブラウザの SSH で tar.gz をアップロード → 展開 → `.env.prod` を作る（パスワードは長くランダムに）→ `docker compose -f compose.prod.yaml up -d --build`。
  6. お店と店主を入れる SQL（`INSERT INTO shops (name) VALUES ('<お店の名前>') RETURNING id;` と `INSERT INTO shop_users (user_sub, shop_id) VALUES ('<店主の sub>', <上の id>);`）。
  7. 控え：`backup.sh` を cron（毎晩 3 時）、Lightsail の自動スナップショットをオン（7 日分）。元に戻す手順 2 つ（書き出しから `pg_restore`／スナップショットから新しいサーバー）。
  8. 確かめる項目：https で開く・http は https に移る・ログイン → 商品の追加 → ログアウト・スマホでも・`Test-NetConnection shinamono.mise-register.com -Port 5432` と `-Port 8080` がつながらない・ログインせずに `/api/products` が 401。
  9. 更新のしかた（2 回目からの公開）と、止め方・費用を止める方法。
- [ ] **Step 2: 資料を直す**（上の Modify の 4 つ）。openapi は Redocly がなければ YAML として読めることだけ確かめる。
- [ ] **Step 3: 全体を確かめる** — `pwsh backend/run-tests.ps1`・`pwsh database/run-db-tests.ps1`・`cd frontend; npm test; npm run lint`・`pwsh frontend/e2e/run.ps1`（84）がすべて合格。`git grep -n -i -E "amazonaws.com/ap-northeast-1_[A-Za-z0-9]+|AKIA[0-9A-Z]{16}"` が 0 件。
- [ ] **Step 4: コミット** — 「手順書：Cognito・Lightsail・DNS・控え・確かめ方／資料を公開の形に合わせる」
