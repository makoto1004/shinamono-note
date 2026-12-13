#!/usr/bin/env bash
# 毎朝の残り少ない商品のメール通知（cron から動かす。2026-12-13）。
# 展開したフォルダー（compose.prod.yaml のある場所）の中のこのファイルを、そのまま実行する。
# 引数はそのまま api の notify に渡す（例：bash notify.sh --dry-run で、送らずに文だけを見る）。
# 送り先・パスワードは .env.prod にあり、api のコンテナが読んでいる。ここには書かない。
set -uo pipefail

cd "$(dirname "$0")"
echo "---- $(date '+%F %T %Z')"
if ! docker compose -f compose.prod.yaml exec -T api /api notify "$@"; then
  echo "メール通知に失敗しました" >&2
  exit 1
fi
