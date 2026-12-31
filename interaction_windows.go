// 原生鼠标交互、应用拖放排序、专注模式和右键菜单。
package main

import (
	"image"
	"slices"
	"strconv"
	"unsafe"

	"github.com/lxn/win"
)

var appendMenu = user32.NewProc("AppendMenuW")

func (d *desktop) openItem(t target) {
	if t.action == "dock" {
		if t.id == moreRunning || t.id == moreMinimized {
			d.contextMenu(t)
			return
		}
		if snapshot, changed := d.recheckWindows(t.id, d.snapshot, currentWindowState); changed {
			d.snapshot = snapshot
			d.repaintDock()
			d.requestIcons()
			d.signalWindows()
		}
		if w, ok := d.activity.byID[t.id]; ok {
			d.switchWindow(w)
			return
		}
		// 右侧和临时图标只代表已有窗口。主区的目录项才可在最后一个窗口关闭后重新启动。
		if transientID(t.id) {
			d.notify("窗口已关闭或已还原")
			d.signalWindows()
			return
		}
	}
	d.launch(t.id)
}

func (d *desktop) contextMenu(t target) {
	d.activation++
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return
	}
	defer win.DestroyMenu(menu)
	var actions []func()
	addItem := func(name string, flags uintptr, action func()) {
		actions = append(actions, action)
		appendMenu.Call(uintptr(menu), win.MF_STRING|flags, uintptr(len(actions)), uintptr(unsafe.Pointer(wide(name))))
	}
	add := func(name string, action func()) { addItem(name, 0, action) }
	// 打开原生菜单前记录前台窗口，此后菜单会临时获得焦点。
	foreground := win.GetForegroundWindow()
	if foreground == d.popup || foreground == d.hwnd {
		foreground = d.lastForeground
	}
	if root := win.GetAncestor(foreground, win.GA_ROOTOWNER); root != 0 && win.IsWindowVisible(root) {
		foreground = root
	}
	addWindows := func(id string, group []appWindow, prefix bool) {
		appName := d.apps[d.iconID(id)].Name
		for _, item := range windowChoices(appName, group, uintptr(foreground)) {
			flags := uintptr(0)
			if item.checked {
				flags = win.MF_CHECKED
			}
			name := item.name
			if prefix {
				name = menuText(appName) + "  ·  " + name
			}
			addItem(name, flags, func() { d.switchWindow(item.window) })
		}
	}
	if ids := d.overflow(t.id); len(ids) > 0 {
		for _, id := range ids {
			group := d.menuWindows(id)
			switch {
			case len(group) > 1 || t.id == moreMinimized && len(group) == 1:
				addWindows(id, group, true)
			case len(group) == 1:
				add(menuText(d.apps[id].Name), func() { d.switchWindow(group[0]) })
			case d.launches[id] != nil:
				addItem(menuText(d.apps[id].Name)+"（启动中）", win.MF_GRAYED, nil)
			}
		}
		if len(actions) == 0 {
			d.signalWindows()
			return
		}
		appendMenu.Call(uintptr(menu), win.MF_SEPARATOR, 0, 0)
	} else if t.action == "grid" || t.action == "dock" {
		group := d.menuWindows(t.id)
		if len(group) == 0 && d.activity.minGroups[t.id] != nil {
			d.signalWindows()
			return
		}
		if len(group) > 0 {
			addWindows(t.id, group, false)
			appendMenu.Call(uintptr(menu), win.MF_SEPARATOR, 0, 0)
		}
		if len(group) == 0 || t.action == "grid" {
			add("打开", func() { d.openItem(t) })
		}
		if !fixed(t.id) {
			pinned := slices.Contains(d.pins, t.id)
			if !pinned {
				add("固定到 Dock", func() { d.pin(t.id, "", false) })
			}
			if _, running := d.activity.byID[t.id]; running && pinned {
				add("取消固定（关闭后隐藏）", func() { d.pin(t.id, "", true) })
			} else if running && slices.Contains(d.suggestions, t.id) {
				add("关闭后不再推荐", func() { d.pin(t.id, "", true) })
			} else if !running && (pinned || slices.Contains(d.autoIDs, t.id)) {
				add("从 Dock 移除", func() { d.pin(t.id, "", true) })
			}
		}
		if len(group) == 0 || t.action == "grid" || !fixed(t.id) {
			appendMenu.Call(uintptr(menu), win.MF_SEPARATOR, 0, 0)
		}
	} else {
		add("应用程序", func() { d.show(false) })
	}
	name := "持续隐藏系统任务栏"
	if d.prefs.AutoHideTaskbar {
		name = "恢复原任务栏设置"
	}
	add(name, func() { d.changeTaskbar(!d.prefs.AutoHideTaskbar) })
	if d.focusHotkey {
		add(focusMenuLabel, d.toggleFocus)
	}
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
	d.signalWindows()
	if choice > 0 && int(choice) <= len(actions) && actions[choice-1] != nil {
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
		if t.id == "downloads" || len(d.autoIDs) > 0 && t.id == d.autoIDs[0] {
			return t.id
		}
		if !fixed(t.id) && p.X < (t.box.Min.X+t.box.Max.X)/2 {
			return t.id
		}
	}
	return "downloads"
}

func (d *desktop) leaveDock() {
	if d.hovered.action == "dock" {
		d.moveDock(target{}, 0)
	}
	d.scheduleHide()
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
			// 分层窗口的全透明像素会穿透鼠标。快速横跨图标间隙时，略等下一次移入再收起放大效果。
			if d.prefs.Background == styleClear && d.hovered.action == "dock" && win.SetTimer(d.hwnd, dockLeaveTimer, 60, 0) != 0 {
				return
			}
			d.leaveDock()
		} else if d.hovered.action != "dock" {
			d.hovered = target{}
			d.invalidate()
		}
	case win.WM_MOUSEMOVE:
		if dock && d.prefs.Background == styleClear {
			win.KillTimer(d.hwnd, dockLeaveTimer)
		}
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
			// 保持相同的逻辑像素阈值，避免高 DPI 下轻微抖动把一次点击变成拖放。
			threshold := max(6, c.px(6))
			if d.dragging || diff.X*diff.X+diff.Y*diff.Y > threshold*threshold {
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
		d.activation++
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
		} else if pressed.action == hit.action && pressed.id == hit.id {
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
		d.openItem(t)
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
	case "topMode":
		d.prefs.TopBar = t.id
		d.top.retries = 0
		d.top.failed = false
		d.positionBar(true)
	case "topStyle":
		glass := t.id == "glass"
		if glass == d.prefs.TopGlass {
			return
		}
		d.prefs.TopGlass = glass
		if d.top.visible {
			d.top.refreshBlur(d.prefs.TopGlass)
			d.repaintBar()
			d.placeBarBlur()
		}
	case "background":
		style := dockStyle(t.id)
		if !style.valid() || style == d.prefs.Background {
			return
		}
		win.KillTimer(d.hwnd, dockLeaveTimer)
		d.prefs.Background = style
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
		d.collapsed = false
		d.bottom.failed = false
	case "startup":
		d.changeStartup()
		return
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
	d.positionBar(false)
	d.redraw()
}
