#!/bin/bash
# 在 macOS 上把 dist/ 里的产物打成 PMI.app 与 dmg。CI 里跑，也可本地跑。
set -euo pipefail

VERSION="${1:-0.0.0}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

APP="stage/PMI.app"
RES="$APP/Contents/Resources"
BIN="$RES/bin"

rm -rf stage icon.iconset
mkdir -p "$APP/Contents/MacOS" "$BIN"

echo "==> 组装 .app"
cp dist/pmi-gui "$APP/Contents/MacOS/pmi-gui"
chmod +x "$APP/Contents/MacOS/pmi-gui"
cp dist/pmi "$BIN/pmi"
for f in mihomo sing-box xray Country.mmdb geoip.dat geosite.dat; do
  [ -f "dist/$f" ] && cp "dist/$f" "$BIN/"
done
chmod +x "$BIN/pmi" "$BIN/mihomo" "$BIN/sing-box" "$BIN/xray"
sed "s/@VERSION@/$VERSION/g" package/Info.plist > "$APP/Contents/Info.plist"

echo "==> 生成 .icns"
mkdir -p icon.iconset
for s in 16 32 128 256 512; do
  sips -z $s $s assets/appicon.png --out "icon.iconset/icon_${s}x${s}.png" >/dev/null 2>&1
  d=$((s*2))
  sips -z $d $d assets/appicon.png --out "icon.iconset/icon_${s}x${s}@2x.png" >/dev/null 2>&1
done
iconutil -c icns icon.iconset -o "$RES/AppIcon.icns"

echo "==> 签名（ad-hoc，未公证）"
codesign --force --deep --sign - "$APP" 2>&1 | tail -2 || true

echo "==> 校验包内架构"
for f in "$APP/Contents/MacOS/pmi-gui" "$BIN/pmi" "$BIN/mihomo" "$BIN/sing-box" "$BIN/xray"; do
  printf '  %-34s %s\n' "$(basename "$f")" "$(file -b "$f" | cut -d, -f1)"
done
file "$APP/Contents/MacOS/pmi-gui" | grep -q x86_64 || { echo "!! pmi-gui 不是 x86_64"; exit 1; }

echo "==> 打 dmg"
DMG="dist/pmi-macos-x64-${VERSION}.dmg"
ln -s /Applications stage/Applications 2>/dev/null || true
cp package/README-macos.txt stage/使用说明.txt 2>/dev/null || true
hdiutil create -volname "PMI $VERSION" -srcfolder stage -ov -format UDZO "$DMG" >/dev/null
shasum -a 256 "$DMG" | tee dist/SHA256SUMS-macos.txt
echo "OK: $DMG"
