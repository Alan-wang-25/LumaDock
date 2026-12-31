// 处理顶栏和控制中心的交互，提供 Windows 开始菜单、无线开关、输出设备选择和系统设置。
package main

import (
	"fmt"
	"image"
	"math"
	"runtime"
	"slices"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func (d *desktop) barProc(h win.HWND, msg uint32, w, l uintptr) uintptr {
	b := &d.top
	switch msg {
	case wmAppBar:
		d.barNotification(&b.reservedBar, w)
		return 0
	case win.WM_MOUSEACTIVATE:
		return 3 // MA_NOACTIVATE，保留当前应用的输入焦点
	case win.WM_MOUSELEAVE:
		b.hover = ""
		d.repaintBar()
		return 0
	case win.WM_MOUSEMOVE, win.WM_LBUTTONUP, win.WM_RBUTTONUP:
		if !b.visible || d.closing() {
			return 0
		}
		hit := b.canvas.hit(mousePoint(l))
		switch msg {
		case win.WM_MOUSEMOVE:
			trackLeave(h)
			if hit.action != b.hover {
				b.hover = hit.action
				d.repaintBar()
			}
		case win.WM_RBUTTONUP:
			d.closeStatusPop()
			switch hit.action {
			case "bluetooth", "flight", "sound", "network":
				d.popAction(hit.action + "Settings")
			default:
				d.statusMenu("display")
			}
		case win.WM_LBUTTONUP:
			d.clickStatus(hit.action)
		}
		return 0
	case win.WM_CLOSE:
		d.click(target{action: "topMode", id: "off"})
		return 0
	}
	return win.DefWindowProc(h, msg, w, l)
}

// 单次发送 Windows 键按下和松开，不更改任务栏隐藏设置。按住修饰键时避免组合快捷键。
func (d *desktop) openStart() {
	for _, key := range []uintptr{win.VK_CONTROL, win.VK_MENU, win.VK_SHIFT, win.VK_LWIN, win.VK_RWIN} {
		if v, _, _ := asyncKeyState.Call(key); v&0x8000 != 0 {
			win.PostMessage(d.top.hwnd, win.WM_SYSCOMMAND, win.SC_TASKLIST, 0)
			return
		}
	}
	press := win.KEYBD_INPUT{Type: win.INPUT_KEYBOARD, Ki: win.KEYBDINPUT{WVk: win.VK_LWIN, DwFlags: win.KEYEVENTF_EXTENDEDKEY}}
	keys := [2]win.KEYBD_INPUT{press, press}
	keys[1].Ki.DwFlags |= win.KEYEVENTF_KEYUP
	size := int32(unsafe.Sizeof(press))
	switch win.SendInput(2, unsafe.Pointer(&keys[0]), size) {
	case 0:
		win.PostMessage(d.top.hwnd, win.WM_SYSCOMMAND, win.SC_TASKLIST, 0)
	case 1:
		win.SendInput(1, unsafe.Pointer(&keys[1]), size)
	}
}

func trackLeave(h win.HWND) {
	track := win.TRACKMOUSEEVENT{DwFlags: win.TME_LEAVE, HwndTrack: h}
	track.CbSize = uint32(unsafe.Sizeof(track))
	win.TrackMouseEvent(&track)
}

func (d *desktop) clickStatus(action string) {
	b := &d.top
	if action == "" || b.anchor == action {
		d.closeStatusPop()
		return
	}
	d.activation++
	if d.panelOpen {
		d.dismiss()
	}
	if !b.visible {
		return
	}
	if fg := win.GetForegroundWindow(); fg != 0 && windowPID(fg) != ownPID {
		b.owner = fg
	}
	switch action {
	case "start":
		d.closeStatusPop()
		d.openStart()
	case "launcher":
		d.show(false)
	case "active", "windows", "display", "language":
		d.closeStatusPop()
		d.statusMenu(action)
	case "network", "flight", "sound", "controls", "calendar", "battery", "bluetooth":
		if action == "battery" && !b.hasBattery(d.prefs) {
			return
		}
		b.anchor = action
		b.popKind = action
		if action == "network" || action == "flight" || action == "sound" {
			b.popKind = "controls"
		}
		now := time.Now()
		b.month = time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, now.Location())
		b.popHover = ""
		d.layoutStatusPop()
		if b.popKind == "" {
			return
		}
		win.SetForegroundWindow(b.popup)
		d.updateBar(true)
	}
}

func (b *statusBar) dismiss() {
	if b.popKind == "" {
		return
	}
	b.popKind, b.anchor, b.popHover = "", "", ""
	b.pressed = target{}
	if b.dragging {
		b.dragging = false
		win.ReleaseCapture()
	}
	win.ShowWindow(b.popup, win.SW_HIDE)
	b.popBitmap.free()
	b.pop = canvas{}
	b.outputs = outputPanel{changing: b.outputs.changing}
}
func (d *desktop) closeStatusPop() {
	if d.top.popKind != "" {
		d.top.dismiss()
		d.repaintBar()
	}
}

func (d *desktop) layoutStatusPop() {
	b := &d.top
	if b.popKind == "" {
		return
	}
	r := b.bounds
	h := popHeight(b.popKind, b.outputs)
	space := int(d.work.Bottom - r.Bottom)
	scale := min(d.dpi, float64(r.Right-r.Left-16)/popWidth, float64(space-16)/float64(h))
	if scale < .4 {
		d.closeStatusPop()
		return
	}
	px := func(n int) int32 { return int32(math.Round(float64(n) * scale)) }
	x := r.Right - px(10)
	for _, t := range b.canvas.targets {
		if t.action == b.anchor {
			x = min(x, r.Left+int32(t.box.Max.X)+px(8))
			break
		}
	}
	left := max(r.Left+px(8), x-px(popWidth))
	b.pop.scale = scale
	d.drawStatusPop()
	region, _, _ := roundRgn.Call(0, 0, uintptr(px(popWidth)+1), uintptr(px(h)+1), uintptr(px(36)), uintptr(px(36)))
	if region != 0 {
		if ok, _, _ := setRgn.Call(uintptr(b.popup), region, 0); ok == 0 {
			win.DeleteObject(win.HGDIOBJ(region))
		}
	}
	win.SetWindowPos(b.popup, win.HWND_TOPMOST, left, r.Bottom+px(6), px(popWidth), px(h), win.SWP_SHOWWINDOW|win.SWP_NOACTIVATE)
	d.repaintStatusPop()
}

func (d *desktop) drawStatusPop() {
	b := &d.top
	b.pop.drawStatusPop(b.popKind, b.data, b.month, time.Now(), b.pop.scale, b.popHover, b.hasBattery(d.prefs), b.outputs)
}
func (d *desktop) repaintStatusPop() {
	if d.top.popKind != "" {
		win.InvalidateRect(d.top.popup, nil, false)
	}
}

func (d *desktop) statusPopProc(h win.HWND, msg uint32, w, l uintptr) uintptr {
	b := &d.top
	switch msg {
	case win.WM_CLOSE:
		d.closeStatusPop()
		return 0
	case win.WM_ACTIVATE:
		if w&0xffff == win.WA_INACTIVE {
			d.closeStatusPop()
		}
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_PAINT:
		var ps win.PAINTSTRUCT
		dc := win.BeginPaint(h, &ps)
		if b.popKind != "" && b.pop.scale > 0 {
			d.drawStatusPop()
			img := &b.popBitmap
			if img.paint(&b.pop, false) {
				win.BitBlt(dc, 0, 0, int32(img.w), int32(img.h), img.dc, 0, 0, win.SRCCOPY)
			}
		}
		win.EndPaint(h, &ps)
		return 0
	case win.WM_KEYDOWN:
		if w == win.VK_ESCAPE {
			d.closeStatusPop()
			return 0
		}
		if b.popKind == "outputs" {
			switch w {
			case win.VK_BACK:
				d.popAction("controls")
			case win.VK_LEFT, win.VK_PRIOR:
				d.popAction("outputPrev")
			case win.VK_RIGHT, win.VK_NEXT:
				d.popAction("outputNext")
			}
			return 0
		}
		if b.popKind == "calendar" {
			switch w {
			case win.VK_LEFT, win.VK_PRIOR:
				d.popAction("prev")
			case win.VK_RIGHT, win.VK_NEXT:
				d.popAction("next")
			case win.VK_HOME:
				d.popAction("today")
			}
			return 0
		}
	case win.WM_MOUSEWHEEL:
		if b.popKind == "outputs" {
			if int16(w>>16) > 0 {
				d.popAction("outputPrev")
			} else if int16(w>>16) < 0 {
				d.popAction("outputNext")
			}
			return 0
		}
	case win.WM_MOUSEMOVE, win.WM_LBUTTONDOWN, win.WM_LBUTTONUP, win.WM_RBUTTONUP, win.WM_CAPTURECHANGED, win.WM_MOUSELEAVE:
		if b.popKind != "" {
			pt := mousePoint(l)
			hit := b.pop.hit(pt)
			switch msg {
			case win.WM_MOUSELEAVE:
				b.popHover = ""
				d.repaintStatusPop()
			case win.WM_MOUSEMOVE:
				if b.dragging {
					d.adjustVolume(b.pressed.box, pt.X)
					return 0
				}
				trackLeave(h)
				hover := hit.action
				if hit.action == "selectOutput" {
					hover = hit.id
				}
				if b.popHover != hover {
					b.popHover = hover
					d.repaintStatusPop()
				}
			case win.WM_LBUTTONDOWN:
				b.pressed = hit
				if hit.action == "slider" {
					b.dragging = true
					win.SetCapture(h)
					d.adjustVolume(hit.box, pt.X)
				}
			case win.WM_RBUTTONUP:
				switch hit.action {
				case "bluetooth", "bluetoothToggle", "bluetoothSettings":
					d.popAction("bluetoothSettings")
				case "wifi", "wifiToggle", "wifiSettings":
					d.popAction("wifiSettings")
				case "flightToggle", "flightSettings":
					d.popAction("flightSettings")
				case "slider", "mute", "outputs", "selectOutput":
					d.popAction("soundSettings")
				}
			case win.WM_CAPTURECHANGED:
				b.dragging = false
				b.pressed = target{}
			case win.WM_LBUTTONUP:
				pressed := b.pressed
				b.pressed = target{}
				if b.dragging {
					b.dragging = false
					win.ReleaseCapture()
					d.adjustVolume(pressed.box, pt.X)
				} else if pressed == hit {
					d.activatePopTarget(hit)
				}
			}
		}
		return 0
	}
	return win.DefWindowProc(h, msg, w, l)
}

func (d *desktop) adjustVolume(r image.Rectangle, x int) {
	b := &d.top
	level := volumeAt(r, x)
	if b.dragging && b.data.Sound.Volume == level && !b.data.Sound.Muted {
		return
	}
	b.data.Sound.Volume, b.data.Sound.Muted = level, false
	b.pending = volumeAction{set: true, level: level}
	d.syncSound()
	d.repaintStatusPop()
}

// 后台刷新可能已经更新数据，但新的位图还没画出来。只提交与按下时状态匹配的操作。
func (d *desktop) activatePopTarget(hit target) {
	if hit.action == "selectOutput" {
		d.chooseOutput(hit.id)
		return
	}
	for k, label := range radioLabels {
		if hit.action == label.action+"Toggle" {
			if hit.id == d.top.data.Radios[k].State.key() {
				d.toggleRadio(radioKind(k))
			}
			return
		}
	}
	d.popAction(hit.action)
}

func (d *desktop) chooseOutput(id string) {
	b := &d.top
	if b.popKind != "outputs" || b.outputs.changing != "" || !b.outputs.has(id) || d.closing() {
		return
	}
	b.outputs.changing, b.outputs.message = id, ""
	b.pending = volumeAction{output: id}
	d.syncSound()
	d.repaintStatusPop()
}

func (d *desktop) popAction(action string) {
	b := &d.top
	for k, label := range radioLabels {
		if action == label.action+"Settings" {
			d.closeStatusPop()
			// 用户在设置中调整权限后，下次主动操作重新检查。
			b.radio.access = 0
			b.radio.next = time.Time{}
			b.data.Radios[k].Message = ""
			d.openSettings(label.settings)
			return
		}
	}
	switch action {
	case "outputs", "controls":
		b.popKind, b.popHover = action, ""
		b.outputs = outputPanel{changing: b.outputs.changing}
		d.layoutStatusPop()
		d.updateBar(true)
	case "outputPrev", "outputNext":
		o := &b.outputs
		if action == "outputPrev" {
			o.page = max(0, o.page-1)
		} else {
			o.page = min(o.pages()-1, o.page+1)
		}
		b.popHover, b.pressed = "", target{}
		d.repaintStatusPop()
	case "mute":
		b.pending.toggle = !b.pending.toggle
		d.syncSound()
	case "prev", "next", "today":
		switch action {
		case "prev":
			b.month = b.month.AddDate(0, -1, 0)
		case "next":
			b.month = b.month.AddDate(0, 1, 0)
		default:
			now := time.Now()
			b.month = time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, now.Location())
		}
		d.repaintStatusPop()
	case "wifi":
		d.closeStatusPop()
		d.openSettings("ms-availablenetworks:")
	case "language":
		d.closeStatusPop()
		d.statusMenu("language")
	case "battery":
		d.clickStatus("battery")
	case "bluetooth":
		d.clickStatus("bluetooth")
	case "powerSettings":
		d.closeStatusPop()
		d.openSettings("ms-settings:powersleep")
	case "soundSettings":
		d.closeStatusPop()
		d.openSettings("ms-settings:sound")
	case "networkSettings":
		d.closeStatusPop()
		d.openSettings("ms-settings:network-status")
	}
}

func (d *desktop) openSettings(uri string) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if int32(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) >= 0 {
			defer win.CoUninitialize()
		}
		_, err := (application{path: uri}).execute()
		if err != nil && uri == "ms-availablenetworks:" {
			_, err = (application{path: "ms-settings:network-wifi"}).execute()
		}
		if err != nil {
			d.post(func() { d.notify("无法打开 Windows 设置") })
		}
	}()
}

type barMenuItem struct {
	title   string
	checked bool
	run     func()
}

func (d *desktop) statusMenu(kind string) {
	b := &d.top
	var items []barMenuItem
	add := func(title string, checked bool, run func()) { items = append(items, barMenuItem{title, checked, run}) }
	switch kind {
	case "language":
		owner := b.owner
		pid := windowPID(owner)
		focus := keyboardFocus(owner)
		current := keyboardFor(owner)
		var layouts [128]windows.Handle
		n, _, _ := listKeyboards.Call(uintptr(len(layouts)), uintptr(unsafe.Pointer(&layouts[0])))
		for i, layout := range layouts[:min(n, uintptr(len(layouts)))] {
			_, name := keyboardName(layout)
			add(fmt.Sprintf("%d  %s", i+1, menuText(name)), layout == current, func() {
				if pid == 0 || windowPID(owner) != pid || !win.IsWindowVisible(owner) {
					d.notify("请先选中要输入的窗口")
					return
				}
				win.SetForegroundWindow(owner)
				dest := focus
				if windowPID(dest) != pid || !win.IsWindowVisible(dest) {
					dest = owner
				}
				if win.PostMessage(dest, win.WM_INPUTLANGCHANGEREQUEST, 0, uintptr(layout)) == 0 {
					d.notify("请按 Win + 空格切换输入语言")
				}
			})
		}
		add("语言和键盘设置", false, func() { d.openSettings("ms-settings:regionlanguage") })
	case "display":
		add("纯黑顶栏", !d.prefs.TopGlass, func() {
			d.click(target{action: "topStyle", id: "black"})
		})
		add("半透明磨砂顶栏", d.prefs.TopGlass, func() {
			d.click(target{action: "topStyle", id: "glass"})
		})
		if b.data.Power.Present {
			add("显示电池电量", !d.prefs.HideBattery, func() { d.prefs.HideBattery = !d.prefs.HideBattery; d.save(); d.repaintBar() })
		}
		if d.focusHotkey {
			add(focusMenuLabel, false, d.toggleFocus)
		}
		add("偏好设置", false, func() { d.show(true) })
		if d.prefs.AutoHideTaskbar {
			add("恢复原任务栏设置", false, func() { d.changeTaskbar(false) })
		}
		add("关闭顶部状态栏", false, func() { d.click(target{action: "topMode", id: "off"}) })
		add("退出微光", false, d.quit)
	case "windows", "active":
		owner := b.owner
		root := win.GetAncestor(owner, win.GA_ROOTOWNER)
		current := d.activeGroup(owner)
		for _, id := range slices.Concat([]string{"files"}, d.pins, d.activity.running) {
			if kind == "active" && id != current {
				continue
			}
			app := d.apps[id].Name
			for _, choice := range windowChoices(app, d.menuWindows(id), uintptr(root)) {
				name := choice.name
				if kind == "windows" && name != menuText(app) {
					name = menuText(app) + "  ·  " + name
				}
				add(name, choice.checked, func() { d.switchWindow(choice.window) })
			}
		}
		add("应用程序", false, func() { d.show(false) })
		add("偏好设置", false, func() { d.show(true) })
	}
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return
	}
	defer win.DestroyMenu(menu)
	for i, item := range items {
		flags := uintptr(win.MF_STRING)
		if item.checked {
			flags |= win.MF_CHECKED
		}
		appendMenu.Call(uintptr(menu), flags, uintptr(i+1), uintptr(unsafe.Pointer(wide(item.title))))
	}
	var pt win.POINT
	win.GetCursorPos(&pt)
	d.menuOpen = true
	win.SetForegroundWindow(b.hwnd)
	choice := win.TrackPopupMenu(menu, win.TPM_RETURNCMD|win.TPM_RIGHTBUTTON|win.TPM_NONOTIFY, pt.X, b.bounds.Bottom, 0, b.hwnd, nil)
	win.PostMessage(b.hwnd, win.WM_NULL, 0, 0)
	d.menuOpen = false
	if win.GetForegroundWindow() == b.hwnd && b.owner != 0 && win.IsWindowVisible(b.owner) {
		win.SetForegroundWindow(b.owner)
	}
	if choice > 0 && int(choice) <= len(items) {
		items[choice-1].run()
	}
	d.signalWindows()
	d.scheduleHide()
}
