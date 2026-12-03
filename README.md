# PMI — macOS Intel 代理客户端工具包

给 **macOS 12–15 的 Intel(x86_64) Mac** 用的小工具：把 v2ray 风格的订阅（`vless:// vmess:// trojan:// ss:// hysteria2:// tuic://`）转成 **mihomo / sing-box / Xray** 三份配置，并负责起停内核、切换系统代理。

> 为什么需要它：不少 macOS 客户端只发 arm64 包，或者把最低系统写死在新版 macOS 上，老 Intel Mac 装不了。这里的内核与工具全部按 `darwin-amd64` 构建，最低支持到 macOS 12。

## 它做什么

```
订阅链接 ──解析──► 统一节点模型 ──► mihomo.yaml   （vless/vmess/trojan/ss/hysteria2/tuic）
                                ├─► singbox.json （同上）
                                └─► xray.json    （vless/vmess/trojan/ss；hysteria2/tuic 自动跳过）
```

三内核共用同一套入站端口，切换内核不需要改系统代理设置：

| 用途 | 端口 |
|---|---|
| SOCKS5 | `127.0.0.1:7890` |
| HTTP | `127.0.0.1:7891` |
| mihomo 控制接口 | `127.0.0.1:9090` |

## 安装

从 [Releases](https://github.com/kongjie0325-art/proxy-mac-intel/releases) 下 `pmi-macos-x64-*.dmg`，打开后双击 `Install.command`（首次右键 → 打开以绕过 Gatekeeper）。

## 命令

```bash
pmi import "https://订阅链接"     # 或 pmi import ./sub.txt
pmi up                           # 默认 mihomo + 接管系统代理
pmi up --core singbox            # 换 sing-box
pmi up --core xray               # 换 Xray
sudo pmi up --tun                # TUN 全局（Xray 不支持）
pmi status | pmi ls | pmi use <节点> | pmi test | pmi down
```

配置与日志：`~/Library/Application Support/PMI/`

## 订阅格式

- base64 包裹的分享链接列表（最常见）
- 明文分享链接列表
- Clash 配置订阅（YAML）：自动识别，内核固定 mihomo

## 构建与验证

`.github/workflows/build.yml` 在 `macos-15-intel` 上：

1. `go test ./...`（解析 + 三份配置生成的单测）
2. 交叉编译 `pmi` 为 `darwin/amd64`，并用 `file` 断言是 `Mach-O 64-bit x86_64`
3. 拉取三个内核的 darwin-amd64 包，同样逐个断言 `x86_64`
4. **用真内核校验生成的配置**：`mihomo -t`、`sing-box check`、`xray run -test`
5. `hdiutil` 打 dmg，输出 SHA256

这不是"看起来像配置"，是三个内核自己接受了自己的配置。

## 边界

- 不提供订阅、不内置节点、不代理任何流量到本项目
- 只支持 Intel Mac；Apple Silicon 请用各内核官方 arm64 包
- Xray 内核没有 TUN 入站，也没有 hysteria2 / tuic

## 内核来源

运行时由 [mihomo](https://github.com/MetaCubeX/mihomo)、[sing-box](https://github.com/SagerNet/sing-box)、[Xray-core](https://github.com/XTLS/Xray-core) 提供，构建时下载官方 release 二进制，版权与许可归各项目。
