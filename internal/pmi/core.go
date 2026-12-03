package pmi

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ---------- import ----------

func cmdImport(src string) error {
	body, isFile, err := readSource(src)
	if err != nil {
		return err
	}
	st := loadState()
	if looksLikeClash(body) {
		if err := ensureDir(); err != nil {
			return err
		}
		if err := os.WriteFile(clashSubPath(), body, 0o600); err != nil {
			return err
		}
		st.ClashSub = true
		st.Core = "mihomo"
		if err := saveState(st); err != nil {
			return err
		}
		if err := os.WriteFile(configPathFor("mihomo"), body, 0o600); err != nil {
			return err
		}
		fmt.Printf("已识别为 Clash 配置订阅（%d 字节），已写入 %s\n内核固定为 mihomo\n", len(body), configPathFor("mihomo"))
		return nil
	}
	nodes, err := ParseSubscription(body)
	if err != nil {
		label := "订阅"
		if isFile {
			label = "文件"
		}
		return fmt.Errorf("%s解析失败: %w", label, err)
	}
	st.ClashSub = false
	if err := saveNodes(nodes); err != nil {
		return err
	}
	if err := saveState(st); err != nil {
		return err
	}
	if err := regen(); err != nil {
		return err
	}
	fmt.Printf("导入 %d 个节点\n", len(nodes))
	for i, n := range nodes {
		if i >= 30 {
			fmt.Printf("  … 其余 %d 个省略\n", len(nodes)-30)
			break
		}
		fmt.Printf("  [%02d] %-28s %-10s %s:%d\n", i+1, truncate(n.Name, 28), n.Type, n.Server, n.Port)
	}
	fmt.Printf("\n已生成三份配置：\n  mihomo  %s\n  singbox %s\n  xray    %s\n",
		configPathFor("mihomo"), configPathFor("singbox"), configPathFor("xray"))
	return nil
}

func readSource(src string) ([]byte, bool, error) {
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		return httpGet(src)
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return nil, false, fmt.Errorf("既不是可访问的 URL，也读不到文件: %w", err)
	}
	return b, true, nil
}

func looksLikeClash(b []byte) bool {
	s := string(b)
	return strings.Contains(s, "proxies:") && (strings.Contains(s, "type: vless") ||
		strings.Contains(s, "type: vmess") || strings.Contains(s, "type: trojan") ||
		strings.Contains(s, "type: ss") || strings.Contains(s, "proxy-groups:"))
}

// ---------- up / down ----------

func cmdUp(tun bool) error {
	st := loadState()
	cfg := configPathFor(st.Core)
	if st.ClashSub {
		cfg = configPathFor("mihomo")
	}
	if _, err := os.Stat(cfg); err != nil {
		return fmt.Errorf("配置不存在（%s），先 pmi import <订阅>", cfg)
	}
	bin, err := coreBin(st.Core)
	if err != nil {
		return err
	}
	_ = cmdDown() // 幂等：先停旧的

	if tun && st.Core == "xray" {
		return fmt.Errorf("Xray 内核不支持 TUN 入站，请改用 --core mihomo 或 --core singbox")
	}
	if tun {
		switch st.Core {
		case "mihomo":
			if err := enableMihomoTun(cfg); err != nil {
				return err
			}
		case "singbox":
			if err := enableSingboxTun(cfg); err != nil {
				return err
			}
		}
	}
	st.Tun = tun
	_ = saveState(st)

	args := map[string][]string{
		"mihomo":  {"-f", cfg, "-d", appDir()},
		"singbox": {"run", "-c", cfg},
		"xray":    {"run", "-c", cfg},
	}[st.Core]

	logf, err := os.OpenFile(logPath(), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	elevated := false
	if tun && !isAdmin() {
		// TUN 必须管理员权限：macOS 弹系统授权框，Windows 弹 UAC
		logf.Close()
		if err := startElevated(bin, args, logPath(), pidPath()); err != nil {
			return err
		}
		elevated = true
	}
	var cmd *exec.Cmd
	if !elevated {
		cmd = exec.Command(bin, args...)
		cmd.Stdout, cmd.Stderr = logf, logf
		detach(cmd)
		if st.Core == "xray" {
			// xray 的 geoip.dat / geosite.dat 与二进制放在同一目录
			cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+filepath.Dir(bin))
		}
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("启动 %s 失败: %w", st.Core, err)
		}
		_ = os.WriteFile(pidPath(), []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	}

	// 等入站端口起来
	ok := false
	for i := 0; i < 40; i++ {
		if portOpen("127.0.0.1", socksPort) {
			ok = true
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !ok {
		return fmt.Errorf("%s 起来了但 %d 端口没监听，看日志: %s", st.Core, socksPort, logPath())
	}
	if err := setSystemProxy(true); err != nil {
		fmt.Printf("警告: 内核已起，但设置系统代理失败: %v（可手动把 HTTP 代理指向 127.0.0.1:%d，SOCKS 指向 %d）\n", err, httpPort, socksPort)
	}
	fmt.Printf("已启动: 内核=%s  SOCKS=127.0.0.1:%d  HTTP=127.0.0.1:%d  TUN=%v\n日志: %s\n",
		st.Core, socksPort, httpPort, tun, logPath())
	return nil
}

func cmdDown() error {
	stopCore()
	return unsetSystemProxy()
}

func stopCore() {
	b, err := os.ReadFile(pidPath())
	if err == nil {
		if pid, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil {
			killPID(pid)
			// TUN 模式下内核是 root/管理员进程，用户态杀不掉，需要再提权一次
			if portOpen("127.0.0.1", socksPort) {
				_ = killElevated(pid)
				time.Sleep(400 * time.Millisecond)
			}
		}
	}
	_ = os.Remove(pidPath())
}

// ---------- status / list / use / test ----------

func cmdStatus() error {
	st := loadState()
	running := portOpen("127.0.0.1", socksPort)
	fmt.Printf("内核:      %s\n", st.Core)
	fmt.Printf("配置文件:  %s\n", configPathFor(st.Core))
	fmt.Printf("运行状态:  ")
	if running {
		fmt.Printf("运行中（端口 %d 已监听）\n", socksPort)
	} else {
		fmt.Printf("未运行\n")
	}
	if st.Core == "mihomo" && !st.ClashSub {
		if sel, err := mihomoSelected(); err == nil && sel != "" {
			fmt.Printf("当前节点:  %s\n", sel)
		}
	} else if !st.ClashSub {
		fmt.Printf("当前节点:  %s\n", st.Selected[st.Core])
	}
	if on, detail := systemProxyState(); on {
		fmt.Printf("系统代理:  已开启（%s）\n", detail)
	} else {
		fmt.Printf("系统代理:  未开启\n")
	}
	fmt.Printf("TUN:       %v\n", st.Tun)
	return nil
}

func cmdList() error {
	if loadState().ClashSub {
		fmt.Println("当前是 Clash 配置订阅，节点列表见 mihomo 配置")
		return nil
	}
	nodes, err := loadNodes()
	if err != nil {
		return err
	}
	st := loadState()
	for i, n := range nodes {
		mark := " "
		if st.Selected[st.Core] == n.Name {
			mark = "*"
		}
		fmt.Printf("%s [%02d] %-30s %-10s %s:%d\n", mark, i+1, truncate(n.Name, 30), n.Type, n.Server, n.Port)
	}
	return nil
}

func cmdUse(name string) error {
	st := loadState()
	if st.ClashSub {
		return fmt.Errorf("Clash 配置订阅请在 mihomo 配置里改 proxy-groups 的默认项")
	}
	nodes, err := loadNodes()
	if err != nil {
		return err
	}
	found := name == "AUTO" || name == "DIRECT"
	for _, n := range nodes {
		if n.Name == name {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("没有叫 %q 的节点，pmi ls 看列表", name)
	}
	st.Selected[st.Core] = name
	if err := saveState(st); err != nil {
		return err
	}
	if err := regen(); err != nil {
		return err
	}
	fmt.Printf("已切换 %s 内核到: %s\n", st.Core, name)
	if portOpen("127.0.0.1", socksPort) {
		fmt.Println("内核正在运行，重启后生效…")
		return cmdUp(st.Tun)
	}
	return nil
}

func cmdTest() error {
	st := loadState()
	if st.Core != "mihomo" {
		return fmt.Errorf("延迟测试当前只支持 mihomo（其它内核请用各自日志/面板看）")
	}
	if !portOpen("127.0.0.1", apiPort) {
		return fmt.Errorf("mihomo 没在运行，先 pmi up")
	}
	nodes, err := loadNodes()
	if err != nil {
		if st.ClashSub {
			return fmt.Errorf("Clash 配置订阅不做逐节点测速")
		}
		return err
	}
	for _, n := range nodes {
		d, err := mihomoDelay(n.Name)
		if err != nil {
			fmt.Printf("%-30s 失败: %v\n", truncate(n.Name, 30), err)
			continue
		}
		fmt.Printf("%-30s %d ms\n", truncate(n.Name, 30), d)
	}
	return nil
}

// ---------- helpers ----------

func portOpen(host string, port int) bool {
	c, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", host, port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func mustDarwin(what string) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("%s 只在 macOS 上可用（当前 %s）", what, runtime.GOOS)
	}
	return nil
}
