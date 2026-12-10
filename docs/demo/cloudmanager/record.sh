#!/usr/bin/env bash
# Records the Cloud Manager demo GIFs from their tapes against the synthetic Cloud Manager of './fake'; run it with 'mise run demo:cm'.
set -euo pipefail

for tool in ttyd ffmpeg; do
  command -v "$tool" >/dev/null || { echo "VHS needs '$tool' on the PATH, e.g. with mise or Homebrew" >&2; exit 1; }
done

demo=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
fake=""
trap 'kill "$fake" 2>/dev/null || true; rm -rf "$work"' EXIT

go build -o "$work/bin/aem" ./cmd/aem
go build -o "$work/bin/fake" "$demo/fake"

# Only the demo config counts: the developer's own Cloud Manager variables (e.g. from '.env') would win over it
unset $(compgen -e | grep '^AEM_CM_' || true)
mkdir -p "$work/project"
export AEM_CONFIG_FILE="$demo/aem.yml" DEMO_DIR="$work/project" DEMO_BIN="$work/bin"
# Every demo gets a fresh fake, as the demos change its state
for tape in release failure; do
  "$work/bin/fake" >"$work/fake.log" 2>&1 &
  fake=$!
  vhs "$demo/$tape.tape"
  kill "$fake"
  wait "$fake" 2>/dev/null || true
done
