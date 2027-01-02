#!/bin/sh
# Run from the repository root with locally installed Playwright and Chromium.
# No npx, browser installation, release service or existing user profile.
set -eu
export GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local GOWORK=off
: "${TSDO_TEST_CANDIDATE:?set to an isolated release-local directory}"
case "$TSDO_TEST_CANDIDATE" in /*) ;; *) echo 'Use an absolute candidate directory' >&2; exit 1;; esac
[ "$(go env GOOS)/$(go env GOARCH)" = darwin/arm64 ] && [ -x /usr/bin/sandbox-exec ] && [ "$(id -u)" != 0 ] || {
 echo 'S50 clients require native macOS arm64, sandbox-exec and a non-root user' >&2
 exit 1
}
command -v python3 >/dev/null
command -v node >/dev/null
: "${PLAYWRIGHT_BROWSERS_PATH:=$HOME/Library/Caches/ms-playwright}"
export PLAYWRIGHT_BROWSERS_PATH
# The user may point to an offline installation, including a CLI dependency.
TSDO_PLAYWRIGHT_CORE=$(node -e '
  const fs = require("node:fs");
  const path = require("node:path");
  const configured = process.env.TSDO_PLAYWRIGHT_CORE;
  const pkg = configured || "playwright-core";
  if (configured && !path.isAbsolute(configured)) process.exit(1);
  try {
    const entry = require.resolve(pkg);
    if (!fs.existsSync(require(entry).chromium.executablePath())) process.exit(1);
    console.log(entry);
  } catch { process.exit(1); }
') || { echo 'Set TSDO_PLAYWRIGHT_CORE to a local Playwright Core package with its matching Chromium' >&2; exit 1; }
export TSDO_PLAYWRIGHT_CORE
make verify-local DIST="$TSDO_TEST_CANDIDATE" VERSION=v0.2.0-rc.1
go test -race -count=1 -tags s50 -timeout=480s -run '^TestS50(Shared|Browser|Interrupted|TerminalRecovery|StartReplacement|Limits|Uninstall|RequestLimits|Send|Progress|Retired|LocalShutdown)$' ./test
