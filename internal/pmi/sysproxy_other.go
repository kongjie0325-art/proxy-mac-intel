//go:build !darwin && !windows

package pmi

import "fmt"

func setSystemProxy(on bool) error {
	return fmt.Errorf("系统代理设置只在 macOS 上实现（当前系统不支持，可用 --tun 或在系统设置里手动填 127.0.0.1:%d）", httpPort)
}

func unsetSystemProxy() error { return nil }

func systemProxyState() (bool, string) { return false, "" }
