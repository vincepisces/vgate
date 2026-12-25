#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
target=${1:?usage: scripts/deploy.sh root@host panel.example.org}
host=${2:?missing panel domain}
[[ $target != -* && $host =~ ^[a-z0-9][a-z0-9.-]+[a-z0-9]$ ]] || exit 1
opts=(-o BatchMode=yes -o StrictHostKeyChecking=yes)
remote() { ssh "${opts[@]}" "$target" "$@"; }
work=$(mktemp -d)
cleanup() {
  if [[ ${dir:-} =~ ^/tmp/vgate\.[a-zA-Z0-9]+$ ]]; then remote "find '$dir' -maxdepth 1 -delete"; fi
  find "$work" -maxdepth 1 -delete
}
trap cleanup EXIT
./scripts/build-release.sh
(cd .vgate-release && shasum -a 256 -c vgate-linux-amd64.tar.gz.sha256)
tar -xzf .vgate-release/vgate-linux-amd64.tar.gz -C "$work"
dir=$(remote 'mktemp -d /tmp/vgate.XXXXXXXXXX')
[[ $dir =~ ^/tmp/vgate\.[a-zA-Z0-9]+$ ]] || exit 1
scp "${opts[@]}" -q "$work"/* "$target:$dir/"
remote "bash '$dir/install.sh' '$host'"
