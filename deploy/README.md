# deploy フォルダー

本番（Lightsail 1 台）に公開するためのファイル。

- `build.ps1`：PC で動かす。画面（`npm run build`）と Go（linux/amd64）をビルドし、`out/shinamono-<日時>.tar.gz` にまとめる。事前に `.env.build`（`.env.build.example` を見本に）を作る。
- `.env.build`：画面のビルド用の `VITE_*` の 3 つ。Git に入れない。
- `compose.prod.yaml`：サーバーで動かす db・api・caddy。tar.gz の直下に入る。
- `Caddyfile`：https の設定と、`/api/` は API、それ以外は画面を返す設定。
- `backup.sh`：毎晩のデータベースの書き出し（7 日分を残す）。サーバーの cron から動かす。
- `notify.sh`：毎朝の残り少ない商品のメール通知（2026-12-13）。サーバーの cron から動かす。`bash notify.sh --dry-run` で、送らずに文だけを見られる。
- `.env.prod.example`：サーバーに置く `.env.prod`（パスワードなど。Git に入れない）の見本。
- `out/`：できた tar.gz の置き場所。Git に入れない。
- `.dockerignore`：Docker のビルドに送るのを `api` だけにする（.env.prod などを送らない）。tar.gz の直下に入る。
- 更新のたびに、新しい tar.gz は毎回同じフォルダーに展開する。`.env.prod` もそのフォルダーに置いたままにする（フォルダーを変えると cron の場所もずれる。compose の `name: shinamono` でボリューム名は固定している）。

サーバーで動かすファイル（`*.sh`・`Caddyfile`・`*.yaml`）は、改行を LF にそろえる（`.gitattributes` と `build.ps1` で保証）。

詳しい手順（Cognito・サーバーの用意・公開・控え・更新のしかた）は `docs/deploy.md` にある。
