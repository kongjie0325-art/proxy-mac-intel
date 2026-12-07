//go:build darwin || windows

package main

import (
	_ "embed"
	"fmt"
	"runtime"
	"time"

	"fyne.io/systray"

	"github.com/kongjie0325-art/proxy-mac-intel/internal/i18n"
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

	mOpen := systray.AddMenuItem(i18n.T("tray.open"), i18n.T("tray.open_tip"))
	mPower := systray.AddMenuItem(i18n.T("tray.power_on"), i18n.T("tray.power_tip"))
	systray.AddSeparator()

	mMode := systray.AddMenuItem(i18n.T("tray.mode"), i18n.T("tray.mode_tip"))
	mRule := mMode.AddSubMenuItemCheckbox(i18n.T("tray.rule"), i18n.T("tray.rule_tip"), true)
	mGlobal := mMode.AddSubMenuItemCheckbox(i18n.T("tray.global"), i18n.T("tray.global_tip"), false)
	mDirect := mMode.AddSubMenuItemCheckbox(i18n.T("tray.direct"), i18n.T("tray.direct_tip"), false)

	mCore := systray.AddMenuItem(i18n.T("tray.core"), i18n.T("tray.core_tip"))
	mMihomo := mCore.AddSubMenuItemCheckbox("mihomo", i18n.T("tray.mihomo_tip"), true)
	mSingbox := mCore.AddSubMenuItemCheckbox("sing-box", "", false)
	mXray := mCore.AddSubMenuItemCheckbox("Xray", i18n.T("tray.xray_tip"), false)

	mTun := systray.AddMenuItemCheckbox(i18n.T("tray.tun"), i18n.T("tray.tun_tip"), false)
	systray.AddSeparator()

	// 语言二级菜单：切换后立即生效并持久化到 state.json
	mLang := systray.AddMenuItem(i18n.T("tray.lang"), "")
	langItems := map[string]*systray.MenuItem{}
	for _, tag := range pmi.AvailableLangs() {
		label := i18n.T("tray.lang_en")
		if tag == i18n.ZHCN {
			label = i18n.T("tray.lang_zh")
		}
		langItems[tag] = mLang.AddSubMenuItemCheckbox(label, "", tag == pmi.CurrentLang())
	}
	systray.AddSeparator()
	mQuit := systray.AddMenuItem(i18n.T("tray.quit"), "")

	apply := func(err error) {
		if err != nil {
			systray.SetTitle("⚠︎")
			systray.SetTooltip(fmt.Sprintf(i18n.T("tray.tip_error"), err.Error()))
			return
		}
		systray.SetTitle("")
		systray.SetTooltip("PMI " + h.Version)
	}

	// 状态同步：菜单文案/勾选跟随真实状态
	go func() {
		for {
			s := pmi.Snapshot()
			if s.Running && s.Tun {
				mPower.SetTitle(i18n.T("tray.power_on_tun"))
			} else if s.Running {
				mPower.SetTitle(i18n.T("tray.power_off"))
			} else {
				mPower.SetTitle(i18n.T("tray.power_on"))
			}
			if s.Running {
				systray.SetTooltip(fmt.Sprintf(i18n.T("tray.tip_connected"), s.CurrentNode))
			} else {
				systray.SetTooltip(i18n.T("tray.tip_disconnected"))
			}
			setCheck(mRule, s.Mode == "rule")
			setCheck(mGlobal, s.Mode == "global")
			setCheck(mDirect, s.Mode == "direct")
			setCheck(mMihomo, s.Core == "mihomo")
			setCheck(mSingbox, s.Core == "singbox")
			setCheck(mXray, s.Core == "xray")
			setCheck(mTun, s.Tun)
			for tag, item := range langItems {
				setCheck(item, tag == pmi.CurrentLang())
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
				systray.SetTooltip(i18n.T("tray.tun_unsupported"))
				continue
			}
			apply(pmi.Up(!s.Tun))
		case <-mQuit.ClickedCh:
			h.Quit()
			systray.Quit()
			return
		}
		// 语言菜单点击（单独处理，避免和上面的 select 抢）
		for tag, item := range langItems {
			select {
			case <-item.ClickedCh:
				if _, err := pmi.SetLang(tag); err != nil {
					apply(err)
				} else {
					relabelTray(mOpen, mPower, mMode, mRule, mGlobal, mDirect, mCore, mTun, mQuit, mLang, langItems)
				}
			default:
			}
		}
	}
}

// relabelTray 在语言切换后立即重刷菜单文案（systray 不支持动态本地化，只能逐项重设）。
func relabelTray(mOpen, mPower, mMode, mRule, mGlobal, mDirect, mCore, mTun, mQuit, mLang *systray.MenuItem, langItems map[string]*systray.MenuItem) {
	mOpen.SetTitle(i18n.T("tray.open"))
	mOpen.SetTooltip(i18n.T("tray.open_tip"))
	mPower.SetTitle(i18n.T("tray.power_off"))
	mPower.SetTooltip(i18n.T("tray.power_tip"))
	mMode.SetTitle(i18n.T("tray.mode"))
	mMode.SetTooltip(i18n.T("tray.mode_tip"))
	mRule.SetTitle(i18n.T("tray.rule"))
	mRule.SetTooltip(i18n.T("tray.rule_tip"))
	mGlobal.SetTitle(i18n.T("tray.global"))
	mGlobal.SetTooltip(i18n.T("tray.global_tip"))
	mDirect.SetTitle(i18n.T("tray.direct"))
	mDirect.SetTooltip(i18n.T("tray.direct_tip"))
	mCore.SetTitle(i18n.T("tray.core"))
	mCore.SetTooltip(i18n.T("tray.core_tip"))
	mTun.SetTitle(i18n.T("tray.tun"))
	mTun.SetTooltip(i18n.T("tray.tun_tip"))
	mQuit.SetTitle(i18n.T("tray.quit"))
	mLang.SetTitle(i18n.T("tray.lang"))
	for tag, item := range langItems {
		label := i18n.T("tray.lang_en")
		if tag == i18n.ZHCN {
			label = i18n.T("tray.lang_zh")
		}
		item.SetTitle(label)
	}
}

func setCheck(item *systray.MenuItem, on bool) {
	if on {
		item.Check()
	} else {
		item.Uncheck()
	}
}
