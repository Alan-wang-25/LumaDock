// 通过 Windows AppBar 为主屏顶栏与 Dock 预留空间，处理 Shell 重启、异步重排和释放。
package main

import (
	"math"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	abmNew              = 0
	abmRemove           = 1
	abmQueryPos         = 2
	abmSetPos           = 3
	abmWindowPosChanged = 9
	abeTop              = 1
	abeBottom           = 3
	abnPosChanged       = 1
	abnFullscreenApp    = 2
)

type barRequest struct {
	monitor  win.RECT
	height   int32
	explorer int
}

type reservedBar struct {
	hwnd     win.HWND
	requests chan barRequest
	moved    chan win.RECT
	stopped  chan struct{}
	request  barRequest
	bounds   win.RECT
	failed   bool
	retries  int
}

type statusBar struct {
	reservedBar
	popup                              win.HWND
	backdrop                           backdrop
	taskbarHidden, visible, blur       bool
	canvas, pop                        canvas
	bitmap, popBitmap                  bitmap
	data                               barState
	radio                              radioController
	outputs                            outputPanel
	hover, popHover, popKind, anchor   string
	month                              time.Time
	owner                              win.HWND
	layout                             windows.Handle
	pressed                            target
	dragging, readingNet, readingSound bool
	pending                            volumeAction
	nextNet, nextSound                 time.Time
}

func (d *desktop) barNotification(b *reservedBar, event uintptr) {
	switch event {
	case abnPosChanged:
		if b.request.height != 0 && !d.closing() {
			win.SetTimer(d.hwnd, barPositionTimer, 100, 0)
		}
	case abnFullscreenApp:
		// 通知也可能来自副屏，只根据实际前台窗口决定显隐。
		win.PostMessage(d.hwnd, wmCheckScreen, 0, 0)
	}
}

func (d *desktop) spaceProc(h win.HWND, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case wmAppBar:
		d.barNotification(&d.bottom, w)
		return 0
	case win.WM_NCHITTEST:
		return ^uintptr(0) // HTTRANSPARENT
	case win.WM_CLOSE:
		return 0
	}
	return win.DefWindowProc(h, msg, w, l)
}

func (d *desktop) startBar() {
	d.top.data.Sound.Volume = -1
	for k := range d.top.data.Radios {
		d.top.data.Radios[k].State = radioChecking
	}
	d.top.data.Language = "—"
	for _, b := range []*reservedBar{&d.top.reservedBar, &d.bottom} {
		b.requests = make(chan barRequest, 1)
		b.moved = make(chan win.RECT, 1)
		b.stopped = make(chan struct{})
		edge := uint32(abeTop)
		if b == &d.bottom {
			edge = abeBottom
		}
		go d.barWorker(b, edge)
	}
}

// 每条栏独立串行调用 Shell，Explorer 繁忙时窗口线程仍可响应退出和快捷键。
func (d *desktop) barWorker(b *reservedBar, edge uint32) {
	defer close(b.stopped)
	a := appBarData{Window: b.hwnd, Callback: wmAppBar, Edge: edge}
	a.Size = uint32(unsafe.Sizeof(a))
	call := func(message uintptr) bool {
		ok, _, _ := appBarMessage.Call(message, uintptr(unsafe.Pointer(&a)))
		return ok != 0
	}
	var registered bool
	var rect, announced win.RECT
	var explorer int
	remove := func() {
		if registered {
			call(abmRemove)
		}
		registered = false
		rect = win.RECT{}
		announced = win.RECT{}
	}
	defer remove()
	for {
		select {
		case <-d.stopping:
			return
		case moved := <-b.moved:
			// 仅在窗口线程完成实际移动后通知 Shell，避免重复触发布局回调。
			if registered && moved == rect && moved != announced {
				announced = moved
				call(abmWindowPosChanged)
			}
		case req := <-b.requests:
			if d.closing() {
				return
			}
			if explorer != req.explorer {
				// 部分显示设置变化也会广播 TaskbarCreated，先清理可能仍有效的注册。
				remove()
				explorer = req.explorer
			}
			if req.height == 0 {
				remove()
				d.post(func() {
					if b.request == req {
						d.place()
					}
				})
				continue
			}
			if !registered {
				registered = call(abmNew)
			}
			// 以显示器原始边界查询，避免在已经缩小的工作区上反复扣减自身高度。
			a.Rect = req.monitor
			fit := func() {
				if edge == abeBottom {
					a.Rect.Top = a.Rect.Bottom - req.height
				} else {
					a.Rect.Bottom = a.Rect.Top + req.height
				}
			}
			fit()
			ok := registered && call(abmQueryPos)
			fit()
			if ok && a.Rect != rect {
				ok = call(abmSetPos)
				if ok {
					rect = a.Rect
				}
			}
			if !ok || rect.Right <= rect.Left || rect.Bottom-rect.Top != req.height || !rectOf(rect).In(rectOf(req.monitor)) {
				remove()
			}
			result := rect
			d.post(func() { d.applyBarBounds(b, req, result) })
		}
	}
}

func (d *desktop) clearReservation(b *reservedBar) {
	b.bounds = win.RECT{}
	if b == &d.bottom {
		if b.hwnd != 0 {
			win.ShowWindow(b.hwnd, win.SW_HIDE)
		}
		return
	}
	d.top.hide()
	win.KillTimer(d.hwnd, barUpdateTimer)
}

func (d *desktop) applyBarBounds(b *reservedBar, req barRequest, result win.RECT) {
	if req != b.request || d.closing() {
		return
	}
	if result == (win.RECT{}) {
		d.clearReservation(b)
		if b.retries < 3 {
			b.retries++
			win.SetTimer(d.hwnd, barPositionTimer, uint32(900*b.retries), 0)
		} else {
			d.barFailure(b)
		}
		return
	}
	b.retries = 0
	if result == b.bounds {
		return
	}
	if b == &d.bottom {
		// Dock 分层位图含一大片供动画使用的透明区，独立的透明窗口只占静止底板的高度。
		r := result
		if !win.SetWindowPos(b.hwnd, win.HWND_BOTTOM, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top,
			win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW) {
			d.barFailure(b)
			return
		}
		b.bounds = r
		b.reportMove()
	} else {
		d.top.hide()
		b.bounds = result
		d.top.refreshBlur(d.prefs.TopGlass)
		win.SetTimer(d.hwnd, barUpdateTimer, 750, 0)
	}
	win.SetTimer(d.hwnd, relayoutTimer, 250, 0)
	d.place()
}

func (b *reservedBar) reportMove() {
	select {
	case <-b.moved:
	default:
	}
	b.moved <- b.bounds
}

// 绘制或注册失败时释放预留空间，保留偏好供重新启用或下次启动时重试。
func (d *desktop) barFailure(b *reservedBar) {
	b.failed = true
	d.positionBar(false)
	if b == &d.bottom {
		d.notify("未能为 Dock 预留空间，可移到工作区底边唤出")
	} else {
		d.notify("顶栏暂时不可用，请在偏好设置中重新开启")
	}
}

func (d *desktop) positionBar(force bool) {
	if d.top.requests == nil || d.closing() {
		return
	}
	var top, bottom int32
	if !d.focusMode && d.dpi > 0 {
		if d.prefs.showTopBar(d.top.taskbarHidden) && d.top.popup != 0 {
			top = int32(math.Round(barHeight * d.dpi))
		}
		bottom = d.prefs.dockReservation(d.dpi)
	}
	d.requestBar(&d.top.reservedBar, top, force)
	d.requestBar(&d.bottom, bottom, force)
}

// 使用容量为一的队列合并快速切换、分辨率变化和系统布局通知。
func (d *desktop) requestBar(b *reservedBar, height int32, force bool) {
	req := barRequest{explorer: d.explorer}
	if height > 0 && !b.failed && b.hwnd != 0 {
		req.height, req.monitor = height, d.monitor
	}
	if req == b.request && (!force || req.height == 0) {
		return
	}
	if req != b.request {
		b.retries = 0
		// 连续调整图标大小时，沿用同一显示器的底边直到新区域就绪，避免底栏上下跳动。
		keepBottom := b == &d.bottom && req.height > 0 && req.monitor == b.request.monitor && req.explorer == b.request.explorer
		b.request = req
		if !keepBottom {
			d.clearReservation(b)
		}
		if req.height == 0 && b == &d.top.reservedBar {
			d.top.canvas = canvas{}
			d.top.bitmap.free()
		}
	}
	select {
	case <-b.requests:
	default:
	}
	b.requests <- req
}

func (b *statusBar) refreshBlur(enable bool) {
	b.blur = enable && b.backdrop.enable()
	if !b.blur && b.backdrop.shown {
		win.ShowWindow(b.backdrop.hwnd, win.SW_HIDE)
		b.backdrop.shown = false
	}
}

func (b *statusBar) hide() {
	b.dismiss()
	if b.visible {
		win.ShowWindow(b.hwnd, win.SW_HIDE)
	}
	if b.backdrop.shown {
		win.ShowWindow(b.backdrop.hwnd, win.SW_HIDE)
		b.backdrop.shown = false
	}
	b.visible = false
	b.hover = ""
}

func (b *statusBar) destroy() {
	b.hide()
	b.radio.endPermission()
	b.bitmap.free()
	for _, h := range []win.HWND{b.popup, b.backdrop.hwnd, b.hwnd} {
		if h != 0 {
			win.DestroyWindow(h)
		}
	}
}

func (d *desktop) showBar(full bool) {
	b := &d.top
	if full || b.bounds == (win.RECT{}) || d.closing() {
		if b.visible {
			b.hide()
		}
		return
	}
	if b.visible && win.IsWindowVisible(b.hwnd) && !win.IsIconic(b.hwnd) {
		return
	}
	b.visible = true
	d.updateBar(true)
	if !b.visible {
		return
	}
	if win.IsIconic(b.hwnd) {
		win.ShowWindow(b.hwnd, win.SW_SHOWNOACTIVATE)
	}
	if !win.SetWindowPos(b.hwnd, win.HWND_TOPMOST, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW) {
		d.barFailure(&b.reservedBar)
		return
	}
	b.reportMove()
	d.placeBarBlur()
}

func (d *desktop) placeBarBlur() {
	b := &d.top
	if !b.visible || !b.blur {
		return
	}
	r := b.bounds
	b.backdrop.shown = win.SetWindowPos(b.backdrop.hwnd, b.hwnd, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)
}

func (d *desktop) repaintBar() {
	b := &d.top
	if !b.visible {
		return
	}
	selected := b.hover
	if selected == "" {
		selected = b.anchor
	}
	b.canvas.drawStatus(int(b.bounds.Right-b.bounds.Left), d.dpi, b.data, d.icons["launcher"], selected, d.prefs.TopGlass, d.prefs.HideBattery)
	if !b.bitmap.paint(&b.canvas, true) || !b.bitmap.present(b.hwnd, b.bounds.Left, b.bounds.Top) {
		d.barFailure(&b.reservedBar)
	}
}

// 和 Dock 共用窗口分组，确保窗口菜单与顶栏标题指向同一应用。
func (d *desktop) activeGroup(h win.HWND) string {
	root := win.GetAncestor(h, win.GA_ROOTOWNER)
	for id, group := range d.activity.groups {
		for _, w := range group {
			if w.handle == uintptr(h) || w.handle == uintptr(root) {
				return id
			}
		}
	}
	return ""
}

func (d *desktop) activeName(h win.HWND) string {
	if h == 0 || shellSurface(windowClassName(h)) {
		return "桌面"
	}
	if h == d.popup || h == d.hwnd {
		return "微光"
	}
	if app, ok := d.apps[d.activeGroup(h)]; ok {
		return app.Name
	}
	return "桌面"
}

// 字符串和状态没有变化时不重画。只有打开控制中心时才需要高频刷新音量。
func (d *desktop) updateBar(force bool) {
	b := &d.top
	if !b.visible || d.closing() {
		return
	}
	now := time.Now()
	old := b.data
	fg := win.GetForegroundWindow()
	if fg != 0 && fg != b.hwnd && fg != b.popup && !d.menuOpen {
		b.owner = fg
		b.data.App = d.activeName(fg)
		layout := keyboardFor(fg)
		if b.layout != layout || force {
			b.layout = layout
			b.data.Language, b.data.InputName = keyboardName(layout)
		}
	}
	b.data.Day = dayLabel(now)
	b.data.Clock = now.Format("15:04")
	b.data.Power = systemPower()
	if force || old != b.data {
		d.repaintBar()
		if b.popKind != "" {
			if b.popKind == "battery" && !b.hasBattery(d.prefs) {
				b.dismiss()
			} else if old.Power.Present != b.data.Power.Present {
				d.layoutStatusPop()
			} else {
				d.repaintStatusPop()
			}
		}
	}
	if !b.readingNet && (force || !now.Before(b.nextNet)) {
		b.readingNet = true
		b.nextNet = now.Add(4 * time.Second)
		details := b.popKind == "controls"
		go func() {
			n := systemNetwork(details)
			d.post(func() {
				b.readingNet = false
				if !b.visible {
					return
				}
				if n != b.data.Network {
					b.data.Network = n
					d.repaintBar()
					d.repaintStatusPop()
				}
				if !details && b.popKind == "controls" {
					b.nextNet = time.Time{}
				}
			})
		}()
	}
	if force || b.popKind == "controls" || !now.Before(b.nextSound) {
		b.nextSound = now.Add(2 * time.Second)
		d.syncSound()
	}
	d.refreshRadios(now, force)
}

func (b *statusBar) hasBattery(p preferences) bool { return b.data.Power.Present && !p.HideBattery }

// 同一时间最多发出一个请求。拖动滑块时保留最新目标值，旧结果不能把滑块拉回。
func (d *desktop) syncSound() {
	b := &d.top
	if b.readingSound || d.closing() {
		return
	}
	change := b.pending
	b.pending = volumeAction{}
	b.readingSound = true
	details, list := b.popKind == "controls", b.popKind == "outputs"
	go func() {
		result := systemSound(change, details, list)
		d.post(func() {
			b.readingSound = false
			o := &b.outputs
			changed := change.output != ""
			if changed {
				o.changing = ""
				o.message = result.message
				if result.message != "" && b.popKind != "outputs" {
					d.notify(result.message)
				}
			}
			if b.pending != (volumeAction{}) {
				d.syncSound()
				return
			}
			if !b.visible || b.dragging {
				return
			}
			// 展开面板时若上次后台轮询还在进行，补读设备详情。
			if b.popKind == "outputs" && !list || b.popKind == "controls" && !details && !list {
				d.syncSound()
				return
			}
			if list && b.popKind == "outputs" {
				oldHeight := o.height()
				if o.update(result.devices, result.sound.OutputID, result.listed) {
					changed = true
				}
				if oldHeight != o.height() {
					d.layoutStatusPop()
				}
			}
			if b.data.Sound != result.sound || change.set || changed {
				b.data.Sound = result.sound
				d.repaintBar()
				d.repaintStatusPop()
			}
		})
	}()
}
