#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 2 ]; then
  echo "usage: $0 <new-or-empty-output-dir> <lionrpa-workflows-root>" >&2
  exit 2
fi

REPO_ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
OUT_ARG=$1
WORKFLOWS_ARG=$2
if [ ! -d "$WORKFLOWS_ARG" ]; then
  echo "workflows root does not exist: $WORKFLOWS_ARG" >&2
  exit 1
fi
if [ -e "$OUT_ARG" ]; then
  if [ ! -d "$OUT_ARG" ] || [ -n "$(find "$OUT_ARG" -mindepth 1 -maxdepth 1 -print -quit)" ]; then
    echo "output directory must be new or empty: $OUT_ARG" >&2
    exit 1
  fi
else
  mkdir -p "$OUT_ARG"
fi
OUT=$(CDPATH= cd -- "$OUT_ARG" && pwd)
WORKFLOWS=$(CDPATH= cd -- "$WORKFLOWS_ARG" && pwd)

export GOWORK=off
export CGO_ENABLED="${CGO_ENABLED:-0}"
cd "$REPO_ROOT"
mkdir -p "$OUT/bin" "$OUT/config"

for name in \
  lionrpa-dataset-api \
  lionrpa-dataset-backfill \
  lionrpa-status \
  lionrpa-backup \
  lionrpa-restore \
  lionrpa-media-archive; do
  go build -trimpath -o "$OUT/bin/$name" "./cmd/$name"
done

for name in \
  wechat-account-api \
  wechat-account-admin \
  wechat-account-keeper \
  wechat-task-enqueue \
  wechat-task-worker; do
  (cd "$WORKFLOWS/wechat" && go build -trimpath -o "$OUT/bin/$name" "./cmd/$name")
done

(cd "$WORKFLOWS/xiaohongshu" && go build -trimpath -o "$OUT/bin/xiaohongshu-task-worker" ./cmd/xiaohongshu-task-worker)

cp "$REPO_ROOT/deploy/config/rpa.production.example.json" "$OUT/config/rpa.example.json"
cp "$WORKFLOWS/wechat/configs/wechat.example.json" "$OUT/config/wechat.example.json"
cp "$WORKFLOWS/xiaohongshu/configs/xiaohongshu.example.json" "$OUT/config/xiaohongshu.example.json"
cp -R "$REPO_ROOT/deploy/env" "$OUT/"
cp -R "$REPO_ROOT/deploy/systemd" "$OUT/"
cp -R "$REPO_ROOT/deploy/nginx" "$OUT/"
cp -R "$REPO_ROOT/deploy/logrotate" "$OUT/"
cp "$REPO_ROOT/deploy/README.md" "$OUT/README.md"

if command -v git >/dev/null 2>&1; then
  (cd "$REPO_ROOT" && git describe --tags --always --dirty 2>/dev/null) > "$OUT/CORE_VERSION" || echo unknown > "$OUT/CORE_VERSION"
  (cd "$WORKFLOWS" && git describe --tags --always --dirty 2>/dev/null) > "$OUT/WORKFLOWS_VERSION" || echo unknown > "$OUT/WORKFLOWS_VERSION"
else
  echo unknown > "$OUT/CORE_VERSION"
  echo unknown > "$OUT/WORKFLOWS_VERSION"
fi

echo "built LionRPA bundle: $OUT"
