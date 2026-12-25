#!/usr/bin/env bash
# Build the same self-contained bundle for GitHub Releases and SSH deployment.
set -euo pipefail
cd "$(dirname "$0")/.."
version=$(node -p 'require("./package.json").version')
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+$ && ${1:-v$version} == "v$version" ]] &&
  grep -Fxq "const version = \"$version\"" main.go &&
  node -e 'const l=require("./package-lock.json");if([l.version,l.packages[""].version].some(v=>v!==process.argv[1]))process.exit(1)' "$version" || {
    echo 'Release tag, Go and npm versions must agree' >&2; exit 1
  }
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
npm ci --no-audit --no-fund
npm test
go vet -tags nomsgpack ./...
export CGO_ENABLED=0 GOOS=linux GOARCH=amd64
go build -trimpath -buildvcs=false -tags nomsgpack -ldflags='-s -w' -o "$work/vgate" .
cp LICENSE deploy/{bt.py,install.sh,vgate-agent.service,vgate.conf} "$work/"
printf 'v%s\n' "$version" > "$work/VERSION"
cp dist/.vite/license.md "$work/FRONTEND-LICENSES.md"
{
  cat "$(go env GOROOT)/LICENSE"
  go list -tags nomsgpack -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}}{{end}}{{end}}' . |
    LC_ALL=C sort -u | while read -r name ver dir; do
      [[ -n $name ]] || continue
      printf '\n\n%s %s\n' "$name" "$ver"
      found=false
      for file in "$dir"/{LICENSE,License,LICENSE.md,COPYING,NOTICE}; do
        if [[ -f $file ]]; then cat "$file"; found=true; fi
      done
      if [[ $found != true ]]; then echo "Missing license: $name" >&2; exit 1; fi
    done
} > "$work/GO-LICENSES.txt"
asset=vgate-linux-amd64.tar.gz
out=$PWD/.vgate-release
mkdir -p "$out"
(
  cd "$work"
  files=(vgate bt.py install.sh vgate-agent.service vgate.conf VERSION LICENSE FRONTEND-LICENSES.md GO-LICENSES.txt)
  shasum -a 256 "${files[@]}" > SHA256SUMS
  # Don't publish the developer's local username, group or extended attributes.
  if [[ $(tar --version) == bsdtar* ]]; then
    owner=(--uid 0 --gid 0 --uname root --gname root)
  else
    owner=(--owner=0 --group=0 --numeric-owner)
  fi
  COPYFILE_DISABLE=1 tar "${owner[@]}" --format ustar -czf "$out/$asset" "${files[@]}" SHA256SUMS
)
(cd "$out" && shasum -a 256 "$asset" > "$asset.sha256")
echo "Built v$version: .vgate-release/$asset"
