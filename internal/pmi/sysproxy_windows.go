//go:build windows

package pmi

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

// Windows 的系统代理是 WinINet 的每用户设置，写在注册表里，
// 需要 InternetSetOption 通知其它程序刷新，否则已运行的浏览器不认。
const inetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

const (
	internetOptionRefresh         = 37
	internetOptionSettingsChanged = 39
)

func setSystemProxy(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, inetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开注册表失败: %w", err)
	}
	defer k.Close()

	if !on {
		if err := k.SetDWordValue("ProxyEnable", 0); err != nil {
			return err
		}
		refreshWinINet()
		return nil
	}

	server := fmt.Sprintf("127.0.0.1:%d", httpPort)
	if err := k.SetDWordValue("ProxyEnable", 1); err != nil {
		return err
	}
	if err := k.SetStringValue("ProxyServer", server); err != nil {
		return err
	}
	_ = k.SetStringValue("ProxyOverride",
		"<local>;localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;192.168.*;*.local")
	refreshWinINet()
	return nil
}

func unsetSystemProxy() error { return setSystemProxy(false) }

func systemProxyState() (bool, string) {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return false, ""
	}
	defer k.Close()
	enable, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enable == 0 {
		return false, ""
	}
	server, _, _ := k.GetStringValue("ProxyServer")
	return true, server
}

func refreshWinINet() {
	dll := syscall.NewLazyDLL("wininet.dll")
	proc := dll.NewProc("InternetSetOptionW")
	for _, opt := range []uintptr{internetOptionSettingsChanged, internetOptionRefresh} {
		_, _, _ = proc.Call(0, opt, uintptr(unsafe.Pointer(nil)), 0)
	}
}
