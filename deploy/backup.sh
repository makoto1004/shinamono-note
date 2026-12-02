#!/usr/bin/env bash
# 毎晩のデータベースの書き出し（cron から動かす）。
# 展開したフォルダー（compose.prod.yaml のある場所）の中のこのファイルを、そのまま実行する。
set -euo pipefail

cd "$(dirname "$0")"
DIR="$HOME/backups"
mkdir -p "$DIR"
OUT="$DIR/shinamono-$(date +%F).dump"

# 書き出しの途中で失敗したら、中途半端なファイルを残さず、0 以外で終わる
if ! docker compose -f compose.prod.yaml exec -T db pg_dump -U sorosoro -Fc sorosoro > "$OUT.tmp"; then
  rm -f "$OUT.tmp"
  echo "バックアップに失敗しました" >&2
  exit 1
fi
mv "$OUT.tmp" "$OUT"

# 7 日より古いものを消す
find "$DIR" -name 'shinamono-*.dump' -mtime +7 -delete
echo "バックアップしました：$OUT"
