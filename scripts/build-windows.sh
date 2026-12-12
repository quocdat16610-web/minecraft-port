#!/usr/bin/env bash
# Build bản portable cho Windows 64-bit: dist/CrossplayHost-Windows.zip
# Cần Go 1.24+ (chạy được trên Linux/macOS/Windows).
set -euo pipefail
cd "$(dirname "$0")/.."
OUT=dist/CrossplayHost-Windows
rm -rf "$OUT" && mkdir -p "$OUT"
(cd core && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o "../$OUT/CrossplayHost.exe" ./cmd/crossplay)
cp docs/HUONG-DAN.md "$OUT/HUONG-DAN.md"
(cd dist && rm -f CrossplayHost-Windows.zip && zip -qr9 CrossplayHost-Windows.zip CrossplayHost-Windows)
echo "OK: dist/CrossplayHost-Windows.zip"
