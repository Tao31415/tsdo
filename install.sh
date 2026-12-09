#!/bin/sh
# Install the latest tsdo release (or a pinned version) from GitHub.
#   curl -fsSL .../install.sh | sh
# Environment: TSDO_UPDATE_REPO=owner/repo, TSDO_VERSION=vX.Y.Z,
#              TSDO_INSTALL_DIR=/path/to/bin
set -eu

REPO="${TSDO_UPDATE_REPO:-Tao31415/tsdo}"
VERSION="${TSDO_VERSION:-latest}"
VARIANT="full"
DEST="${TSDO_INSTALL_DIR:-$HOME/.local/bin}"

usage() {
	cat <<EOF
usage: install.sh [--full|--lite] [--version vX.Y.Z] [--help]

  --full    embedded tsnet build (default)
  --lite    smaller build that uses an installed tailscaled
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
		--full) VARIANT="full" ;;
		--lite) VARIANT="lite" ;;
		--version)
			[ $# -ge 2 ] || { echo "--version needs a value" >&2; exit 1; }
			VERSION="$2"
			shift
			;;
		-h|--help) usage; exit 0 ;;
		*) echo "unknown option: $1" >&2; usage >&2; exit 1 ;;
	esac
	shift
done

case "$(uname -s)" in
	Linux) plat="linux" ;;
	Darwin) plat="macos" ;;
	MINGW*|MSYS*|CYGWIN*) plat="windows" ;;
	*) echo "unsupported OS: $(uname -s)" >&2; exit 1 ;;
esac
case "$(uname -m)" in
	x86_64|amd64) arch="x86_64" ;;
	arm64|aarch64) arch="arm64" ;;
	*) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

suffix=""
[ "$VARIANT" = "lite" ] && suffix="-lite"
ext=""
[ "$plat" = "windows" ] && ext=".exe"
asset="tsdo-${plat}-${arch}${suffix}${ext}"
bin="tsdo${ext}"

if [ "$VERSION" = "latest" ]; then
	base="https://github.com/${REPO}/releases/latest/download"
else
	base="https://github.com/${REPO}/releases/download/${VERSION}"
fi

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT HUP INT TERM

echo "downloading ${asset} from ${REPO} ..."
if command -v curl >/dev/null 2>&1; then
	curl -fsSL "${base}/${asset}" -o "${tmpdir}/${asset}"
elif command -v wget >/dev/null 2>&1; then
	wget -q "${base}/${asset}" -O "${tmpdir}/${asset}"
else
	echo "curl or wget is required" >&2
	exit 1
fi

if curl -fsSL "${base}/checksums.txt" -o "${tmpdir}/checksums.txt" 2>/dev/null ||
	wget -q "${base}/checksums.txt" -O "${tmpdir}/checksums.txt" 2>/dev/null; then
	want=$(awk -v a="${asset}" '{ n=$2; sub(/^\*/, "", n); if (n==a) { print $1; exit } }' "${tmpdir}/checksums.txt")
	if [ -n "$want" ]; then
		if command -v sha256sum >/dev/null 2>&1; then
			got=$(sha256sum "${tmpdir}/${asset}" | awk '{print $1}')
		else
			got=$(shasum -a 256 "${tmpdir}/${asset}" | awk '{print $1}')
		fi
		if [ "$got" != "$want" ]; then
			echo "checksum mismatch: expected ${want}, got ${got}" >&2
			exit 1
		fi
		echo "checksum ok"
	else
		echo "warning: ${asset} not listed in checksums.txt" >&2
	fi
else
	echo "warning: no checksums.txt in release; skipping verification" >&2
fi

mkdir -p "$DEST"
if command -v install >/dev/null 2>&1; then
	install -m 755 "${tmpdir}/${asset}" "${DEST}/${bin}"
else
	cp "${tmpdir}/${asset}" "${DEST}/${bin}"
	chmod 755 "${DEST}/${bin}"
fi
echo "installed ${DEST}/${bin}"

case ":${PATH}:" in
	*":${DEST}:"*) ;;
	*) echo "warning: ${DEST} is not on PATH; add it to use tsdo" >&2 ;;
esac
