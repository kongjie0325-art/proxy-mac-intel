PMI 使用说明（Windows）
========================

安装
  1. 双击 PMI-Setup-<版本>-x64.exe
  2. 安装完成后从开始菜单或桌面快捷方式启动 PMI
  3. 启动后右下角托盘出现图标，右键图标 = 完整菜单，左键/「打开面板」= 打开控制面板
     （面板会在默认浏览器里打开，地址 127.0.0.1 随机端口，带一次性令牌）

托盘菜单能做的事
  · 开启/关闭代理（一键，含系统代理开关）
  · 代理模式：规则 / 全局 / 直连
  · 内核：mihomo / sing-box / Xray
  · TUN 全局（需要管理员权限，会弹 UAC）

面板功能
  · 大开关、模式、内核、节点列表、逐节点测速
  · 导入：订阅链接 / 文本粘贴 / 从剪切板 / 扫码图片（本地识别）
  · 云端：WebDAV 上传、恢复加密备份

命令行（可选）
  安装目录里同时带了 pmi.exe：
    set PATH=%PATH%;C:\Program Files\PMI
    pmi import "https://..."     pmi up            pmi status
    pmi up --core singbox        pmi down          pmi test

端口
  SOCKS5 127.0.0.1:7890    HTTP 127.0.0.1:7891

目录
  %APPDATA%\PMI\   配置、节点、日志、备份

注意
  · Windows 系统代理走 WinINet（注册表 + 刷新通知），已运行的浏览器会立刻生效
  · TUN 模式需要管理员权限，且内核以管理员身份常驻；关闭代理时会一并结束
  · Xray 内核不支持 TUN，也不支持 hysteria2 / tuic（这类节点自动跳过）
  · WebDAV 备份是加密的（AES-256-GCM + PBKDF2），账号密码不落盘
