PMI —— macOS Intel 代理客户端工具包
=====================================

适用：macOS 12 – 15，Intel(x86_64) Mac。不支持 Apple Silicon 专用功能，也不需要它。

包里有什么
  pmi        命令行工具（订阅解析 / 配置生成 / 起停内核 / 切换系统代理）
  mihomo     Clash.Meta 内核（协议最全：vless+reality / vmess / trojan / ss / hysteria2 / tuic）
  sing-box   内核（同样全协议，适合 TUN 全局模式）
  xray       内核（vless+reality / vmess / trojan / ss；不支持 hysteria2、tuic）
  Install.command   安装脚本

安装
  1. 双击 dmg，把里面的文件留在这个窗口里即可（不需要拖到"应用程序"）
  2. 双击 Install.command
     · 首次会提示"无法验证开发者"：右键 → 打开 → 打开
  3. 按脚本结尾的提示，把 ~/.local/bin 加进 PATH

用法
  pmi import "https://你的订阅链接"   # 或把订阅存成文件后 pmi import ./sub.txt
  pmi up                              # 默认 mihomo 内核 + 接管系统代理
  pmi up --core singbox               # 换 sing-box
  pmi up --core xray                  # 换 Xray
  sudo pmi up --tun                   # TUN 全局（mihomo / sing-box 支持，Xray 不支持）
  pmi status                          # 看状态、系统代理、当前节点
  pmi ls                              # 列节点
  pmi use "香港 01"                   # 切节点（会自动重启内核）
  pmi test                            # mihomo 下逐节点测延迟
  pmi down                            # 撤销系统代理并停止

  端口约定：SOCKS5 127.0.0.1:7890 ，HTTP 127.0.0.1:7891
  配置与日志：~/Library/Application Support/PMI/

支持的订阅格式
  · base64 包裹的分享链接列表（最常见）
  · 明文分享链接列表（vless:// vmess:// trojan:// ss:// hysteria2:// tuic://）
  · Clash 配置订阅（YAML）：自动识别，此时内核固定 mihomo

注意
  · Xray 不支持 hysteria2 / tuic，这类节点在 Xray 内核下会被自动跳过
  · `pmi down` 只撤销系统代理并结束进程；若你手动改过系统网络设置，请在系统设置里核对
  · 本工具只是转发器，不提供任何服务器或订阅，也不内置任何节点
