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

	"github.com/kongjie0325-art/proxy-mac-intel/internal/i18n"
	"gopkg.in/yaml.v3"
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
		fmt.Printf(i18n.T("core.import.clash_ok")+"\n", len(body), configPathFor("mihomo"))
		res, perr := ParseClash(body)
		if perr != nil || len(res.Nodes) == 0 {
			if perr != nil {
				fmt.Printf(i18n.T("api.err.clash_parse_fail")+": %v\n", perr)
			}
			fmt.Println(i18n.T("core.import.clash_no_nodes"))
			return nil
		}
		if err := saveNodes(res.Nodes); err != nil {
			return err
		}
		if err := regen(); err != nil {
			return err
		}
		fmt.Printf(i18n.T("core.import.clash_nodes")+"\n", len(res.Nodes), res.Total)
		if extra := res.ClashOnlyTypes(); extra != "" {
			fmt.Printf(i18n.T("core.import.clash_only")+"\n", extra)
		}
		return nil
	}
	nodes, err := ParseSubscription(body)
	if err != nil {
		label := i18n.T("core.import.label_sub")
		if isFile {
			label = i18n.T("core.import.label_file")
		}
		return fmt.Errorf(i18n.T("core.import.parse_fail"), label, err)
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
	fmt.Printf(i18n.T("core.import.done")+"\n", len(nodes))
	for i, n := range nodes {
		if i >= 30 {
			fmt.Printf(i18n.T("core.import.more")+"\n", len(nodes)-30)
			break
		}
		fmt.Printf("  [%02d] %-28s %-10s %s:%d\n", i+1, truncate(n.Name, 28), n.Type, n.Server, n.Port)
	}
	fmt.Printf(i18n.T("core.import.configs")+"\n",
		configPathFor("mihomo"), configPathFor("singbox"), configPathFor("xray"))
	return nil
}

func readSource(src string) ([]byte, bool, error) {
	if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
		return httpGet(src)
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return nil, false, fmt.Errorf(i18n.T("core.src.bad_source"), err)
	}
	return b, true, nil
}

func looksLikeClash(b []byte) bool {
	s := string(b)
	if !strings.Contains(s, "proxies:") {
		return false
	}
	// 典型 Clash / mihomo 配置的顶层键
	for _, k := range []string{"proxy-groups:", "rules:", "mixed-port:", "external-controller:", "allow-lan:"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	// 兜底：能按 YAML 解析出非空 proxies 数组就算 Clash 订阅
	// （有些订阅只有 proxies + rules，或只有 proxies，且节点类型不一定是我们认识的）
	var probe struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	return yaml.Unmarshal(b, &probe) == nil && len(probe.Proxies) > 0
}

// ---------- up / down ----------

func cmdUp(tun bool) error {
	st := loadState()
	cfg := configPathFor(st.Core)
	// 只有 mihomo 才吃订阅原始 YAML。之前无条件覆盖，导致切到 sing-box/Xray 后
	// 仍把 YAML 喂给它们（sing-box: invalid character 'm' → FATAL），表现为「切了内核起不来」。
	if st.ClashSub && st.Core == "mihomo" {
		cfg = configPathFor("mihomo")
	}
	if _, err := os.Stat(cfg); err != nil {
		return fmt.Errorf(i18n.T("core.up.no_config"), cfg)
	}
	bin, err := coreBin(st.Core)
	if err != nil {
		return err
	}
	_ = cmdDown() // 幂等：先停旧的

	if tun && st.Core == "xray" {
		return fmt.Errorf("%s", i18n.T("core.up.xray_no_tun"))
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
			return fmt.Errorf(i18n.T("core.up.start_fail"), st.Core, err)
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
		return fmt.Errorf(i18n.T("core.up.port_timeout"), st.Core, socksPort, logPath())
	}
	if err := setSystemProxy(true); err != nil {
		fmt.Printf(i18n.T("core.up.sysproxy_warn")+"\n", err, httpPort, socksPort)
	}
	fmt.Printf(i18n.T("core.up.ok")+"\n",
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
	fmt.Printf(i18n.T("core.status.core")+"\n", st.Core)
	fmt.Printf(i18n.T("core.status.config")+"\n", configPathFor(st.Core))
	fmt.Printf("运行状态:  ")
	if running {
		fmt.Printf(i18n.T("core.status.running")+"\n", socksPort)
	} else {
		fmt.Printf("%s\n", i18n.T("core.status.not_running"))
	}
	if st.Core == "mihomo" && !st.ClashSub {
		if sel, err := mihomoSelected(); err == nil && sel != "" {
			fmt.Printf(i18n.T("core.status.node")+"\n", sel)
		}
	} else if !st.ClashSub {
		fmt.Printf(i18n.T("core.status.node")+"\n", st.Selected[st.Core])
	}
	if on, detail := systemProxyState(); on {
		fmt.Printf(i18n.T("core.status.sysproxy_on")+"\n", detail)
	} else {
		fmt.Printf("%s\n", i18n.T("core.status.sysproxy_off"))
	}
	fmt.Printf(i18n.T("core.status.tun")+"\n", st.Tun)
	return nil
}

func cmdList() error {
	nodes, err := loadNodes()
	if err != nil || len(nodes) == 0 {
		if loadState().ClashSub {
			fmt.Println(i18n.T("core.list.clash_note"))
			return nil
		}
		if err != nil {
			return err
		}
		return fmt.Errorf("%s", i18n.T("core.list.empty"))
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
	if st.ClashSub && st.Core == "mihomo" {
		// mihomo 用的是订阅原始 YAML，节点由其中的 proxy-groups 决定
		return fmt.Errorf("%s", i18n.T("core.use.clash_note"))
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
		return fmt.Errorf(i18n.T("core.use.no_node"), name)
	}
	st.Selected[st.Core] = name
	if err := saveState(st); err != nil {
		return err
	}
	if err := regen(); err != nil {
		return err
	}
	fmt.Printf(i18n.T("core.use.switched")+"\n", st.Core, name)
	if portOpen("127.0.0.1", socksPort) {
		fmt.Println(i18n.T("core.use.restart"))
		return cmdUp(st.Tun)
	}
	return nil
}

func cmdTest() error {
	st := loadState()
	if st.Core != "mihomo" {
		return fmt.Errorf("%s", i18n.T("core.test.only_mihomo"))
	}
	if !portOpen("127.0.0.1", apiPort) {
		return fmt.Errorf("%s", i18n.T("core.test.not_running"))
	}
	nodes, err := loadNodes()
	if err != nil {
		if st.ClashSub {
			return fmt.Errorf("%s", i18n.T("core.test.clash_note"))
		}
		return err
	}
	for _, n := range nodes {
		d, err := mihomoDelay(n.Name)
		if err != nil {
			fmt.Printf("%-30s "+i18n.T("core.test.fail")+"\n", truncate(n.Name, 30), err)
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
		return fmt.Errorf(i18n.T("core.err.darwin_only"), what, runtime.GOOS)
	}
	return nil
}
