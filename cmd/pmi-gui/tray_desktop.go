//go:build darwin || windows

package main

import (
	_ "embed"
	"fmt"
	"runtime"
	"time"

	"fyne.io/systray"

	"github.com/kongjie0325-art/proxy-mac-intel/internal/pmi"
)

//go:embed assets/tray.png
var trayIcon []byte

//go:embed assets/trayTemplate.png
var trayTemplate []byte

// runTray 起菜单栏(macOS)/托盘(Windows)图标并阻塞。
func runTray(h trayHandlers) {
	systray.Run(func() { trayReady(h) }, func() {})
}

func trayReady(h trayHandlers) {
	if runtime.GOOS == "darwin" {
		// 模板图标会跟随浅/深色菜单栏自动反色
		systray.SetTemplateIcon(trayTemplate, trayTemplate)
		systray.SetTitle("")
	} else {
		systray.SetIcon(trayIcon)
	}
	systray.SetTooltip("PMI " + h.Version)

	mOpen := systray.AddMenuItem("打开面板", "打开控制面板")
	mPower := systray.AddMenuItem("开启代理", "一键开关")
	systray.AddSeparator()

	mMode := systray.AddMenuItem("代理模式", "规则 / 全局 / 直连")
	mRule := mMode.AddSubMenuItemCheckbox("规则模式", "国内直连，其余走代理", true)
	mGlobal := mMode.AddSubMenuItemCheckbox("全局模式", "全部走代理", false)
	mDirect := mMode.AddSubMenuItemCheckbox("直连模式", "不代理", false)

	mCore := systray.AddMenuItem("内核", "mihomo / sing-box / Xray")
	mMihomo := mCore.AddSubMenuItemCheckbox("mihomo", "协议最全", true)
	mSingbox := mCore.AddSubMenuItemCheckbox("sing-box", "", false)
	mXray := mCore.AddSubMenuItemCheckbox("Xray", "不支持 hysteria2/tuic", false)

	mTun := systray.AddMenuItemCheckbox("TUN 全局", "需管理员权限", false)
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("退出", "")

	apply := func(err error) {
		if err != nil {
			systray.SetTitle("⚠︎")
			systray.SetTooltip("PMI: " + err.Error())
			return
		}
		systray.SetTitle("")
		systray.SetTooltip("PMI " + h.Version)
	}

	// 状态同步：菜单文案/勾选跟随真实状态
	go func() {
		for {
			s := pmi.Snapshot()
			if s.Running {
				mPower.SetTitle("关闭代理")
				systray.SetTooltip(fmt.Sprintf("PMI 已连接 · %s", s.CurrentNode))
			} else {
				mPower.SetTitle("开启代理")
				systray.SetTooltip("PMI 未连接")
			}
			setCheck(mRule, s.Mode == "rule")
			setCheck(mGlobal, s.Mode == "global")
			setCheck(mDirect, s.Mode == "direct")
			setCheck(mMihomo, s.Core == "mihomo")
			setCheck(mSingbox, s.Core == "singbox")
			setCheck(mXray, s.Core == "xray")
			setCheck(mTun, s.Tun)
			if s.Running && s.Tun {
				mPower.SetTitle("关闭代理 (TUN)")
			}
			time.Sleep(2 * time.Second)
		}
	}()

	for {
		select {
		case <-mOpen.ClickedCh:
			h.Open()
		case <-mPower.ClickedCh:
			if pmi.Snapshot().Running {
				apply(pmi.Down())
			} else {
				apply(pmi.Up(pmi.Snapshot().Tun))
			}
		case <-mRule.ClickedCh:
			apply(pmi.SetMode("rule"))
		case <-mGlobal.ClickedCh:
			apply(pmi.SetMode("global"))
		case <-mDirect.ClickedCh:
			apply(pmi.SetMode("direct"))
		case <-mMihomo.ClickedCh:
			apply(pmi.SetCore("mihomo"))
		case <-mSingbox.ClickedCh:
			apply(pmi.SetCore("singbox"))
		case <-mXray.ClickedCh:
			apply(pmi.SetCore("xray"))
		case <-mTun.ClickedCh:
			s := pmi.Snapshot()
			if !s.CanTun {
				systray.SetTooltip("Xray 内核不支持 TUN")
				continue
			}
			apply(pmi.Up(!s.Tun))
		case <-mQuit.ClickedCh:
			h.Quit()
			systray.Quit()
			return
		}
	}
}

func setCheck(item *systray.MenuItem, on bool) {
	if on {
		item.Check()
	} else {
		item.Uncheck()
	}
}
