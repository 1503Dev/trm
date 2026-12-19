#!/usr/bin/env bash
# Build trm for the current platform and architecture into dist/trm[.exe].
# The OS is detected from uname (Linux/macOS/BSD and similar Unix systems);
# the architecture is mapped from uname -m to Go's GOARCH names.
set -euo pipefail

cd "$(dirname "$0")"

if ! command -v go >/dev/null 2>&1; then
	echo "error: go toolchain not found in PATH" >&2
	exit 1
fi

# Go's file locking is not supported on some shared/Android filesystems. Build
# with a private copy of go.mod/go.sum so this script also works when the
# project lives on such storage.
tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/trm-build.XXXXXX")"
trap 'rm -rf "$tmpdir"' EXIT
cp go.mod "$tmpdir/trm.mod"
if [ -f go.sum ]; then
	cp go.sum "$tmpdir/trm.sum"
fi

goos=""
os_name="$(uname -s 2>/dev/null || true)"
case "$os_name" in
	Linux*) goos=linux ;;
	Darwin*) goos=darwin ;;
	FreeBSD*) goos=freebsd ;;
	NetBSD*) goos=netbsd ;;
	OpenBSD*) goos=openbsd ;;
	DragonFly*) goos=dragonfly ;;
	SunOS*) goos=solaris ;;
	MINGW*|MSYS*|CYGWIN*|Windows_NT) goos=windows ;;
esac
if [ -z "$goos" ]; then
	goos="$(go env GOHOSTOS)"
fi

goarch=""
machine="$(uname -m 2>/dev/null || true)"
case "$machine" in
	x86_64|amd64) goarch=amd64 ;;
	i386|i486|i586|i686|x86) goarch=386 ;;
	aarch64|arm64) goarch=arm64 ;;
	armv6*|armv7*|armv8l|arm) goarch=arm ;;
	riscv64) goarch=riscv64 ;;
	ppc64le) goarch=ppc64le ;;
	ppc64) goarch=ppc64 ;;
	s390x) goarch=s390x ;;
	loongarch64|loong64) goarch=loong64 ;;
	mipsel|mipsle) goarch=mipsle ;;
	mips64el) goarch=mips64le ;;
	mips) goarch=mips ;;
	mips64) goarch=mips64 ;;
esac
if [ -z "$goarch" ]; then
	goarch="$(go env GOHOSTARCH)"
fi

suffix=""
if [ "$goos" = "windows" ]; then
	suffix=".exe"
fi
out="dist/trm${suffix}"

mkdir -p dist
echo "Detected ${goos}/${goarch}"
echo "==> ${out}"
CGO_ENABLED=0 GO111MODULE=on GOOS="$goos" GOARCH="$goarch" \
	go build -modfile="$tmpdir/trm.mod" -o "$out" .
echo "Built ${out}"
