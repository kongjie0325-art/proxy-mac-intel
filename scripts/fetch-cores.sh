#!/usr/bin/env bash
# 按 cores.json 下载并校验三内核（固定版本 + 官方 SHA256）。
# 用法: scripts/fetch-cores.sh <darwin-amd64|windows-amd64|linux-amd64|linux-arm64> <输出目录>
#   STRICT_GEO=1 时 geodata 校验失败也退出非 0（默认只告警，因为 meta-rules-dat 是滚动 latest）
set -euo pipefail
# Windows 的 python 默认用 cp1252 读文件，cores.json 里有中文注释 → 必须强制 UTF-8
export PYTHONUTF8=1
export PYTHONIOENCODING=utf-8

PLATFORM="${1:-}"
OUT="${2:-}"
if [ -z "$PLATFORM" ] || [ -z "$OUT" ]; then
  echo "用法: $0 <darwin-amd64|windows-amd64|linux-amd64|linux-arm64> <输出目录>" >&2
  exit 2
fi
cd "$(dirname "$0")/.."
MANIFEST="cores.json"
[ -f "$MANIFEST" ] || { echo "找不到 $MANIFEST" >&2; exit 1; }
mkdir -p "$OUT"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

jget() { python3 -c "import json,sys;d=json.load(open('$MANIFEST',encoding='utf-8'));print(eval(sys.argv[1]))" "$1"; }

CORE_NAMES=$(python3 -c "import json;print(' '.join(json.load(open('$MANIFEST',encoding='utf-8'))['cores'].keys()))")
FAIL=0
for core in $CORE_NAMES; do
  URL=$(jget "d['cores']['$core']['assets']['$PLATFORM']['url']")
  SHA=$(jget "d['cores']['$core']['assets']['$PLATFORM']['sha256']")
  KIND=$(jget "d['cores']['$core']['assets']['$PLATFORM']['kind']")
  MEMBER=$(jget "d['cores']['$core']['assets']['$PLATFORM'].get('member','')")
  VER=$(jget "d['cores']['$core']['version']")
  EXT="$(basename "$URL")"
  echo "→ $core $VER ($PLATFORM)"
  curl -fsSL --retry 3 --retry-delay 2 "$URL" -o "$TMP/$EXT"
  GOT=$(sha256sum "$TMP/$EXT" | cut -d' ' -f1)
  if [ "$GOT" != "$SHA" ]; then
    echo "  ✗ 校验值不匹配: $core $PLATFORM" >&2
    echo "    期望 $SHA" >&2
    echo "    实际 $GOT" >&2
    exit 1
  fi
  echo "  ✓ sha256 一致"
  case "$KIND" in
    gz)
      gunzip -f "$TMP/$EXT"
      BASE="$(basename "$EXT" .gz)"
      case "$PLATFORM" in
        windows-*) cp "$TMP/$BASE" "$OUT/${core}.exe" ;;
        *)         cp "$TMP/$BASE" "$OUT/$core" ;;
      esac
      ;;
    tar.gz)
      tar xzf "$TMP/$EXT" -C "$TMP"
      SRC="$TMP/$MEMBER"
      [ -f "$SRC" ] || SRC="$(find "$TMP" -type f -name "$(basename "$MEMBER")" | head -1)"
      [ -f "$SRC" ] || { echo "  ✗ 压缩包里没找到 $(basename "$MEMBER")" >&2; exit 1; }
      case "$PLATFORM" in
        windows-*) cp "$SRC" "$OUT/${core}.exe" ;;
        *)         cp "$SRC" "$OUT/$core" ;;
      esac
      ;;
    zip)
      mkdir -p "$TMP/unz-$core"
      unzip -oq "$TMP/$EXT" -d "$TMP/unz-$core"
      # Xray 的包里除了主程序还有 geoip.dat / geosite.dat，一起拷出来
      find "$TMP/unz-$core" -maxdepth 2 -type f \( -name 'geoip.dat' -o -name 'geosite.dat' \) -exec cp {} "$OUT/" \;
      SRC="$TMP/unz-$core/$MEMBER"
      [ -f "$SRC" ] || SRC="$(find "$TMP/unz-$core" -type f -name "$(basename "$MEMBER")" | head -1)"
      # 有些包的成员名带版本号（如 mihomo-windows-amd64-compatible-v1.19.34.exe），按扩展名兜底
      if [ ! -f "$SRC" ]; then
        case "$MEMBER" in
          *.exe) SRC="$(find "$TMP/unz-$core" -type f -name '*.exe' | head -1)" ;;
          *)     SRC="$(find "$TMP/unz-$core" -maxdepth 2 -type f -perm -u+x ! -name '*.dat' | head -1)" ;;
        esac
      fi
      [ -f "$SRC" ] || { echo "  ✗ 压缩包里没找到 $MEMBER" >&2; exit 1; }
      case "$PLATFORM" in
        windows-*) cp "$SRC" "$OUT/${core}.exe" ;;
        *)         cp "$SRC" "$OUT/$core" ;;
      esac
      ;;
    *) echo "  ✗ 未知打包类型 $KIND" >&2; exit 1 ;;
  esac
done

# geodata（mihomo 的 GEOIP 规则需要）
GEO_NAMES=$(python3 -c "import json;print(' '.join(json.load(open('$MANIFEST',encoding='utf-8')).get('geodata',{}).keys()))")
for geo in $GEO_NAMES; do
  URL=$(jget "d['geodata']['$geo']['url']")
  SHA=$(jget "d['geodata']['$geo'].get('sha256','')")
  echo "→ $geo"
  curl -fsSL --retry 3 --retry-delay 2 "$URL" -o "$OUT/$geo"
  GOT=$(sha256sum "$OUT/$geo" | cut -d' ' -f1)
  if [ -n "$SHA" ] && [ "$GOT" != "$SHA" ]; then
    if [ "${STRICT_GEO:-0}" = "1" ]; then
      echo "  ✗ $geo 校验值不匹配（STRICT_GEO=1）" >&2; exit 1
    fi
    echo "  ! $geo 校验值发生变化（滚动 latest，允许漂移）: $GOT"
    FAIL=0
  else
    echo "  ✓ sha256 一致"
  fi
done

chmod +x "$OUT"/mihomo "$OUT"/sing-box "$OUT"/xray 2>/dev/null || true
echo
echo "== 已就绪 ($OUT) =="
ls -lh "$OUT" | awk 'NR>1 {printf "  %-14s %s\n", $9, $5}'
for c in mihomo sing-box xray; do
  V=$(jget "d['cores']['$c']['version']")
  echo "  $c 版本: $V"
done
[[ -f "$OUT/geoip.dat" ]] && echo "  geoip.dat: $(du -h "$OUT/geoip.dat" | cut -f1)"
[[ -f "$OUT/geosite.dat" ]] && echo "  geosite.dat: $(du -h "$OUT/geosite.dat" | cut -f1)"
[[ -f "$OUT/country.mmdb" ]] && echo "  country.mmdb: $(du -h "$OUT/country.mmdb" | cut -f1)"
exit $FAIL
