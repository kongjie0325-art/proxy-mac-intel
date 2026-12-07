#!/usr/bin/env bash
# 把 cores.json 里的内核版本升级到各自官方最新 release（或检查是否有新版）。
# 用法:
#   scripts/update-cores.sh --check   只报告当前固定版本 vs 官方最新（默认）
#   scripts/update-cores.sh --apply   写入 cores.json（版本 + URL + sha256）
# 需要 gh（已登录）或 GITHUB_TOKEN；不联网时什么都不会改。
set -euo pipefail
export PYTHONUTF8=1 PYTHONIOENCODING=utf-8
MODE="${1:---check}"
case "$MODE" in --check|--apply) ;; *) echo "用法: $0 [--check|--apply]" >&2; exit 2 ;; esac
cd "$(dirname "$0")/.."

api() {
  if command -v gh >/dev/null 2>&1; then gh api "$1"
  else curl -fsSL -H "Accept: application/vnd.github+json" \
        ${GITHUB_TOKEN:+-H "Authorization: Bearer $GITHUB_TOKEN"} "https://api.github.com$2"; fi
}

python3 - "$MODE" <<'PY'
import json, subprocess, sys, os, re

mode = sys.argv[1]
man = json.load(open('cores.json', encoding='utf-8'))

# 每个内核：官方 repo、平台 -> 资产名匹配规则、压缩包内成员名
SPEC = {
    'mihomo': {
        'repo': 'MetaCubeX/mihomo',
        'assets': {
            'darwin-amd64': (lambda n: n.startswith('mihomo-darwin-amd64-compatible-') and n.endswith('.gz'), 'gz', ''),
            'windows-amd64': (lambda n: n.startswith('mihomo-windows-amd64-compatible-') and n.endswith('.zip'), 'zip', 'mihomo.exe'),
        },
    },
    'sing-box': {
        'repo': 'SagerNet/sing-box',
        'assets': {
            'darwin-amd64': (lambda n: re.fullmatch(r'sing-box-[\d.]+-darwin-amd64\.tar\.gz', n) is not None, 'tar.gz', None),
            'windows-amd64': (lambda n: re.fullmatch(r'sing-box-[\d.]+-windows-amd64\.zip', n) is not None, 'zip', None),
        },
    },
    'xray': {
        'repo': 'XTLS/Xray-core',
        'assets': {
            'darwin-amd64': (lambda n: n == 'Xray-macos-64.zip', 'zip', 'xray'),
            'windows-amd64': (lambda n: n == 'Xray-windows-64.zip', 'zip', 'xray.exe'),
        },
    },
}

def fetch(url):
    if os.environ.get('GH_TOKEN') or os.environ.get('GITHUB_TOKEN') or True:
        out = subprocess.run(['gh', 'api', url], capture_output=True, text=True)
        if out.returncode != 0:
            raise SystemExit(f'gh api 失败: {url}\n{out.stderr[:300]}')
        return json.loads(out.stdout)

changes = []
for core, spec in SPEC.items():
    rel = fetch(f"repos/{spec['repo']}/releases/latest")
    tag = rel['tag_name']
    cur = man['cores'][core]['version']
    status = 'same' if tag == cur else 'newer'
    print(f"{core:9s} 固定 {cur:10s} 官方最新 {tag:10s} {'（可升级）' if status == 'newer' else ''}")
    if status != 'newer':
        continue
    entry = {'version': tag, 'repo': spec['repo'], 'license': man['cores'][core].get('license', ''), 'assets': {}}
    for plat, (match, kind, member) in spec['assets'].items():
        hit = [a for a in rel['assets'] if match(a['name'])]
        if not hit:
            print(f"  ! {plat}: 最新版里没找到匹配资产，跳过该平台")
            entry['assets'][plat] = man['cores'][core]['assets'][plat]
            continue
        a = hit[0]
        digest = (a.get('digest') or '')
        sha = digest.split(':', 1)[1] if digest.startswith('sha256:') else ''
        if not sha:
            print(f"  ! {plat}: 官方没给 sha256，保持旧值")
            entry['assets'][plat] = man['cores'][core]['assets'][plat]
            continue
        # 成员名随版本变化 → 用版本重写
        tagv = tag.lstrip('v')
        if member is None:
            member = f"sing-box-{tagv}-{plat}/sing-box" + ('.exe' if plat.startswith('windows') else '')
        entry['assets'][plat] = {'url': a['browser_download_url'], 'sha256': sha, 'kind': kind, 'member': member}
        print(f"  {plat}: {a['name']}  sha256 {sha[:12]}…")
    changes.append((core, entry))

if not changes:
    print('\n所有内核都已是官方最新，无需改动。')
    sys.exit(0)
if mode == '--check':
    print(f"\n有 {len(changes)} 个内核可升级；执行 scripts/update-cores.sh --apply 写入 cores.json。")
    sys.exit(0)
for core, entry in changes:
    man['cores'][core] = entry
json.dump(man, open('cores.json', 'w', encoding='utf-8'), ensure_ascii=False, indent=2)
open('cores.json', 'a', encoding='utf-8').write('\n')
print(f"\n已更新 cores.json：{', '.join(c for c, _ in changes)}")
print('下一步：跑 scripts/fetch-cores.sh <platform> 实测下载+校验，再提交。')
PY
