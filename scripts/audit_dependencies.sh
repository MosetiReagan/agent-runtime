#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

go list -m -json all
govulncheck -json ./...
(
  cd sdk/typescript
  npm audit --package-lock-only --ignore-scripts --json
)
