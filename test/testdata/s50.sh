#!/bin/sh
# Run from the repository root. No release service, daily install or checkout.
set -eu
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
: "${TSDO_TEST_CANDIDATE:?set to an isolated release-local directory}"
case "$TSDO_TEST_CANDIDATE" in /*) ;; *) echo 'Use an absolute candidate directory' >&2; exit 1;; esac
[ "$(go env GOOS)/$(go env GOARCH)" = darwin/arm64 ] && [ -x /usr/bin/sandbox-exec ] || {
 echo 'S50 requires a native macOS arm64 sandbox' >&2
 exit 1
}
rev=$(git rev-parse 'v0.1.4^{commit}')
[ "$rev" = 6cb6db9f6575f60bc426ed81ad1d11472bc357ec ] || exit 1
date=$(git show -s --format=%cI "$rev")
make verify-local DIST="$TSDO_TEST_CANDIDATE" VERSION=v0.2.0-rc.1
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
trap 'exit 1' HUP INT TERM
export TSDO_S50_LEGACY="$root" TSDO_STATE_DIR="$root/state" TSDO_REMINDER_DIR="$root/client"
# Same source and capabilities, different embedded version. The temporary
# compatibility fixture never enters the primary candidate directory.
make release-local verify-local DIST="$root/successor" VERSION=v0.2.0-rc.2
mkdir "$root/src"
git archive -o "$root/tag.tar" "$rev"
tar -xf "$root/tag.tar" -C "$root/src"
cp -R test/testdata/s50legacy "$root/src/"
(
 cd "$root/src"
 export CGO_ENABLED=0
 go mod verify
 make build-all DIST="$root" VERSION=v0.1.4 COMMIT="$rev" DATE="$date"
 go build -ldflags "-X tsdo/internal/buildinfo.Version=v0.1.4" -o "$root/driver" ./s50legacy
 go build -tags lite -ldflags "-X tsdo/internal/buildinfo.Version=v0.1.4" -o "$root/driver-lite" ./s50legacy
)
go test -race -count=1 -tags s50 -timeout=240s -run '^TestS50LegacyWire$' -v ./internal/sync
go test -race -count=1 -tags s50 -timeout=300s -run '^TestS50(Legacy(Sync|SharedProgram|Conversion.*|CompatibleResume)?|Managed(Replacement|Original))$' ./test
