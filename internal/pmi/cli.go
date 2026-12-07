// Package pmi —— pmi (proxy-mac-intel)
//
// 面向 macOS 12–15 的 Intel(x86_64) 机器的代理客户端配套工具：
// 把 v2ray/anywhere 风格订阅（vless:// vmess:// trojan:// ss:// hysteria2:// tuic://）
// 转成 mihomo / sing-box / Xray 三份配置，并负责起停内核、切换系统代理。
//
// 界面文案全部走 internal/i18n（英文 / 简体中文），可用 --lang 或 `pmi lang` 切换。
package pmi

import (
	"fmt"
	"os"
	"strings"

	"github.com/kongjie0325-art/proxy-mac-intel/internal/i18n"
)

const version = "0.6.4"

func usage() {
	fmt.Printf(i18n.T("cli.usage"), version, appDir())
}

// langFromArgs 提前解析 --lang，使后续所有输出都用目标语言。
func langFromArgs(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--lang" && i+1 < len(args):
			return args[i+1]
		case strings.HasPrefix(a, "--lang="):
			return strings.TrimPrefix(a, "--lang=")
		}
	}
	return ""
}

// stripLangFlag 把 --lang 从参数里摘掉，避免干扰子命令解析。
func stripLangFlag(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--lang":
			i++ // 跳过它的值
		case strings.HasPrefix(a, "--lang="):
			// 跳过
		default:
			out = append(out, a)
		}
	}
	return out
}

func Main() {
	// 先定语言：--lang（显式）> 配置 > 环境 > 系统 Locale > 英文。
	// 必须在任何输出（包括 usage）之前完成，否则首屏会串语言。
	if tag := langFromArgs(os.Args[1:]); tag != "" {
		if n := i18n.Normalize(tag); n != "" {
			i18n.PinLang(n) // 显式指定优先于配置与环境
		}
	}
	_ = loadState() // 触发 applyLang（Pinned 时不会覆盖 --lang）

	// 先剔除 --lang，再用「第一个非 flag 参数」当子命令：
	// 否则 `pmi --lang en import sub.txt` 会把 --lang 当子命令直接打 usage。
	rest := stripLangFlag(os.Args[1:])
	if len(rest) == 0 {
		usage()
		os.Exit(2)
	}
	cmd, args := rest[0], rest[1:]
	var err error
	switch cmd {
	case "import":
		if len(args) < 1 {
			fatal(i18n.T("cli.err.import_target"))
		}
		err = cmdImport(args[0])
	case "core":
		if len(args) < 1 {
			fatal(i18n.T("cli.err.core_target"))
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
			fatal(i18n.T("cli.err.use_target"))
		}
		err = cmdUse(args[0])
	case "test":
		err = cmdTest()
	case "config":
		fmt.Println(configPathFor(loadState().Core))
	case "lang":
		err = cmdLang(args)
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

// cmdLang 查看或切换界面语言：pmi lang / pmi lang zh-CN / pmi lang en
func cmdLang(args []string) error {
	avail := strings.Join(AvailableLangs(), ", ")
	if len(args) == 0 {
		fmt.Printf(i18n.T("cli.lang.current")+"\n", CurrentLang())
		fmt.Printf(i18n.T("cli.lang.available")+"\n", avail)
		return nil
	}
	n, err := SetLang(args[0])
	_ = n
	if err != nil {
		return fmt.Errorf(i18n.T("cli.lang.unknown"), args[0], avail)
	}
	fmt.Printf(i18n.T("cli.lang.set")+"\n", n)
	return nil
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
		return fmt.Errorf(i18n.T("cli.err.core_invalid"), core)
	}
	st := loadState()
	if st.ClashSub && core != "mihomo" {
		// Clash 订阅只要解析出了统一模型节点，就能用那个子集跑其它内核
		if nodes, _ := loadNodes(); len(nodes) == 0 {
			return fmt.Errorf("%s", i18n.T("cli.err.clash_requires_mihomo"))
		}
	}
	st.Core = core
	if err := regen(); err != nil {
		return err
	}
	if err := saveState(st); err != nil {
		return err
	}
	if _, err := coreBin(core); err != nil {
		fmt.Printf(i18n.T("cli.hint")+"\n", err)
	}
	fmt.Printf(i18n.T("cli.core_set")+"\n", core, configPathFor(core))
	return nil
}

func fatal(msg string) {
	fmt.Fprintf(os.Stderr, i18n.T("cli.err_prefix")+"\n", msg)
	os.Exit(1)
}
