//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func networkServices() []string {
	out, err := exec.Command("networksetup", "-listallnetworkservices").Output()
	if err != nil {
		return nil
	}
	var svcs []string
	for i, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if i == 0 || line == "" || strings.HasPrefix(line, "*") {
			continue // 第一行是说明；带 * 的是被停用的服务
		}
		svcs = append(svcs, line)
	}
	return svcs
}

func run(args ...string) error {
	out, err := exec.Command("networksetup", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("networksetup %s: %v %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func setSystemProxy(on bool) error {
	svcs := networkServices()
	if len(svcs) == 0 {
		return fmt.Errorf("没找到网络服务")
	}
	var lastErr error
	okCount := 0
	for _, s := range svcs {
		var err error
		if on {
			if err = run("-setwebproxy", s, "127.0.0.1", strconv.Itoa(httpPort)); err == nil {
				err = run("-setsecurewebproxy", s, "127.0.0.1", strconv.Itoa(httpPort))
			}
			if err == nil {
				err = run("-setsocksfirewallproxy", s, "127.0.0.1", strconv.Itoa(socksPort))
			}
			if err == nil {
				_ = run("-setproxybypassdomains", s, "127.0.0.1", "localhost", "*.local", "10.0.0.0/8", "192.168.0.0/16")
			}
		} else {
			_ = run("-setwebproxystate", s, "off")
			_ = run("-setsecurewebproxystate", s, "off")
			_ = run("-setsocksfirewallproxystate", s, "off")
		}
		if err != nil {
			lastErr = err
		} else {
			okCount++
		}
	}
	if okCount == 0 && lastErr != nil {
		return lastErr
	}
	return nil
}

func unsetSystemProxy() error {
	svcs := networkServices()
	for _, s := range svcs {
		_ = run("-setwebproxystate", s, "off")
		_ = run("-setsecurewebproxystate", s, "off")
		_ = run("-setsocksfirewallproxystate", s, "off")
	}
	return nil
}

func systemProxyState() (bool, string) {
	svcs := networkServices()
	if len(svcs) == 0 {
		return false, ""
	}
	out, err := exec.Command("networksetup", "-getwebproxy", svcs[0]).Output()
	if err != nil {
		return false, ""
	}
	enabled, server, port := false, "", ""
	for _, line := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "Enabled":
			enabled = strings.EqualFold(v, "Yes")
		case "Server":
			server = v
		case "Port":
			port = v
		}
	}
	if enabled {
		return true, fmt.Sprintf("%s（%s），服务=%s", server+":"+port, "HTTP", svcs[0])
	}
	return false, ""
}
