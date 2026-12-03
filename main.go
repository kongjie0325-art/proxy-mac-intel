// Package main —— pmi (proxy-mac-intel)
//
// 面向 macOS 12–15 的 Intel(x86_64) 机器的代理客户端配套工具：
// 把 v2ray/anywhere 风格订阅（vless:// vmess:// trojan:// ss:// hysteria2:// tuic://）
// 转成 mihomo / sing-box / Xray 三份配置，并负责起停内核、切换系统代理。
package main

import (
	"fmt"
	"os"
	"strings"
)

const version = "0.2.0"

func usage() {
	fmt.Printf(`pmi %s —— macOS Intel 代理工具（mihomo / sing-box / Xray 三内核）

用法:
  pmi import <订阅URL或文件>        拉取订阅，生成三份配置
  pmi core <mihomo|singbox|xray>   选择默认内核（也能 up 时用 --core 临时指定）
  pmi up [--core X] [--tun]        启动内核并接管系统代理（--tun 走 TUN，需 sudo）
  pmi down                         撤销系统代理并停止内核
  pmi status                       运行状态 / 系统代理 / 当前节点
  pmi ls                           列出全部节点
  pmi use <节点名|AUTO|DIRECT>     切换选中节点（重启后生效）
  pmi test                         逐节点延迟测试（仅 mihomo）
  pmi config                       打印当前内核的配置路径

目录: %s
`, version, appDir())
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	args := os.Args[2:]
	var err error
	switch os.Args[1] {
	case "import":
		if len(args) < 1 {
			fatal("import 需要订阅链接或文件路径")
		}
		err = cmdImport(args[0])
	case "core":
		if len(args) < 1 {
			fatal("core 需要内核名：mihomo / singbox / xray")
		}
		err = cmdSetCore(args[0])
	case "up":
		core, tun := parseUpFlags(args)
		if core != "" {
			if err := cmdSetCore(core); err != nil {
				fatal(err.Error())
			}
		}
		err = cmdUp(tun)
	case "down":
		err = cmdDown()
	case "status":
		err = cmdStatus()
	case "ls", "list":
		err = cmdList()
	case "use":
		if len(args) < 1 {
			fatal("use 需要节点名")
		}
		err = cmdUse(args[0])
	case "test":
		err = cmdTest()
	case "config":
		fmt.Println(configPathFor(loadState().Core))
	case "-v", "--version", "version":
		fmt.Printf("pmi %s\n", version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fatal(err.Error())
	}
}

func parseUpFlags(args []string) (core string, tun bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--tun":
			tun = true
		case a == "--core" && i+1 < len(args):
			core = args[i+1]
			i++
		case strings.HasPrefix(a, "--core="):
			core = strings.TrimPrefix(a, "--core=")
		}
	}
	return
}

func cmdSetCore(core string) error {
	switch core {
	case "mihomo", "singbox", "xray":
	default:
		return fmt.Errorf("内核只能是 mihomo / singbox / xray，收到 %q", core)
	}
	st := loadState()
	if st.ClashSub && core != "mihomo" {
		return fmt.Errorf("当前订阅是 Clash 格式，只能跑 mihomo")
	}
	st.Core = core
	if err := saveState(st); err != nil {
		return err
	}
	if _, err := coreBin(core); err != nil {
		fmt.Printf("提示: %v\n", err)
	}
	fmt.Printf("默认内核已设为 %s，配置: %s\n", core, configPathFor(core))
	return nil
}

func fatal(msg string) {
	fmt.Fprintf(os.Stderr, "错误: %s\n", msg)
	os.Exit(1)
}
