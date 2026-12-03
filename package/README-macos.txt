# PMI 使用说明（macOS Intel）

## 安装
1. 打开 dmg，把 **PMI.app** 拖进「应用程序」
2. 首次打开被 Gatekeeper 拦：右键 PMI → 打开 → 打开
   （或终端执行 `xattr -dr com.apple.quarantine /Applications/PMI.app`）
3. 打开后菜单栏出现电源图标，点图标 → 「打开面板」

## 面板功能
- **大开关**：一键开启/关闭代理（同时接管系统代理）
- **代理模式**：规则 / 全局 / 直连（三内核配置同步重写）
- **TUN 全局**：需管理员权限，会弹系统授权框；Xray 内核不支持 TUN
- **内核**：mihomo / sing-box / Xray 随时切换（Clash 订阅只能 mihomo）
- **节点**：点选即切换，「测速」逐个测延迟（mihomo）
- **导入**：订阅链接 / 文本粘贴 / 从剪切板 / 扫码图片（本地识别，图片不外传）
- **云端**：WebDAV 上传/恢复加密备份（AES-256-GCM + PBKDF2，备份里含节点凭据，必须设密码）

## 命令行（同一套内核，高级用法）
应用内置 CLI，路径 `/Applications/PMI.app/Contents/Resources/bin/pmi`：

```bash
pmi import "订阅链接"     # 或文件
pmi up --core singbox --tun
pmi status / ls / use "节点名" / test / down
```

想直接敲 `pmi`，加个软链：
```bash
sudo ln -sf /Applications/PMI.app/Contents/Resources/bin/pmi /usr/local/bin/pmi
```

## 端口与目录
- SOCKS5 `127.0.0.1:7890`，HTTP `127.0.0.1:7891`
- 配置与日志 `~/Library/Application Support/PMI/`

## 安全说明
- 面板只监听 `127.0.0.1`，带一次性 token，其它网页无法调用
- WebDAV 账号密码只用于当次请求，不写盘
- 备份文件是加密的，可以放心放公共网盘
