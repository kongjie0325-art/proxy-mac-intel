#!/bin/bash
# PMI 安装脚本 —— 双击运行即可（首次会被 Gatekeeper 拦，右键 → 打开）
set -euo pipefail

SRC="$(cd "$(dirname "$0")" && pwd)"
DEST="$HOME/Library/Application Support/PMI/bin"

echo "==> 安装到 $DEST"
mkdir -p "$DEST"
for b in pmi mihomo sing-box xray; do
  if [ ! -f "$SRC/$b" ]; then
    echo "缺少文件: $b（dmg 内容不完整？）" >&2
    exit 1
  fi
  cp -f "$SRC/$b" "$DEST/$b"
  chmod +x "$DEST/$b"
  # 从 dmg 拷出来的文件带 quarantine，去掉才能执行
  xattr -dr com.apple.quarantine "$DEST/$b" 2>/dev/null || true
done

# 地理数据：mihomo 的 Country.mmdb 放数据目录，xray 的 dat 与二进制同目录
APPDIR="$HOME/Library/Application Support/PMI"
mkdir -p "$APPDIR"
[ -f "$SRC/Country.mmdb" ] && cp -f "$SRC/Country.mmdb" "$APPDIR/Country.mmdb" && xattr -dr com.apple.quarantine "$APPDIR/Country.mmdb" 2>/dev/null || true
for f in geoip.dat geosite.dat; do
  [ -f "$SRC/$f" ] && cp -f "$SRC/$f" "$DEST/$f" || true
done

echo "==> 链接到 ~/.local/bin（若已在 PATH 里就能直接输 pmi）"
mkdir -p "$HOME/.local/bin"
ln -sf "$DEST/pmi" "$HOME/.local/bin/pmi"

case ":$PATH:" in
  *":$HOME/.local/bin:"*) ;;
  *) echo "提示: 把下面一行加到 ~/.zshrc 后可全局使用命令行："
     echo '    export PATH="$HOME/.local/bin:$PATH"' ;;
esac

echo
echo "==> 架构自检"
for b in pmi mihomo sing-box xray; do
  printf '  %-9s %s\n' "$b" "$(file -b "$DEST/$b" | cut -d: -f1 | cut -c1-40)"
done

cat <<'EOF'

安装完成。常用命令：

  pmi import "https://你的订阅链接"     # 拉订阅，生成三份配置
  pmi up                                # 启动（默认 mihomo）+ 接管系统代理
  pmi up --core singbox                 # 换成 sing-box 内核
  pmi up --core xray                    # 换成 Xray 内核
  sudo pmi up --tun                     # TUN 全局模式（需 root）
  pmi status / pmi ls / pmi use <节点> / pmi test
  pmi down                              # 撤销系统代理并停止

首次在 macOS 上运行 pmi 可能提示「无法验证开发者」，在「系统设置 → 隐私与安全性」里点「仍要打开」。
EOF
