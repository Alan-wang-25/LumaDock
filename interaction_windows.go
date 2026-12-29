// 原生鼠标交互、应用拖放排序和右键菜单。
package main

import (
	"image"
	"slices"
	"strconv"
	"unsafe"

	"github.com/lxn/win"
)

var appendMenu = user32.NewProc("AppendMenuW")

func (d *desktop) contextMenu(t target) {
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return
	}
	defer win.DestroyMenu(menu)
	var actions []func()
	add := func(name string, action func()) {
		actions = append(actions, action)
		appendMenu.Call(uintptr(menu), win.MF_STRING, uintptr(len(actions)), uintptr(unsafe.Pointer(wide(name))))
	}
	if t.action == "grid" || t.action == "dock" {
		add("打开", func() { d.launch(t.id) })
		if !fixed(t.id) {
			pinned := slices.Contains(d.pins, t.id)
			if !pinned {
				add("固定到 Dock", func() { d.pin(t.id, "", false) })
			}
			if pinned || slices.Contains(d.autoIDs, t.id) {
				add("从 Dock 移除", func() { d.pin(t.id, "", true) })
			}
		}
		appendMenu.Call(uintptr(menu), win.MF_SEPARATOR, 0, 0)
	} else {
		add("应用程序", func() { d.show(false) })
	}
	name := "自动隐藏系统任务栏"
	if d.prefs.AutoHideTaskbar {
		name = "恢复原任务栏设置"
	}
	add(name, func() { d.changeTaskbar(!d.prefs.AutoHideTaskbar) })
	add("偏好设置", func() { d.show(true) })
	add("退出微光", d.quit)
	d.menuOpen = true
	var cursor win.POINT
	win.GetCursorPos(&cursor)
	owner := d.hwnd
	if d.panelOpen {
		owner = d.popup
	}
	win.SetForegroundWindow(owner)
	choice := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON|win.TPM_NONOTIFY, cursor.X, cursor.Y, 0, owner, nil)
	win.PostMessage(owner, win.WM_NULL, 0, 0)
	d.menuOpen = false
	if choice > 0 && int(choice) <= len(actions) {
		actions[choice-1]()
	}
	d.scheduleHide()
}

func (d *desktop) beforePoint() string {
	var pos win.POINT
	win.GetCursorPos(&pos)
	win.ScreenToClient(d.hwnd, &pos)
	p := image.Pt(int(pos.X), int(pos.Y))
	if d.dock.hit(p).action == "" {
		return ""
	}
	for _, t := range d.dock.targets {
		// 拖到自动区时，插入标记停在固定区末尾。
		if len(d.autoIDs) > 0 && t.id == d.autoIDs[0] {
			return t.id
		}
		if !fixed(t.id) && p.X < (t.box.Min.X+t.box.Max.X)/2 {
			return t.id
		}
	}
	return "downloads"
}

func (d *desktop) pointer(hwnd win.HWND, msg uint32, l uintptr) {
	pt := mousePoint(l)
	dock := hwnd == d.hwnd
	c := &d.panel
	var hit target
	if dock {
		c = &d.dock
		hit = d.dockHit(pt)
	} else {
		hit = c.hit(pt)
	}
	switch msg {
	case win.WM_CAPTURECHANGED:
		if d.pressed.action != "" {
			d.pressed = target{}
			d.dragging = false
			d.repaintDock()
		}
	case win.WM_MOUSELEAVE:
		if dock {
			if d.hovered.action == "dock" {
				d.moveDock(target{}, 0)
			}
			d.scheduleHide()
		} else if d.hovered.action != "dock" {
			d.hovered = target{}
			d.invalidate()
		}
	case win.WM_MOUSEMOVE:
		if dock && d.collapsed {
			d.collapsed = false
			d.repaintDock()
			d.scheduleHide()
			return
		}
		if d.pressed.action == "scroll" {
			d.scroll((pt.Y - c.px(115)) * (d.maxOffset() + 1) / c.px(432))
			return
		}
		if (d.pressed.action == "dock" || d.pressed.action == "grid") && !fixed(d.pressed.id) {
			diff := pt.Sub(d.pressPoint)
			if d.dragging || diff.X*diff.X+diff.Y*diff.Y > 36 {
				before := d.beforePoint()
				if !d.dragging || d.dropID != before {
					d.dragging = true
					d.dropID = before
					d.repaintDock()
				}
				return
			}
		}
		track := win.TRACKMOUSEEVENT{DwFlags: win.TME_LEAVE, HwndTrack: hwnd}
		track.CbSize = uint32(unsafe.Sizeof(track))
		win.TrackMouseEvent(&track)
		if dock {
			win.KillTimer(d.hwnd, hideTimer)
			d.moveDock(hit, pt.X)
		} else if d.hovered != hit {
			if d.hovered.action == "dock" {
				d.moveDock(target{}, 0)
			}
			d.hovered = hit
			d.invalidate()
		}
	case win.WM_RBUTTONUP:
		d.contextMenu(hit)
	case win.WM_LBUTTONDOWN:
		d.pressed, d.pressPoint = hit, pt
		if hit.action != "" {
			win.SetCapture(hwnd)
		}
	case win.WM_LBUTTONUP:
		pressed, drag := d.pressed, d.dragging
		d.pressed = target{}
		d.dragging = false
		win.ReleaseCapture()
		if drag {
			if before := d.beforePoint(); before != "" {
				d.pin(pressed.id, before, false)
			}
			d.hovered = target{}
			d.repaintDock()
			d.scheduleHide()
		} else if pressed == hit {
			if hit.action == "scroll" {
				d.scroll((pt.Y - c.px(115)) * (d.maxOffset() + 1) / c.px(432))
			} else {
				d.click(hit)
			}
		}
	}
}

func (d *desktop) click(t target) {
	switch t.action {
	case "grid", "dock":
		d.launch(t.id)
		return
	case "options":
		d.show(true)
		return
	case "done", "clear":
		d.show(false)
		return
	case "category":
		win.SendMessage(d.edit, win.WM_SETTEXT, 0, uintptr(unsafe.Pointer(wide(""))))
		d.query = ""
		d.group, _ = strconv.Atoi(t.id)
		d.filter()
		d.requestIcons()
		d.invalidate()
		win.SetFocus(d.edit)
		return
	case "zoom":
		d.prefs.Zoom = !d.prefs.Zoom
	case "frost":
		d.prefs.Frost = !d.prefs.Frost
		d.refreshGlass()
	case "compact":
		d.prefs.DockWidth = 0
	case "wide":
		d.prefs.DockWidth = 92
	case "shorten", "lengthen":
		width := d.prefs.DockWidth
		if width == 0 {
			width = d.plate.Dx() * 100 / int(d.work.Right-d.work.Left)
		}
		if t.action == "shorten" {
			width -= 2
		} else {
			width += 2
		}
		d.prefs.DockWidth = max(50, min(width, 96))
	case "fill":
		d.prefs.AutoFill = !d.prefs.AutoFill
	case "auto":
		d.prefs.AutoHide = !d.prefs.AutoHide
	case "dark":
		d.prefs.Dark = !d.prefs.Dark
	case "larger":
		d.prefs.Size = min(72, d.prefs.Size+2)
	case "smaller":
		d.prefs.Size = max(36, d.prefs.Size-2)
	case "taskbar":
		d.changeTaskbar(!d.prefs.AutoHideTaskbar)
		return
	case "refresh":
		d.scan()
		return
	case "quit":
		d.quit()
		return
	default:
		return
	}
	d.save()
	d.redraw()
}
