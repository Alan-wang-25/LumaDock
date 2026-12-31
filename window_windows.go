// 管理主屏幕 DPI、分层 Dock 与启动器窗口，按前台窗口的实际占用范围处理显隐。
package main

import (
	"image"
	"math"
	"runtime/debug"
	"time"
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
	asyncKeyState    = user32.NewProc("GetAsyncKeyState")
)

func (d *desktop) place() {
	var screen win.MONITORINFO
	screen.CbSize = uint32(unsafe.Sizeof(screen))
	if !win.GetMonitorInfo(win.MonitorFromWindow(0, win.MONITOR_DEFAULTTOPRIMARY), &screen) {
		return
	}
	d.monitor, d.work = screen.RcMonitor, screen.RcWork
	d.dpi = max(1, float64(win.GetDpiForWindow(d.hwnd))/96)
	d.positionBar(false)
	d.atBottom = d.dockArea().Bottom >= d.monitor.Bottom-8
	d.frames.refreshRate()
	d.redraw()
	d.visibility()
}

// Windows 的工作区已经扣除了底部预留，Dock 自己应画在这块空间里，不能再往上挪一遍。
func (d *desktop) dockArea() win.RECT {
	r := d.work
	if b := d.bottom.bounds; b != (win.RECT{}) {
		r.Bottom = b.Bottom
	}
	return r
}

func (d *desktop) repaintDock() {
	if d.dpi == 0 {
		return
	}
	area := d.dockArea()
	d.drawDock(int(area.Right-area.Left), d.dpi)
	if d.dockBitmap.paint(&d.dock, true) {
		b := &d.dockBitmap
		b.present(d.hwnd, (area.Left+area.Right-int32(b.w))/2, area.Bottom-int32(b.h))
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
	area := d.dockArea()
	w, h := area.Right-area.Left, area.Bottom-area.Top
	gap := int32(d.dpi * float64(d.size+54))
	d.panelScale = min(d.dpi, float64(w-20)/panelWidth, float64(h-gap-12)/panelHeight)
	d.panelScale = max(.4, d.panelScale)
	px := func(v int) int32 { return int32(math.Round(float64(v) * d.panelScale)) }
	pw, ph := px(panelWidth), px(panelHeight)
	win.SetWindowPos(d.popup, win.HWND_TOPMOST, area.Left+(w-pw)/2, area.Bottom-gap-ph, pw, ph, win.SWP_NOACTIVATE)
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
	if d.focusMode {
		d.toggleFocus()
	}
	d.closeStatusPop()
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

const focusMenuLabel = "专注模式（收起上下栏）\tCtrl + Alt + Shift + F"

// 只改变微光的工作区申请，不改应用样式，也不覆盖任务栏和自动隐藏偏好。
func (d *desktop) toggleFocus() {
	if d.closing() {
		return
	}
	d.focusMode = !d.focusMode
	if d.focusMode {
		d.closeStatusPop()
		d.dismiss()
	} else {
		d.top.failed, d.bottom.failed = false, false
		d.scheduleHide()
	}
	d.place()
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

// 占满主屏工作区时，进一步核对客户区和窗口样式。
func (d *desktop) coverage(hwnd win.HWND) windowMode {
	if hwnd == 0 || hwnd == d.hwnd || hwnd == d.popup || hwnd == d.glass.hwnd || hwnd == d.bottom.hwnd || hwnd == d.top.hwnd || hwnd == d.top.popup ||
		!win.IsWindowVisible(hwnd) || win.IsIconic(hwnd) || shellSurface(windowClassName(hwnd)) {
		return windowNormal
	}
	var r win.RECT
	if !win.GetWindowRect(hwnd, &r) {
		return windowNormal
	}
	frame, monitor, work := rectOf(r), rectOf(d.monitor), rectOf(d.work)
	tolerance := int(math.Ceil(3 * d.dpi))
	if !coversWorkArea(frame, work, tolerance) && !coversWorkArea(frame, monitor, tolerance) {
		return windowNormal
	}
	var client image.Rectangle
	var origin win.POINT
	if win.GetClientRect(hwnd, &r) && win.ClientToScreen(hwnd, &origin) {
		client = rectOf(r).Add(image.Pt(int(origin.X), int(origin.Y)))
	}
	var maximizedFrame bool
	if coversWorkArea(frame, monitor, tolerance) {
		style := win.GetWindowLong(hwnd, win.GWL_STYLE)
		maximizedFrame = win.IsZoomed(hwnd) && style&(win.WS_CAPTION|win.WS_THICKFRAME) != 0
	}
	return windowCoverage(frame, client, work, monitor, rectOf(d.bottom.bounds), tolerance, maximizedFrame)
}

// 系统暂时无法预留空间、应用忽略工作区或用户开启了自动隐藏时，仍可从底边唤出。
func (d *desktop) revealDock() bool {
	var pos win.POINT
	var edge, over bool
	if win.GetCursorPos(&pos) {
		pt := image.Pt(int(pos.X), int(pos.Y))
		area := rectOf(d.dockArea())
		edge = pt.In(dockEdge(area, rectOf(d.monitor), d.dpi))
		if edge && d.revealUntil.IsZero() {
			// 正在框选文字或拖动其他窗口时不弹出。
			left, _, _ := asyncKeyState.Call(win.VK_LBUTTON)
			right, _, _ := asyncKeyState.Call(win.VK_RBUTTON)
			edge = (left|right)&0x8000 == 0
		}
		over = d.overDock(pt, area)
	}
	return d.edgeReveal(time.Now(), edge, over)
}

func (d *desktop) visibility() {
	if d.dpi == 0 || d.closing() {
		return
	}
	if d.focusMode {
		d.revealUntil = time.Time{}
		d.showBar(true)
		d.setDockHidden(true)
		return
	}
	if d.panelOpen || d.menuOpen {
		d.showBar(false)
		return
	}
	fg := win.GetForegroundWindow()
	if fg == d.hwnd {
		fg = d.lastForeground
	}
	if fg == d.top.popup || fg == d.top.hwnd {
		fg = d.top.owner
	}
	// 切换前台时 Windows 可能短暂返回空句柄，沿用原状态，避免底栏闪现。
	if fg == 0 {
		return
	}
	mode := d.coverage(fg)
	if mode != windowFullscreen {
		if owner := win.GetAncestor(fg, win.GA_ROOTOWNER); owner != fg && owner != 0 {
			mode = max(mode, d.coverage(owner))
		}
	}
	d.showBar(mode == windowFullscreen)
	// 持续隐藏系统任务栏时，即使 Explorer 临时重新显示它，也不撤掉微光的图标和玻璃底板。
	hide := mode == windowFullscreen || (!d.prefs.AutoHideTaskbar && d.atBottom && taskbarRaised(d.monitor))
	// 桌面自动隐藏时保留短横线，最大化时连短横线一起让位，均可从底边唤出。
	if !hide && (mode == windowOverDock || d.prefs.AutoHide && (d.collapsed || !d.revealUntil.IsZero())) {
		wasOpen := !d.revealUntil.IsZero()
		open := d.revealDock()
		hide = mode == windowOverDock && !open
		if open && d.collapsed {
			d.collapsed = false
			d.repaintDock()
		} else if wasOpen && !open {
			d.scheduleHide()
		}
	} else if !d.revealUntil.IsZero() {
		d.revealUntil = time.Time{}
		d.scheduleHide()
	}
	d.setDockHidden(hide)
}

func (d *desktop) setDockHidden(hide bool) {
	if hide && win.IsWindowVisible(d.hwnd) {
		win.ShowWindow(d.hwnd, win.SW_HIDE)
		d.resetHover()
	} else if !hide && (!win.IsWindowVisible(d.hwnd) || win.IsIconic(d.hwnd)) {
		d.repaintDock()
		win.ShowWindow(d.hwnd, win.SW_SHOWNOACTIVATE)
	}
	d.syncGlass()
}
