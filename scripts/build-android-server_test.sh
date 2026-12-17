#!/usr/bin/env bash
# Exercise the real assembly wrapper without network, Gradle or the Android SDK.
set -euo pipefail
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
mkdir -p "$root"/{scripts,core,android,bin}
cp "$(dirname "$0")/build-android-server.sh" "$root/scripts/"
cd "$root"
export PATH="$root/bin:$PATH" VERSION=v3.0.25 TMPDIR="$root"
printf '#!/bin/sh\necho go >> ../events\n' > bin/go
printf '#!/bin/sh\necho "wait $1" >> events\n' > bin/sleep
cat > android/gradlew <<'EOF'
#!/usr/bin/env bash
set -eu
test "$*" = "--no-daemon -q $TASK -PmonitorVersion=3.0.25 -PmonitorVersionCode=3000025"
echo gradle >> events
if [[ "$MODE" == pass ]] || [[ "$MODE" == recover && -f attempted ]]; then
  mkdir -p app/build/outputs/apk/debug
  touch app/build/outputs/apk/debug/app-debug.apk
  exit 0
fi
touch attempted
case "$MODE" in
  compile) echo 'source.kt:429: error' >&2 ;;
  forbidden) echo "Could not GET 'https://example.invalid/artifact'. Received status code 403 from server" >&2 ;;
  *) echo "Could not GET 'https://example.invalid/artifact'. Received status code 429 from server: Too Many Requests" >&2 ;;
esac
exit 17
EOF
chmod +x android/gradlew bin/go bin/sleep

verify_build() {
  local mode=$1 ci=$2 task=$3 expected=$4 calls=$5 result=0
  rm -f android/events android/attempted events
  MODE=$mode GITHUB_ACTIONS=$ci TASK=$task bash scripts/build-android-server.sh "$task" >log 2>&1 || result=$?
  if [[ $result != "$expected" || "$(cat events)" != go || "$(paste -sd ',' android/events)" != "$calls" ]]; then
    cat log
    echo "unexpected build for $mode, CI=$ci, task=$task, exit=$result" >&2
    exit 1
  fi
}
verify_build pass true assembleDebug 0 gradle
verify_build recover true assembleDebug 0 'gradle,wait 30,gradle'
verify_build permanent true assembleRelease 17 'gradle,wait 30,gradle'
verify_build compile true assembleDebug 17 gradle
verify_build forbidden true assembleRelease 17 gradle
verify_build permanent false assembleDebug 17 gradle
verify_build permanent true custom 17 gradle
echo 'Android server assembly retry checks passed'
