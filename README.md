# PMI — macOS Intel + Windows 代理客户端

菜单栏/托盘小工具：把 v2ray 风格订阅（`vless:// vmess:// trojan:// ss:// hysteria2:// tuic://`）转成
**mihomo / sing-box / Xray** 三份配置，并负责开关、切节点、切模式、接管系统代理。

安卓/iOS 上有 Shadowrocket、Mac 上有 Surge —— PMI 是给 **Intel Mac（macOS 12–15）和 Windows** 用的同类东西：带界面、带托盘、带备份，内核三选一。

> 为什么会有这个项目：不少 macOS 客户端只发 arm64 包，或者把最低系统写死在新版 macOS 上，Intel 老机器装不了。这里所有产物都是 `darwin-amd64` / `windows-amd64`，最低支持 macOS 12。

## 界面（托盘 + 本地面板）

打开后菜单栏/托盘出现电源图标：

- 点「打开面板」→ 浏览器打开本地控制面板（`127.0.0.1` 随机端口 + 一次性 token，其它网页调不动）
- 大开关一键开启/关闭；模式 规则/全局/直连；内核 mihomo/sing-box/Xray；TUN 开关
- 节点列表点击即切，支持逐节点测速
- 四种导入：**订阅链接** / **文本粘贴** / **从剪切板** / **扫码图片**（本地 ZXing 解码，图片不外传）
- **WebDAV 备份**：上传/恢复，AES-256-GCM + PBKDF2 加密（备份含节点凭据，必须设密码）

托盘右键菜单同样能开关代理、切模式、切内核、开 TUN。

## 安装

| 平台 | 产物 | 说明 |
|---|---|---|
| macOS 12–15 Intel | `pmi-macos-x64-*.dmg` → `PMI.app` | 菜单栏常驻（LSUIElement），ad-hoc 签名，首次右键→打开 |
| Windows 10/11 x64 | `PMI-Setup-*-x64.exe` | Inno Setup 安装包，托盘常驻，可选开机自启 |

两个包都内置 `mihomo` / `sing-box` / `Xray` 与地理数据（`Country.mmdb`、`geoip.dat`、`geosite.dat`），装完即用。

## 命令行

同一套内核也带 CLI（macOS 在 `PMI.app/Contents/Resources/bin/pmi`，Windows 在安装目录 `pmi.exe`）：

```bash
pmi import "https://订阅"        # 或 pmi import ./sub.txt
pmi up                           # 默认 mihomo + 接管系统代理
pmi up --core singbox --tun      # 换内核 + TUN（需管理员）
pmi status | ls | use "节点名" | test | down
```

端口统一：SOCKS5 `127.0.0.1:7890`、HTTP `127.0.0.1:7891`、mihomo 控制口 `127.0.0.1:9090`。

## 订阅格式

- base64 包裹的分享链接列表（最常见）
- 明文分享链接列表
- Clash 配置订阅（YAML）：自动识别，内核固定 mihomo

## 平台实现要点

- **系统代理**：macOS 用 `networksetup` 逐服务设置；Windows 写 WinINet 注册表并调 `InternetSetOption` 通知刷新
- **TUN**：需管理员权限。macOS 走 `osascript ... with administrator privileges`，Windows 走 PowerShell `-Verb RunAs`（UAC）；Xray 无 TUN 入站
- **托盘**：`fyne.io/systray`（macOS 原生 NSStatusItem；Windows 纯 Go 调 Win32，不需要 cgo）
- **二维码**：`gozxing`（ZXing 的 Go 移植）+ 反色重试；测试夹具里有一张 1208 字节的高版本二维码做回归

## 构建与验证

`.github/workflows/build.yml` 四个作业：

1. **test**（ubuntu）：`go vet` + 单测 + **真实面板端到端**（起服务，用 HTTP 打完所有接口：鉴权、四种导入、模式切换、WebDAV 上传/恢复、非法输入拒绝）
2. **macos**（`macos-15-intel`）：编译 → 断言 `Mach-O 64-bit x86_64` → 拉三内核 → **`mihomo -t` / `sing-box check` / `xray -test` 真校验配置** → 组 `PMI.app` → `hdiutil` 打 dmg
3. **windows**（`windows-latest`）：编译 → 拉三内核 → 同样真校验配置 → Inno Setup 出安装包
4. **release**（打 tag 时）：把 dmg + 安装包 + SHA256 一起发布

不是"看起来像配置"，是三个内核自己接受了自己的配置；面板每个接口都有自动化断言。

## 边界

- 不提供订阅、不内置节点、不代理任何流量到本项目
- 只支持 Intel Mac（Apple Silicon 请用各内核官方 arm64 包）与 Windows x64
- Xray 内核：没有 TUN 入站，也不支持 hysteria2 / tuic（自动跳过并提示）

## 内核来源

运行时由 [mihomo](https://github.com/MetaCubeX/mihomo)、[sing-box](https://github.com/SagerNet/sing-box)、[Xray-core](https://github.com/XTLS/Xray-core) 提供，构建时下载官方 release 二进制，版权与许可归各项目。
