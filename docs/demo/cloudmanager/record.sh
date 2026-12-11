#!/usr/bin/env bash
# Records the Cloud Manager demo GIFs from their tapes (all, or the ones named, e.g. 'publish') against the synthetic Cloud Manager of './fake'; run it with 'mise run demo:cm'.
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
export AEM_CONFIG_FILE="$demo/aem.yml" DEMO_DIR="$work/project" DEMO_BIN="$work/bin" GIT_SSL_CAINFO="$work/git.pem"

# The project of the publish demo: an AEM project in its own git, committed, with build output git ignores; fixed
# identities and dates keep the published commit the same
(
  export GIT_AUTHOR_NAME="Acme Developer" GIT_AUTHOR_EMAIL=dev@acme.example GIT_AUTHOR_DATE="2026-12-01T10:00:00+01:00"
  export GIT_COMMITTER_NAME="Acme Developer" GIT_COMMITTER_EMAIL=dev@acme.example GIT_COMMITTER_DATE="2026-12-01T10:00:00+01:00"
  cd "$work/project"
  mkdir -p core/src/main/java/com/acme/core ui.apps/src/main/content dispatcher/src core/target
  echo '<project><artifactId>acme</artifactId></project>' >pom.xml
  echo 'package com.acme.core;' >core/src/main/java/com/acme/core/LoginForm.java
  echo '<jcr:root/>' >ui.apps/src/main/content/.content.xml
  echo 'Include conf.d/*.conf' >dispatcher/src/httpd.conf
  echo 'target/' >.gitignore
  git init --quiet --initial-branch=main && git add . && git -c commit.gpgSign=false commit --quiet -m "Release 1.4: login redirect"
  echo 'built' >core/target/acme-core.jar
)
# Every demo gets a fresh fake, as the demos change its state
tapes=("$@")
[ ${#tapes[@]} -gt 0 ] || tapes=(release failure publish)
for tape in "${tapes[@]}"; do
  rm -rf "$work/git"
  "$work/bin/fake" -git-root "$work/git" -ca-file "$work/git.pem" >"$work/fake.log" 2>&1 &
  fake=$!
  vhs "$demo/$tape.tape"
  kill "$fake"
  wait "$fake" 2>/dev/null || true
done
