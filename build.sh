#!/usr/bin/env bash
# Build trm for the selected platforms and architectures with
# CGO_ENABLED=0. Outputs go to ./dist/trm-<platform>-<arch>[.exe].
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

mkdir -p dist

# Targets that build with the current dependencies and CGO disabled. Targets
# that require cgo (iOS, android/386, android/amd64, android/arm) and targets
# with unsupported terminal dependencies (aix, solaris, illumos, dragonfly,
# plan9, js, wasip1) are not included.
targets=(
	linux/amd64
	linux/arm64
	linux/arm
	linux/386
	linux/loong64
	linux/riscv64
	windows/amd64
	windows/arm64
	windows/386
	darwin/amd64
	darwin/arm64
	android/arm64
	freebsd/amd64
	freebsd/arm64
	freebsd/arm
	freebsd/386
)

for target in "${targets[@]}"; do
	goos="${target%/*}"
	goarch="${target#*/}"
	suffix=""
	if [ "$goos" = "windows" ]; then
		suffix=".exe"
	fi
	out="dist/trm-${goos}-${goarch}${suffix}"
	echo "==> ${goos}/${goarch} -> ${out}"
	CGO_ENABLED=0 GO111MODULE=on GOOS="$goos" GOARCH="$goarch" \
		go build -modfile="$tmpdir/trm.mod" -o "$out" .
done

echo "Built ${#targets[@]} targets in ./dist"
