#!/usr/bin/env bash
# Builds monitord for Android and packages it into the Kotlin shell APK.
# The Go binary is static (CGO_ENABLED=0) and shipped as jniLibs/<abi>/libmonitord.so.
#
#   VERSION=v1.2.3 ./scripts/build-android-server.sh [assembleRelease|assembleDebug]
#
# Requires: Go, JDK 17, ANDROID_HOME (SDK 35 / build-tools 35). Output: android/app/build/outputs/apk/
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
TASK=${1:-assembleRelease}
COMMIT=$(git rev-parse HEAD 2>/dev/null || true)
RELEASE_BUILD=0
case "$VERSION" in
  v[0-9]*.[0-9]*.[0-9]*) RELEASE_BUILD=1 ;;
  [0-9]*.[0-9]*.[0-9]*) RELEASE_BUILD=1 ;;
esac
# Stamp bare semver into the binary (strip leading v) to match package-server-release.
VERSION_LDFLAGS=${VERSION#v}
BUILD_DIRTY=false
if [[ -n "$(git status --porcelain --untracked-files=no 2>/dev/null || true)" ]]; then
  BUILD_DIRTY=true
fi
if [[ -n "${SOURCE_DATE_EPOCH:-}" ]]; then
  BUILD_TIME="$(date -u -d "@${SOURCE_DATE_EPOCH}" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -r "${SOURCE_DATE_EPOCH}" +%Y-%m-%dT%H:%M:%SZ)"
else
  BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
fi
if [[ "$RELEASE_BUILD" -eq 1 ]]; then
  BUILD_DIRTY=false
fi
LDFLAGS="-s -w -X main.version=$VERSION_LDFLAGS -X main.commit=$COMMIT -X main.releaseBuild=$RELEASE_BUILD -X main.buildTime=$BUILD_TIME -X main.dirty=$BUILD_DIRTY"
JNI=android/app/src/main/jniLibs

# arm64 only: Go can link android/arm64 statically without the NDK; android/amd64
# needs cgo, and x86_64 devices/emulators (API 30+) run arm64 via translation.
rm -rf "$JNI"
mkdir -p "$JNI/arm64-v8a"
(cd core && GOOS=android GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags "$LDFLAGS" -o "../$JNI/arm64-v8a/libmonitord.so" ./cmd/monitord)

# versionCode: monotonically increasing from the tag (v1.2.3 -> 1020003; minor < 100,
# patch < 10000), else 1. Must match the build number in .github/workflows/release.yml.
code=1
if [[ "$VERSION" =~ ^v?([0-9]+)\.([0-9]+)\.([0-9]+) ]]; then
  (( ${BASH_REMATCH[2]} < 100 && ${BASH_REMATCH[3]} < 10000 )) || { echo "version fields out of range: $VERSION" >&2; exit 1; }
  code=$(( ${BASH_REMATCH[1]} * 1000000 + ${BASH_REMATCH[2]} * 10000 + ${BASH_REMATCH[3]} ))
fi

(
  cd android
  args=(--no-daemon -q "$TASK" -PmonitorVersion="${VERSION#v}" -PmonitorVersionCode="$code")
  if [[ "${GITHUB_ACTIONS:-}" != true || ( "$TASK" != assembleDebug && "$TASK" != assembleRelease ) ]]; then
    exec ./gradlew "${args[@]}"
  fi

  # A cold runner can be rate-limited while resolving Maven dependencies.
  # Retry the Gradle assembly once, never the Go build, signing or publication.
  log=$(mktemp "${TMPDIR:-/tmp}/monitor-gradle.XXXXXX")
  trap 'rm -f "$log"' EXIT
  if ./gradlew "${args[@]}" 2>&1 | tee "$log"; then
    exit 0
  else
    result=$?
  fi
  if ! grep -Eq 'Could not (GET|HEAD) .*Received status code 429 from server' "$log"; then
    exit "$result"
  fi
  echo "::warning::Gradle dependency request rate limited (HTTP 429). Retrying assembly once in 30 seconds."
  sleep 30
  ./gradlew "${args[@]}"
)
ls -1 android/app/build/outputs/apk/*/*.apk
