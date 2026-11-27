#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p bin
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
for name in cli runtime host-agent guest-agent control-plane; do
  output=$name
  [[ "$name" != cli ]] || output=agent-runtime
  go build -trimpath -buildvcs=false -ldflags='-s -w' -o "bin/$output" "./cmd/$name"
done
