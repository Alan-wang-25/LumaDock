// 设置主屏幕 DPI、原生分层 Dock 和带系统输入框的圆角启动器窗口。
package main

import (
	"image"
	"math"
	"runtime/debug"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	windowsGDI       = windows.NewLazySystemDLL("gdi32.dll")
	setRgn           = user32.NewProc("SetWindowRgn")
	roundRgn         = windowsGDI.NewProc("CreateRoundRectRgn")
	registerHotKey   = user32.NewProc("RegisterHotKey")
	unregisterHotKey = user32.NewProc("UnregisterHotKey")
)

func (d *desktop) place() {
	var screen win.MONITORINFO
	screen.CbSize = uint32(unsafe.Sizeof(screen))
	if !win.GetMonitorInfo(win.MonitorFromWindow(0, win.MONITOR_DEFAULTTOPRIMARY), &screen) {
		return
	}
	d.monitor, d.work = screen.RcMonitor, screen.RcWork
	d.atBottom = d.work.Bottom >= d.monitor.Bottom-8
	d.dpi = max(1, float64(win.GetDpiForWindow(d.hwnd))/96)
	d.frames.refreshRate()
	d.redraw()
	d.visibility()
}

func (d *desktop) repaintDock() {
	if d.dpi == 0 {
		return
	}
	d.drawDock(int(d.work.Right-d.work.Left), d.dpi)
	if d.dockBitmap.paint(&d.dock, true) {
		b := &d.dockBitmap
		b.present(d.hwnd, (d.work.Left+d.work.Right-int32(b.w))/2, d.work.Bottom-int32(b.h))
		d.syncGlass()
	}
}

func (d *desktop) redraw() {
	d.resetHover()
	d.repaintDock()
	// 尺寸或工作区变动后，等自动项确定再申请当前所需的图标。
	d.requestIcons()
	if !d.panelOpen {
		return
	}
	w, h := d.work.Right-d.work.Left, d.work.Bottom-d.work.Top
	gap := int32(d.dpi * float64(d.size+54))
	d.panelScale = min(d.dpi, float64(w-20)/panelWidth, float64(h-gap-12)/panelHeight)
	d.panelScale = max(.4, d.panelScale)
	px := func(v int) int32 { return int32(math.Round(float64(v) * d.panelScale)) }
	pw, ph := px(panelWidth), px(panelHeight)
	win.SetWindowPos(d.popup, win.HWND_TOPMOST, d.work.Left+(w-pw)/2, d.work.Bottom-gap-ph, pw, ph, win.SWP_NOACTIVATE)
	region, _, _ := roundRgn.Call(0, 0, uintptr(pw+1), uintptr(ph+1), uintptr(px(54)), uintptr(px(54)))
	if region != 0 {
		ok, _, _ := setRgn.Call(uintptr(d.popup), region, 1)
		if ok == 0 {
			win.DeleteObject(win.HGDIOBJ(region))
		}
	}
	if d.options {
		win.ShowWindow(d.edit, win.SW_HIDE)
	} else {
		f := font(int(px(22)))
		win.SendMessage(d.edit, win.WM_SETFONT, uintptr(f), 0)
		if d.editFont != 0 {
			win.DeleteObject(win.HGDIOBJ(d.editFont))
		}
		d.editFont = f
		if d.editBrush != 0 {
			win.DeleteObject(win.HGDIOBJ(d.editBrush))
		}
		d.editBrush = win.CreateBrushIndirect(&win.LOGBRUSH{LbColor: colorRef(d.colors().bg)})
		win.MoveWindow(d.edit, px(58), px(14), px(680), px(34), true)
		win.ShowWindow(d.edit, win.SW_SHOWNOACTIVATE)
		win.InvalidateRect(d.edit, nil, true)
	}
	d.invalidate()
}

func (d *desktop) invalidate() {
	if d.panelOpen {
		win.InvalidateRect(d.popup, nil, false)
	}
}

func (d *desktop) show(settings bool) {
	d.activation++
	if settings {
		d.autostart, d.startupError = readStartup()
	}
	win.KillTimer(d.hwnd, releaseTimer)
	win.KillTimer(d.hwnd, hideTimer)
	d.panelOpen, d.options, d.collapsed = true, settings, false
	d.hovered = target{}
	d.group, d.query = 0, ""
	win.SendMessage(d.edit, win.WM_SETTEXT, 0, uintptr(unsafe.Pointer(wide(""))))
	d.filter()
	d.redraw()
	win.ShowWindow(d.hwnd, win.SW_SHOWNOACTIVATE)
	d.syncGlass()
	win.ShowWindow(d.popup, win.SW_SHOW)
	win.SetForegroundWindow(d.popup)
	if settings {
		win.SetFocus(d.popup)
	} else {
		win.SetFocus(d.edit)
	}
}

func (d *desktop) toggle() {
	if d.panelOpen {
		d.dismiss()
	} else {
		d.show(false)
	}
}

func (d *desktop) dismiss() {
	if !d.panelOpen {
		return
	}
	d.panelOpen, d.options = false, false
	win.ShowWindow(d.popup, win.SW_HIDE)
	d.panelBitmap.free()
	d.panel = canvas{}
	d.resetHover()
	d.hovered = target{}
	d.repaintDock()
	d.requestIcons()
	d.scheduleHide()
	d.visibility()
	// 合并快速开关，释放高 DPI 面板的临时内存。
	win.SetTimer(d.hwnd, releaseTimer, 1200, 0)
}

func (d *desktop) releaseIdle() {
	if !d.panelOpen && len(d.launches) == 0 {
		go debug.FreeOSMemory()
	}
}

func rectOf(r win.RECT) image.Rectangle {
	return image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
}

// 最大化窗口通常只覆盖工作区，全屏窗口一般覆盖整个显示器。
func (d *desktop) coversDesktop(hwnd win.HWND) bool {
	if hwnd == 0 || hwnd == d.hwnd || hwnd == d.popup || hwnd == d.glass.hwnd ||
		!win.IsWindowVisible(hwnd) || win.IsIconic(hwnd) || shellSurface(windowClassName(hwnd)) {
		return false
	}
	var r win.RECT
	if !win.GetWindowRect(hwnd, &r) {
		return false
	}
	return coversWorkArea(rectOf(r), rectOf(d.work), int(math.Ceil(3*d.dpi)))
}

func (d *desktop) visibility() {
	if d.dpi == 0 || d.panelOpen || d.menuOpen {
		return
	}
	fg := win.GetForegroundWindow()
	// 切换前台时 Windows 可能短暂返回空句柄，沿用原状态，避免底栏闪现。
	if fg == 0 {
		return
	}
	full := d.coversDesktop(fg)
	if !full {
		if owner := win.GetAncestor(fg, win.GA_ROOTOWNER); owner != fg && owner != 0 {
			full = d.coversDesktop(owner)
		}
	}
	// 持续隐藏系统任务栏时，即使 Explorer 临时重新显示它，也不撤掉微光的图标和玻璃底板。
	hide := full || (!d.prefs.AutoHideTaskbar && d.atBottom && taskbarRaised(d.monitor))
	if hide && win.IsWindowVisible(d.hwnd) {
		win.ShowWindow(d.hwnd, win.SW_HIDE)
		d.resetHover()
	} else if !hide && (!win.IsWindowVisible(d.hwnd) || win.IsIconic(d.hwnd)) {
		d.repaintDock()
		win.ShowWindow(d.hwnd, win.SW_SHOWNOACTIVATE)
	}
	d.syncGlass()
}
