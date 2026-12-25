#!/usr/bin/env bash
# Run as root from a trusted GitHub checkout on the BT server.
set -euo pipefail
umask 077
cd "$(dirname "$0")/.."
host=${1:?usage: scripts/install-release.sh panel.example.org [vX.Y.Z]}
version=${2:-latest}
if [[ $# -gt 2 || ! $host =~ ^[a-z0-9][a-z0-9.-]+[a-z0-9]$ || ! $version =~ ^(latest|v[0-9]+\.[0-9]+\.[0-9]+)$ ]]; then
  echo 'Invalid domain or release version' >&2; exit 1
fi
if [[ $EUID != 0 || $(uname -sm) != 'Linux x86_64' ]]; then
  echo 'Requires root on Linux x86_64' >&2; exit 1
fi
origin=$(git remote get-url origin)
origin=${origin%.git}
if [[ ! $origin =~ ^(https://github\.com/|git@github\.com:)([a-zA-Z0-9-]+/[a-zA-Z0-9_.-]+)$ ]]; then
  echo 'Clone the public GitHub repository first' >&2; exit 1
fi
repo=${BASH_REMATCH[2]}
base="https://github.com/$repo/releases"
if [[ $version == latest ]]; then base+=/latest/download; else base+="/download/$version"; fi
work=$(mktemp -d /tmp/vgate.XXXXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
asset=vgate-linux-amd64.tar.gz
echo "Downloading $repo ($version)"
for f in "$asset.sha256" "$asset"; do
  curl --proto '=https' --proto-redir '=https' --retry 2 --connect-timeout 15 --max-time 300 -fsSL "$base/$f" -o "$f"
done
checksum=$(cat "$asset.sha256")
[[ $checksum =~ ^[0-9a-f]{64}\ \ vgate-linux-amd64\.tar\.gz$ ]] || { echo 'Invalid checksum file' >&2; exit 1; }
sha256sum -c "$asset.sha256"
tar --no-same-owner -xzf "$asset"
actual=$(cat VERSION)
[[ $actual =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ && ( $version == latest || $version == "$actual" ) ]] || { echo 'Unexpected release version' >&2; exit 1; }
echo "Installing vgate $actual"
bash ./install.sh "$host"
