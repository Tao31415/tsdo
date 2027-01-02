#!/bin/sh
# Build isolated QA tools only. Never build or modify the releases under test.
set -eu
umask 077
export GOPROXY=off GOTOOLCHAIN=local GOWORK=off GOFLAGS='-mod=readonly -p=1'
repo=$(pwd -P)
notes="$repo/.scratch/tailcat/issues/23-s50-public"
src=$(cd "${1:?supply a clean checkout of the rc.3 commit}" && pwd -P)
out=$(cd "${2:?supply an empty output directory}" && pwd -P)
test -z "$(ls -A "$out")"
rev=70212b2a6ea8490502e4639c6fd5151841d7c4a5
pin=5361f5f13c271d06c059d1c3b10f1856b55196a0
old="$HOME/Downloads/tsdo-s50/$pin"
prior="$HOME/Downloads/tsdo-s50-public-qa/$pin"
batch="$HOME/Downloads/tsdo-s50/$rev/v0.2.0-rc.3"
test "$(git -C "$src" rev-parse HEAD)" = "$rev"
test -z "$(git -C "$src" status --porcelain=v1 -uall)"
test "$(git rev-parse 'v0.1.4^{commit}')" = 6cb6db9f6575f60bc426ed81ad1d11472bc357ec
test "$(go env GOVERSION)" = go1.27.5
verify() (
  cd "$1"
  test "$(shasum -a 256 SHA256SUMS | cut -d' ' -f1)" = "$2"
  shasum -a 256 -c SHA256SUMS
)
verify "$old" 73f1c90c7f7997639eecaadd226ff8a62c075ee4e33effcd8a369934a1ba26e9
verify "$prior" 98ffe13f048988f00f94978b56ad4bdda6f9eea3caa82581a42db5ee2a913920
verify "$batch" f7558a7da1bc06fdd66381e27a92ca0b60484fc369b68800956a1cc5a6ef2c93
tmp=$(mktemp -d "$out/tools.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
git archive -o "$tmp/legacy.tar" 'v0.1.4^{commit}'
mkdir "$tmp/legacy"
tar -xf "$tmp/legacy.tar" -C "$tmp/legacy"
cp -R "$notes/writer" "$tmp/legacy/s50writer"
(cd "$tmp/legacy" && go mod verify)
cp "$notes/runner/public_test.go" "$tmp"
(cd "$tmp" && patch -p1 < "$notes/rc3.patch")
test "$(shasum -a 256 "$tmp/public_test.go" | cut -d' ' -f1)" = 47821f548c37eac65fc2abf59190ac6e6cfd6ab9023cc60916ccd9bee5ae176b
for system in windows linux; do
  (
    export GOOS="$system" GOARCH=amd64 GOAMD64=v1 CGO_ENABLED=0
    suffix=
    if test "$system" = windows; then suffix=.exe; fi
    asset="tsdo-$system-x86_64"
    kit="$tmp/$system"
    mkdir "$kit"
    cp "$old/v0.1.4/$asset$suffix" "$kit/full$suffix"
    cp "$old/v0.1.4/$asset-lite$suffix" "$kit/lite$suffix"
    cp "$batch/dist/checksums.txt" "$batch/dist/$asset$suffix" "$kit"
    cd "$tmp/legacy"
    go vet ./s50writer
    go build -trimpath -buildvcs=false -ldflags '-s -w' -o "$kit/writer$suffix" ./s50writer
    for tool in writer full lite; do
      tar -xOzf "$prior/$system-amd64.tgz" "$tool$suffix" > "$tmp/control"
      cmp "$tmp/control" "$kit/$tool$suffix"
    done
    cd -P "$src"
    python3 - "$tmp" "$notes/runner/guard_${system}_test.go" <<'PY'
import json, sys
from pathlib import Path
tmp, guard = map(Path, sys.argv[1:])
files = [tmp / 'public_test.go', guard]
overlay = {str(Path('test', f.name).resolve()): str(f) for f in files}
assert not any(Path(p).exists() for p in overlay)
(tmp / 'overlay.json').write_text(json.dumps({'Replace': overlay}))
PY
    included=$(go list -overlay "$tmp/overlay.json" -tags s50public -f '{{.XTestGoFiles}}' ./test)
    for file in public_test.go "guard_${system}_test.go"; do
      echo "$included" | grep -qw "$file"
    done
    go vet -overlay "$tmp/overlay.json" -tags s50public ./test
    go test -trimpath -buildvcs=false -overlay "$tmp/overlay.json" -tags s50public -ldflags '-s -w' -c -o "$kit/runner$suffix" ./test
    cd "$kit"
    shasum -a 256 "full$suffix" "lite$suffix" "$asset$suffix" checksums.txt "writer$suffix" "runner$suffix" > inputs.sha256
    shasum -a 256 -c inputs.sha256
    python3 - "$out/$system-amd64.tgz" <<'PY'
import gzip, sys, tarfile
from pathlib import Path
with open(sys.argv[1], 'xb') as raw, gzip.GzipFile('', 'wb', fileobj=raw, mtime=0) as gz:
    with tarfile.open(fileobj=gz, mode='w', format=tarfile.USTAR_FORMAT) as tar:
        for p in sorted(Path('.').iterdir()):
            info = tarfile.TarInfo(p.name)
            info.size = p.stat().st_size
            info.mode = 0o600 if p.name in ('checksums.txt', 'inputs.sha256') else 0o700
            with p.open('rb') as data:
                tar.addfile(info, data)
PY
    shasum -a 256 inputs.sha256 "$out/$system-amd64.tgz"
  )
done
