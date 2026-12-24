#!/bin/sh
set -eu

export PATH="$PATH:/usr/local/go/bin:/opt/homebrew/bin:$HOME/go/bin"

root=$(cd "$(dirname "$0")/.." && pwd)
sdk=${PLATFORM_NAME:-iphoneos}
output=${BUILT_PRODUCTS_DIR:-$root/ios/build/$sdk}
version=${MARKETING_VERSION:-0.1.0-dev}
minimum=${IPHONEOS_DEPLOYMENT_TARGET:-27.0}
sysroot=$(xcrun --sdk "$sdk" --show-sdk-path)

case $sdk in
	iphonesimulator) target=arm64-apple-ios$minimum-simulator ;;
	*) target=arm64-apple-ios$minimum ;;
esac

flags="-isysroot $sysroot -target $target"
mkdir -p "$output"
cd "$root"

CGO_ENABLED=1 GOOS=ios GOARCH=arm64 \
	CC="$(xcrun --sdk "$sdk" --find clang)" \
	CGO_CFLAGS="$flags" CGO_LDFLAGS="$flags" \
	SDKROOT="$sysroot" \
	go build -trimpath -buildmode=c-archive \
	-ldflags "-s -w -X github.com/windgatesh/windgate/internal/core/version.Version=$version" \
	-o "$output/libwindgate.a" ./cmd/windgate-ios
