#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
RAW_OUT_DIR="${1:-$ROOT_DIR/dist-prod}"
mkdir -p "$RAW_OUT_DIR"
OUT_DIR="$(cd "$RAW_OUT_DIR" && pwd)"

echo "[1/3] Building Go backend binary..."
mkdir -p "$OUT_DIR/backend" "$OUT_DIR/frontend"
(
  cd "$ROOT_DIR/backend"
  CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o "$OUT_DIR/backend/server" ./cmd/server
)

echo "[2/3] Building Angular production bundle..."
(
  cd "$ROOT_DIR/frontend"
  npm run build -- --configuration production
)
cp -r "$ROOT_DIR/frontend/dist/frontend/browser/." "$OUT_DIR/frontend/"

echo "[3/3] Copying deployment configs..."
cp "$ROOT_DIR/deploy/bare-metal/prolead-meet.service" "$OUT_DIR/"
cp "$ROOT_DIR/deploy/bare-metal/nginx-prolead.conf" "$OUT_DIR/"
cp "$ROOT_DIR/deploy/turnserver.conf" "$OUT_DIR/"
cp "$ROOT_DIR/.env.example" "$OUT_DIR/prolead.env.example"

echo "Done! Production bundle ready at: $OUT_DIR"
