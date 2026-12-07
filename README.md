# PMI — macOS Intel + Windows proxy client

Language: **English** | [简体中文](./README_zh.md)

A menu-bar / tray utility that turns v2ray-style subscriptions
(`vless:// vmess:// trojan:// ss:// hysteria2:// tuic://`) into three configs
(**mihomo / sing-box / Xray**), and handles start/stop, node switching, mode switching and the system proxy.

There is Shadowrocket for iOS/Android and Surge for modern Macs — PMI is the same idea for
**Intel Macs (macOS 12–15) and Windows**: a real UI, a tray icon, backups, and a choice of three cores.

> Why this project exists: many macOS clients only ship arm64 builds, or pin the minimum OS to a recent
> macOS release, so Intel machines can't install them. Every artifact here is `darwin-amd64` /
> `windows-amd64`, with macOS 12 as the minimum.

## Features

- **Menu-bar (macOS) / tray (Windows) control** — one-click proxy toggle, rule/global/direct mode, core choice, TUN
- **Local web panel** — `127.0.0.1` on a random port with a one-time token, so other pages can't call the local proxy switches
- **Four ways to import** — subscription URL / pasted text / clipboard / QR-code image (decoded locally by ZXing, the image never leaves the machine)
- **WebDAV backup** — upload and restore, AES-256-GCM + PBKDF2 encryption (backups contain node credentials, a passphrase is mandatory)
- **i18n — English and Simplified Chinese** for the docs, the CLI and the menu bar:
  - auto-detect from the config file, then `PMI_LANG` / `LC_ALL` / `LANG`, then the macOS system locale
  - switch explicitly with `pmi lang zh-CN` / `--lang en`, the tray *Language* submenu, or the panel's language chips
  - all strings live in `internal/i18n/locales/{en,zh-CN}.json`, embedded into the binary
- **Per-node latency test**, node list click-to-switch, live log tail

## Install

| Platform | Artifact | Notes |
|---|---|---|
| macOS 12–15 Intel | `pmi-macos-x64-*.dmg` → `PMI.app` | lives in the menu bar (LSUIElement), ad-hoc signed — first launch: right-click → Open |
| Windows 10/11 x64 | `PMI-Setup-*-x64.exe` | Inno Setup installer, tray resident, optional launch-at-login |

Both packages bundle `mihomo` / `sing-box` / `Xray` plus geo data (`Country.mmdb`, `geoip.dat`, `geosite.dat`) — ready to run.

## CLI

The same cores also ship a CLI (macOS: `PMI.app/Contents/Resources/bin/pmi`, Windows: `pmi.exe` in the install dir):

```bash
pmi import "https://your-subscription"   # or pmi import ./sub.txt
pmi up                                   # default mihomo + system proxy
pmi up --core singbox --tun              # other core + TUN (needs admin)
pmi status | ls | use "node name" | test | down
pmi lang zh-CN                           # switch the interface language (persisted)
pmi --lang en status                     # one-off language override
```

Fixed ports: SOCKS5 `127.0.0.1:7890`, HTTP `127.0.0.1:7891`, mihomo controller `127.0.0.1:9090`.

## Subscription formats

- base64-wrapped list of share links (most common)
- plain-text list of share links
- Clash config subscriptions (YAML) — auto-detected. mihomo runs the original YAML as-is
  (so mihomo-only node types like `openvpn` / `wireguard` keep working), and the YAML is also
  parsed into the common node model so the node list works and **sing-box / Xray can be used**
  with that convertible subset. Types only mihomo understands are reported explicitly.

## Platform implementation notes

- **System proxy**: macOS sets it per network service via `networksetup`; Windows writes the WinINet registry keys and calls `InternetSetOption`
- **TUN**: needs administrator rights. macOS uses `osascript ... with administrator privileges`, Windows uses PowerShell `-Verb RunAs` (UAC); the Xray core has no TUN inbound
- **Tray**: `fyne.io/systray` (native NSStatusItem on macOS; pure-Go Win32 on Windows, no cgo)
- **QR codes**: `gozxing` (a Go port of ZXing) with an inverted-image retry; a 1208-byte high-version QR fixture is kept for regression
- **i18n**: `internal/i18n` embeds `locales/*.json` with `go:embed`; missing keys fall back to English, then to the key itself, so nothing ever renders empty

## Pinned cores

The three cores are **pinned by version and checksum** in [`cores.json`](./cores.json)
(mihomo / sing-box / Xray × darwin-amd64 / windows-amd64). `scripts/fetch-cores.sh <platform> <outdir>`
downloads, verifies SHA256 and unpacks them; CI caches the result keyed on `cores.json`, so a build
does **not** re-download the cores, and the versions never drift silently. Bumping a core = editing
`cores.json` (version + url + sha256), nothing else.

```bash
bash scripts/fetch-cores.sh darwin-amd64 ./dist   # or windows-amd64
bash scripts/update-cores.sh --check              # are we on the newest official release?
bash scripts/update-cores.sh --apply              # bump cores.json to the newest + re-pin sha256
```

## Build and verification

`.github/workflows/build.yml` has four jobs:

1. **test** (ubuntu): `go vet` + unit tests + a **real end-to-end panel test** (start the server, exercise every HTTP endpoint: auth, all four import paths, mode switching, WebDAV upload/restore, rejection of invalid input)
2. **macos** (`macos-15-intel`): build → assert `Mach-O 64-bit x86_64` → fetch all three cores → **real config validation with `mihomo -t` / `sing-box check` / `xray -test`** → assemble `PMI.app` → `hdiutil` dmg
3. **windows** (`windows-latest`): build → fetch the cores → same real validation → Inno Setup installer
4. **release** (on tag): publish dmg + installer + SHA256

This is not "looks like a config" — all three cores accept the generated configs themselves, and every panel endpoint has automated assertions.

Beyond CI, the three cores were also exercised **for real** against a live subscription
(VLESS+REALITY and Hysteria2 nodes): each one starts, serves the local SOCKS/HTTP inbounds,
reaches the proxy node (verified egress IP) and sends CN domains out `direct`.

## Scope

- Provides no subscriptions, bundles no nodes, and proxies no traffic on behalf of this project
- Intel Mac only (Apple Silicon users should use the official arm64 builds of each core) and Windows x64
- Xray core: no TUN inbound, and no hysteria2 / tuic (skipped with a message)

## Core sources

Provided at runtime by [mihomo](https://github.com/MetaCubeX/mihomo), [sing-box](https://github.com/SagerNet/sing-box) and [Xray-core](https://github.com/XTLS/Xray-core); official release binaries are downloaded at build time, and all rights and licenses remain with those projects.
