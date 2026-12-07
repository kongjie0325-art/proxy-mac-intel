# PMI — macOS Intel + Windows 代理客户端

语言：**简体中文** | [English](./README.md)

菜单栏/托盘小工具：把 v2ray 风格订阅（`vless:// vmess:// trojan:// ss:// hysteria2:// tuic://`）转成
**mihomo / sing-box / Xray** 三份配置，并负责开关、切节点、切模式、接管系统代理。

安卓/iOS 上有 Shadowrocket、Mac 上有 Surge —— PMI 是给 **Intel Mac（macOS 12–15）和 Windows** 用的同类东西：带界面、带托盘、带备份，内核三选一。

> 为什么会有这个项目：不少 macOS 客户端只发 arm64 包，或者把最低系统写死在新版 macOS 上，Intel 老机器装不了。这里所有产物都是 `darwin-amd64` / `windows-amd64`，最低支持 macOS 12。

## 特性

- **菜单栏（macOS）/ 托盘（Windows）**：一键开关代理、规则/全局/直连、切内核、开 TUN
- **本地 Web 面板**：`127.0.0.1` 随机端口 + 一次性 token，其它网页调不动本机代理开关
- **四种导入**：订阅链接 / 文本粘贴 / 从剪切板 / 扫码图片（本地 ZXing 解码，图片不外传）
- **WebDAV 备份**：上传/恢复，AES-256-GCM + PBKDF2 加密（备份含节点凭据，必须设密码）
- **i18n —— 英文 / 简体中文**，覆盖文档、CLI 与菜单栏界面：
  - 自动识别顺序：配置文件 → `PMI_LANG` / `LC_ALL` / `LANG` → macOS 系统 Locale
  - 手动切换：`pmi lang zh-CN`、`--lang en`、托盘「Language / 语言」二级菜单、面板右上角语言按钮
  - 文案全部放在 `internal/i18n/locales/{en,zh-CN}.json`，用 `go:embed` 内嵌进二进制
- **逐节点测速**、节点点击即切、实时日志尾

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
pmi lang zh-CN                   # 切换界面语言（写入 state.json 持久化）
pmi --lang en status             # 单次覆盖语言
```

端口统一：SOCKS5 `127.0.0.1:7890`、HTTP `127.0.0.1:7891`、mihomo 控制口 `127.0.0.1:9090`。

## 订阅格式

- base64 包裹的分享链接列表（最常见）
- 明文分享链接列表
- Clash 配置订阅（YAML）：自动识别。mihomo 直接跑原始 YAML（所以 `openvpn` / `wireguard`
  这类 mihomo 独有节点照常可用），同时会把 YAML 解析成统一节点模型——节点列表可用，
  并且**可以用这份子集切到 sing-box / Xray**；只有 mihomo 认得的类型会单独提示出来。

## 平台实现要点

- **系统代理**：macOS 用 `networksetup` 逐服务设置；Windows 写 WinINet 注册表并调 `InternetSetOption` 通知刷新
- **TUN**：需管理员权限。macOS 走 `osascript ... with administrator privileges`，Windows 走 PowerShell `-Verb RunAs`（UAC）；Xray 无 TUN 入站
- **托盘**：`fyne.io/systray`（macOS 原生 NSStatusItem；Windows 纯 Go 调 Win32，不需要 cgo）
- **二维码**：`gozxing`（ZXing 的 Go 移植）+ 反色重试；测试夹具里有一张 1208 字节的高版本二维码做回归
- **i18n**：`internal/i18n` 用 `go:embed` 内嵌 `locales/*.json`；缺键依次回落到英文、再回落到键名，界面不会出现空字符串

## 内核固定版本

三个内核的版本与校验值都固定在 [`cores.json`](./cores.json)（mihomo / sing-box / Xray × darwin-amd64 / windows-amd64）。
`scripts/fetch-cores.sh <platform> <输出目录>` 负责下载、校验 SHA256、解包；CI 以 `cores.json` 的哈希为键做缓存，
**每次构建不会重复拉取**，版本也不会悄悄漂移。升级内核 = 只改 `cores.json`（版本 + URL + sha256）。

```bash
bash scripts/fetch-cores.sh darwin-amd64 ./dist   # 或 windows-amd64
bash scripts/update-cores.sh --check              # 查看固定版本是否已是官方最新
bash scripts/update-cores.sh --apply              # 一键升级 cores.json（版本 + URL + sha256）
```

## 构建与验证

`.github/workflows/build.yml` 四个作业：

1. **test**（ubuntu）：`go vet` + 单测 + **真实面板端到端**（起服务，用 HTTP 打完所有接口：鉴权、四种导入、模式切换、WebDAV 上传/恢复、非法输入拒绝）
2. **macos**（`macos-15-intel`）：编译 → 断言 `Mach-O 64-bit x86_64` → 拉三内核 → **`mihomo -t` / `sing-box check` / `xray -test` 真校验配置** → 组 `PMI.app` → `hdiutil` 打 dmg
3. **windows**（`windows-latest`）：编译 → 拉三内核 → 同样真校验配置 → Inno Setup 出安装包
4. **release**（打 tag 时）：把 dmg + 安装包 + SHA256 一起发布

不是"看起来像配置"，是三个内核自己接受了自己的配置；面板每个接口都有自动化断言。

除 CI 外，三内核还用真实订阅（VLESS+REALITY / Hysteria2 节点）**真跑过**：各自起得来、本地 SOCKS/HTTP 入站可用、能连上节点（核对出口 IP）、国内域名走 `direct`。

## 边界

- 不提供订阅、不内置节点、不代理任何流量到本项目
- 只支持 Intel Mac（Apple Silicon 请用各内核官方 arm64 包）与 Windows x64
- Xray 内核：没有 TUN 入站，也不支持 hysteria2 / tuic（自动跳过并提示）

## 内核来源

运行时由 [mihomo](https://github.com/MetaCubeX/mihomo)、[sing-box](https://github.com/SagerNet/sing-box)、[Xray-core](https://github.com/XTLS/Xray-core) 提供，构建时下载官方 release 二进制，版权与许可归各项目。
