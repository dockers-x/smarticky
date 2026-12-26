#!/usr/bin/env bash
# One target per invocation. Only release-ready files go in release-assets/.
set -euo pipefail
cd "$(dirname "$0")/../native"
target=${1:?expected linux_x64, windows_x64, macos_universal or android_arm64}
version=$(awk '/^version:/ {print $2}' nsgo.yaml)
if [[ ${GITHUB_REF:-} == refs/tags/* && $GITHUB_REF != "refs/tags/v$version" ]]; then
  echo 'Tag does not match native/nsgo.yaml' >&2
  exit 1
fi
out="$PWD/dist/$target"
stage=../release-assets
flags=(-release -installers)
case "$target" in
  linux_x64) suffix=linux-x64.deb ;;
  windows_x64) suffix=windows-x64-setup.exe ;;
  macos_universal) suffix=macos-universal.dmg ;;
  android_arm64)
    suffix=android-arm64.apk
    if [[ -n ${ANDROID_KEYSTORE:-} ]]; then
      : "${NSGO_KEYSTORE_PASSWORD:?keystore needs a password}"
      flags+=(-keystore "$ANDROID_KEYSTORE")
      if [[ -n ${ANDROID_KEY_ALIAS:-} ]]; then flags+=(-key-alias "$ANDROID_KEY_ALIAS"); fi
    else
      # Use a separate application ID and output directory. Never publish a
      # debug-signed APK as an upgrade for the production app.
      stage=dist/preview
      flags+=(-id com.smarticky.notes.preview)
    fi ;;
  *) echo "unsupported target: $target" >&2; exit 2 ;;
esac
mkdir -p "$stage"
dest="$stage/smarticky-client-$suffix"
rm -f "$dest"
"${NSGO:-nsgo}" build -target "$target" -output "$out" "${flags[@]}" .
file="$out/releases/smarticky-notes-$version-$suffix"
test -s "$file"
case "$target" in
  linux_x64) ar t "$file" | grep -q '^data.tar' ;;
  windows_x64) test "$(head -c2 "$file")" = MZ ;;
  macos_universal)
    hdiutil verify "$file"
    mount=$(mktemp -d)
    trap 'hdiutil detach "$mount" || rmdir "$mount"' EXIT
    hdiutil attach -nobrowse -readonly -mountpoint "$mount" "$file"
    app="$mount/Smarticky Notes.app"
    codesign --verify --verbose "$app"
    bin=$(/usr/libexec/PlistBuddy -c 'Print CFBundleExecutable' "$app/Contents/Info.plist")
    lipo "$app/Contents/MacOS/$bin" -verify_arch x86_64 arm64 ;;
  android_arm64) python3 -c 'import sys,zipfile; z=zipfile.ZipFile(sys.argv[1]); sys.exit(z.testzip() is not None or not {"AndroidManifest.xml","classes.dex"}.issubset(z.namelist()))' "$file" ;;
esac
cp "$file" "$dest"
echo "Ready: $dest"
