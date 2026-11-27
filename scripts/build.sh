#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:-0.1.0-dev}
[[ $# -le 1 && "$version" =~ ^0\.[0-9]+\.[0-9]+(-[A-Za-z0-9]+([.-][A-Za-z0-9]+)*)?$ ]] || exit 2
mkdir -p bin
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
for name in cli runtime host-agent guest-agent control-plane; do
  output=$name
  [[ "$name" != cli ]] || output=agent-runtime
  go build -trimpath -buildvcs=false \
    -ldflags="-s -w -X example.org/agent-runtime/pkg/api.Version=$version" \
    -o "bin/$output" "./cmd/$name"
done
