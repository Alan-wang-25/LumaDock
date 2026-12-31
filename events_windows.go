// 分发托盘、专注模式快捷键、上下栏和应用面板消息，窗口线程不等待 Shell 操作。
package main

import (
	"image"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func (d *desktop) notify(message string) {
	d.notice = message
	d.collapsed = false
	d.repaintDock()
	win.SetTimer(d.hwnd, noticeTimer, 2600, 0)
}

func (d *desktop) scheduleHide() {
	win.KillTimer(d.hwnd, hideTimer)
	if d.prefs.AutoHide && !d.panelOpen && !d.menuOpen && !d.dragging && d.notice == "" && len(d.launches) == 0 {
		win.SetTimer(d.hwnd, hideTimer, 900, 0)
	}
}
func (d *desktop) timer(id uintptr) {
	switch id {
	case visibilityTimer:
		d.keepTaskbarsHidden(0)
		d.visibility()
		return
	case relayoutTimer:
		d.place()
	case barUpdateTimer:
		d.updateBar(false)
		return
	case radioTimer:
		d.checkRadioPermission()
		return
	case barPositionTimer:
		win.KillTimer(d.hwnd, id)
		d.positionBar(true)
		return
	case dockLeaveTimer:
		d.leaveDock()
	case barRetryTimer:
		if d.prefs.AutoHideTaskbar {
			d.changeTaskbar(true)
		}
	case iconTimer:
		d.requestIcons()
	case releaseTimer:
		d.releaseIdle()
	case hideTimer:
		if d.prefs.AutoHide && d.revealUntil.IsZero() && !d.panelOpen && !d.menuOpen && !d.dragging && d.hovered.action != "dock" && len(d.launches) == 0 {
			d.collapsed = true
			d.repaintDock()
		}
	case noticeTimer:
		d.notice = ""
		d.repaintDock()
		d.scheduleHide()
	}
	win.KillTimer(d.hwnd, id)
}

func (d *desktop) dockProc(h win.HWND, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case wmHoverFrame:
		d.hoverFrame()
		return 0
	case wmRun:
		select {
		case fn := <-d.queue:
			if !d.closing() {
				fn()
			}
		default:
		}
		return 0
	case wmTray:
		switch l {
		case win.WM_LBUTTONUP:
			d.toggle()
		case win.WM_RBUTTONUP:
			d.contextMenu(target{})
		}
		return 0
	case d.taskbarRestart:
		if d.tray.HWnd != 0 {
			d.explorer++
			d.bottom.failed = false
			d.top.failed = false
			d.top.taskbarHidden = false
			d.addTray()
			if d.prefs.AutoHideTaskbar {
				d.barRetries = 0
				d.changeTaskbar(true)
			}
			win.PostMessage(h, wmPlace, 0, 0)
		}
	case wmOpen:
		// 跨进程消息可能在窗口创建期间到达。将显示动作交给事件循环，避免重入半初始化的面板。
		if d.closing() || win.PostMessage(h, wmShowPanel, 0, 0) == 0 {
			return openBusy
		}
		return 1
	case wmShowPanel:
		// 双击程序只打开或唤起面板，连续的启动请求不会交替打开、关闭。
		if d.closing() {
			return 0
		}
		if d.panelOpen {
			win.SetForegroundWindow(d.popup)
		} else {
			d.show(false)
		}
		return 0
	case win.WM_HOTKEY:
		if w == focusKey && d.focusHotkey {
			d.toggleFocus()
			return 0
		}
		if w == restoreBarKey {
			d.changeTaskbar(false)
			return 0
		}
		d.toggle()
		return 0
	case win.WM_TIMER:
		d.timer(w)
		return 0
	case win.WM_SETTINGCHANGE, win.WM_DISPLAYCHANGE, win.WM_DPICHANGED:
		win.PostMessage(h, wmPlace, 0, 0)
	case wmPlace:
		d.refreshGlass()
		if d.top.visible {
			d.top.refreshBlur(d.prefs.TopGlass)
			d.placeBarBlur()
		}
		d.place()
		return 0
	case wmCheckScreen:
		d.visibility()
		d.updateBar(false)
		return 0
	case win.WM_POWERBROADCAST, win.WM_TIMECHANGE:
		d.updateBar(false)
	case win.WM_CLOSE:
		d.quit()
		return 0
	case wmStop:
		d.top.destroy()
		if d.bottom.hwnd != 0 {
			win.DestroyWindow(d.bottom.hwnd)
		}
		if d.frames.timer != nil {
			d.frames.timer.Stop()
		}
		if d.glass.hwnd != 0 {
			win.DestroyWindow(d.glass.hwnd)
		}
		win.DestroyWindow(d.popup)
		win.DestroyWindow(h)
		return 0
	case win.WM_ENDSESSION:
		if w != 0 {
			d.quit()
			<-d.stopped
		}
	case win.WM_DESTROY:
		win.PostQuitMessage(0)
		return 0
	case win.WM_MOUSEMOVE, win.WM_LBUTTONDOWN, win.WM_LBUTTONUP, win.WM_RBUTTONUP, win.WM_MOUSELEAVE, win.WM_CAPTURECHANGED:
		d.pointer(h, msg, l)
		return 0
	}
	return win.DefWindowProc(h, msg, w, l)
}

func (d *desktop) panelProc(h win.HWND, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case win.WM_CLOSE:
		d.quit()
		return 0
	case win.WM_ACTIVATE:
		if w&0xffff == win.WA_INACTIVE && !d.menuOpen {
			d.dismiss()
		}
	case win.WM_KEYDOWN:
		if d.key(w) {
			return 0
		}
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		dc := win.BeginPaint(h, &ps)
		if d.panelOpen && d.panelScale > 0 {
			d.drawPanel(d.panelScale)
			b := &d.panelBitmap
			if b.paint(&d.panel, false) {
				win.BitBlt(dc, 0, 0, int32(b.w), int32(b.h), b.dc, 0, 0, win.SRCCOPY)
			}
		}
		win.EndPaint(h, &ps)
		return 0
	case win.WM_CTLCOLOREDIT:
		p := d.colors()
		win.SetTextColor(win.HDC(w), colorRef(p.ink))
		win.SetBkColor(win.HDC(w), colorRef(p.bg))
		return uintptr(d.editBrush)
	case win.WM_COMMAND:
		if win.HWND(l) == d.edit && w>>16 == win.EN_CHANGE {
			var buf [130]uint16
			win.SendMessage(d.edit, win.WM_GETTEXT, uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
			d.query = windows.UTF16ToString(buf[:])
			d.group = 0
			d.filter()
			d.scheduleIcons()
			d.invalidate()
		}
	case win.WM_MOUSEWHEEL:
		d.wheel(w)
		return 0
	case win.WM_MOUSEMOVE, win.WM_LBUTTONDOWN, win.WM_LBUTTONUP, win.WM_RBUTTONUP, win.WM_MOUSELEAVE, win.WM_CAPTURECHANGED:
		d.pointer(h, msg, l)
		return 0
	}
	return win.DefWindowProc(h, msg, w, l)
}

func mousePoint(l uintptr) image.Point {
	return image.Pt(int(int16(l)), int(int16(l>>16)))
}

func (d *desktop) wheel(w uintptr) {
	if d.options {
		return
	}
	d.scroll(d.offset - int(int16(w>>16))/120)
}

func (d *desktop) scroll(row int) {
	d.offset = max(0, min(d.maxOffset(), row))
	d.selected = -1
	d.invalidate()
	d.scheduleIcons()
}
func (d *desktop) key(code uintptr) bool {
	switch code {
	case win.VK_ESCAPE:
		if d.options {
			d.show(false)
		} else {
			d.dismiss()
		}
	case win.VK_F5:
		d.scan()
	case win.VK_RETURN:
		if !d.options && len(d.results) > 0 {
			d.launch(d.results[max(0, d.selected)])
		}
	case win.VK_PRIOR:
		d.scroll(d.offset - rows)
	case win.VK_NEXT:
		d.scroll(d.offset + rows)
	case win.VK_LEFT, win.VK_RIGHT, win.VK_UP, win.VK_DOWN:
		if d.options || len(d.results) == 0 {
			return false
		}
		if d.selected < 0 && d.query != "" && (code == win.VK_LEFT || code == win.VK_RIGHT) {
			return false
		}
		if d.selected < 0 {
			d.selected = d.offset * columns
		} else {
			delta := map[uintptr]int{win.VK_LEFT: -1, win.VK_RIGHT: 1, win.VK_UP: -columns, win.VK_DOWN: columns}
			d.selected = max(0, min(len(d.results)-1, d.selected+delta[code]))
		}
		row := d.selected / columns
		d.offset = max(row-rows+1, min(d.offset, row))
		d.scheduleIcons()
		d.invalidate()
	default:
		return false
	}
	return true
}
