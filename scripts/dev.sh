#!/usr/bin/env sh
# v2.0 (M7) dev loop for Linux and macOS: build or run the Tauri app.
#   scripts/dev.sh build   # npm run build + cargo build -p interm-app (target/debug/interm)
#   scripts/dev.sh run     # tauri dev (Vite + live rebuild)
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
case "${1:-run}" in
  build)
    (cd "$root/frontend" && npm run build)
    (cd "$root" && cargo build -p interm-app)
    ;;
  run)
    cd "$root/crates/interm-app"
    exec "$root/frontend/node_modules/.bin/tauri" dev
    ;;
  *)
    echo "usage: $0 [build|run]" >&2
    exit 2
    ;;
esac
