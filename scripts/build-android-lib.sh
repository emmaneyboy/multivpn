#!/usr/bin/env bash
# Build the gomobile Android AAR for pkg/api (arm64-v8a) into app/libs/dnstt.aar.
# Requires Go 1.27.x, Android SDK, NDK (ANDROID_HOME or ANDROID_SDK_ROOT with an
# installed NDK; optionally ANDROID_NDK_HOME), and network access for go tooling.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

ANDROID_HOME="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
if [ -z "$ANDROID_HOME" ]; then
  echo "ERROR: ANDROID_HOME or ANDROID_SDK_ROOT must point to the Android SDK" >&2
  exit 1
fi
export ANDROID_HOME
export ANDROID_SDK_ROOT="$ANDROID_HOME"
if [ -z "${ANDROID_NDK_HOME:-}" ]; then
  # Pick the highest installed NDK if the environment does not pin one.
  ndk_dir="$(find "$ANDROID_HOME/ndk" -mindepth 1 -maxdepth 1 -type d 2>/dev/null | sort -V | tail -n 1 || true)"
  if [ -n "$ndk_dir" ]; then
    export ANDROID_NDK_HOME="$ndk_dir"
  fi
fi
echo "Go: $(go version)"
echo "ANDROID_HOME=$ANDROID_HOME ANDROID_NDK_HOME=${ANDROID_NDK_HOME:-unset}"

MOBILE_VERSION="v0.0.0-20261210021432-8278c22f72ca"
export PATH="$(go env GOPATH)/bin:$PATH"
# Install the pinned gomobile/gobind tools (do not use `gomobile init`, which
# would install gobind@latest and overwrite the pinned version).
go install "golang.org/x/mobile/cmd/gobind@${MOBILE_VERSION}"
go install "golang.org/x/mobile/cmd/gomobile@${MOBILE_VERSION}"
# gomobile only checks that $GOPATH/pkg/gomobile exists.
mkdir -p "$(go env GOPATH)/pkg/gomobile"

mkdir -p "$ROOT/app/libs"
rm -f "$ROOT/app/libs/dnstt.aar" "$ROOT/app/libs/dnstt-sources.jar"

# Run gomobile from tools/gomobile so the tool's own golang.org/x/mobile
# dependency graph is isolated from the client module's pinned upstream
# dependencies. -javapkg=com.dnsttgo puts the generated classes in
# com.dnsttgo.api (class Api with static factories, and class Handle).
(
  cd "$ROOT/tools/gomobile"
  gomobile bind \
    -target=android/arm64 \
    -androidapi 24 \
    -javapkg=com.dnsttgo \
    -ldflags="-s -w" \
    -o "$ROOT/app/libs/dnstt.aar" \
    example.com/dnstt-go/pkg/api
)

if [ ! -s "$ROOT/app/libs/dnstt.aar" ]; then
  echo "ERROR: gomobile did not produce app/libs/dnstt.aar" >&2
  exit 1
fi
ls -lh "$ROOT/app/libs/dnstt.aar"
