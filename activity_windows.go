// 在后台枚举当前桌面的应用窗口，在窗口线程应用状态变化并按句柄还原窗口。
package main

import (
	"cmp"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	windowText      = user32.NewProc("GetWindowTextW")
	windowAttribute = dwm.NewProc("DwmGetWindowAttribute")
	findChild       = user32.NewProc("FindWindowExW")
	showAsync       = user32.NewProc("ShowWindowAsync")
	appModel        = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetApplicationUserModelId")
	enumCallback    = syscall.NewCallback(collectWindow)
	ownPID          = windows.GetCurrentProcessId()
)

func windowClassName(hwnd win.HWND) string {
	var buf [256]uint16
	n, _ := win.GetClassName(hwnd, &buf[0], len(buf))
	return windows.UTF16ToString(buf[:n])
}

func windowPID(hwnd win.HWND) uint32 {
	var pid uint32
	win.GetWindowThreadProcessId(hwnd, &pid)
	return pid
}

func liveWindow(w appWindow) bool {
	h := win.HWND(w.handle)
	return w.pid != 0 && w.pid != ownPID && windowPID(h) == w.pid && win.IsWindowVisible(h) && windowClassName(h) == w.class
}

func currentWindowState(w appWindow) (live, minimized bool) {
	if !liveWindow(w) {
		return false, false
	}
	return true, win.IsIconic(win.HWND(w.handle))
}

// 打开菜单时再读取当前标题，浏览器切换标签页无需触发底栏刷新。
func (d *desktop) menuWindows(id string) []appWindow {
	group := d.windowsForMenu(id)
	list := make([]appWindow, 0, len(group))
	for _, w := range group {
		if !liveWindow(w) {
			continue
		}
		var text [512]uint16
		n, _, _ := windowText.Call(w.handle, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
		if n > 0 {
			w.title = windows.UTF16ToString(text[:n])
		}
		w.minimized = win.IsIconic(win.HWND(w.handle))
		if !w.minimized && d.activity.minGroups[id] != nil {
			continue
		}
		list = append(list, w)
	}
	return list
}

type processInfo struct {
	path, modelID string
	parentPID     uint32
}

func identifyProcess(pid uint32) processInfo {
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return processInfo{}
	}
	defer windows.CloseHandle(proc)
	var info processInfo
	var buf [1024]uint16
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(proc, 0, &buf[0], &size) == nil {
		info.path = windows.UTF16ToString(buf[:size])
	}
	size = uint32(len(buf))
	status, _, _ := appModel.Call(uintptr(proc), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&buf[0])))
	if status == 0 {
		info.modelID = windows.UTF16ToString(buf[:size])
	}
	// 复用已打开的进程句柄，识别二段启动，无需再单独遍历系统进程。
	var basic windows.PROCESS_BASIC_INFORMATION
	if windows.NtQueryInformationProcess(proc, windows.ProcessBasicInformation, unsafe.Pointer(&basic), uint32(unsafe.Sizeof(basic)), nil) == nil {
		info.parentPID = uint32(basic.InheritedFromUniqueProcessId)
	}
	return info
}

type windowScan struct {
	processes map[uint32]processInfo
	items     []appWindow
}

// 只创建一次回调。排除附属工具窗、其他虚拟桌面和微光本身。
func collectWindow(hwnd win.HWND, scan *windowScan) uintptr {
	if !win.IsWindowVisible(hwnd) {
		return 1
	}
	pid := windowPID(hwnd)
	if pid == 0 || pid == ownPID {
		return 1
	}
	class := windowClassName(hwnd)
	if shellSurface(class) {
		return 1
	}
	style := win.GetWindowLong(hwnd, win.GWL_EXSTYLE)
	owner := win.GetWindow(hwnd, win.GW_OWNER)
	minimized := win.IsIconic(hwnd)
	traits := windowTraits{
		explicitApp: style&win.WS_EX_APPWINDOW != 0, tool: style&win.WS_EX_TOOLWINDOW != 0,
		noActivate: style&win.WS_EX_NOACTIVATE != 0, visibleOwner: owner != 0 && win.IsWindowVisible(owner),
		minimized: minimized,
	}
	if !traits.explicitApp && (traits.tool || traits.noActivate || traits.visibleOwner) {
		return 1
	}
	var cloaked uint32
	windowAttribute.Call(uintptr(hwnd), 14, uintptr(unsafe.Pointer(&cloaked)), 4) // DWMWA_CLOAKED
	if cloaked != 0 {
		return 1
	}
	// 跨进程 GetWindowTextW 只读取系统缓存的标题，不等待对方的消息循环。
	var caption [512]uint16
	n, _, _ := windowText.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&caption[0])), uintptr(len(caption)))
	var bounds win.RECT
	win.GetWindowRect(hwnd, &bounds)
	traits.width, traits.height = int(bounds.Right-bounds.Left), int(bounds.Bottom-bounds.Top)
	traits.titled = n > 0
	traits.framed = win.GetWindowLong(hwnd, win.GWL_STYLE)&(win.WS_CAPTION|win.WS_THICKFRAME) != 0
	if !traits.isApplication() {
		return 1
	}

	// Windows 10 的部分商店应用由独立的框架进程托管，激活时仍须使用外层窗口。
	appPID := pid
	if class == "ApplicationFrameWindow" {
		child, _, _ := findChild.Call(uintptr(hwnd), 0, uintptr(unsafe.Pointer(wide("Windows.UI.Core.CoreWindow"))), 0)
		if child != 0 {
			if childPID := windowPID(win.HWND(child)); childPID != 0 {
				appPID = childPID
			}
		}
	}
	info, ok := scan.processes[appPID]
	if !ok {
		info = identifyProcess(appPID)
		scan.processes[appPID] = info
	}
	w := appWindow{handle: uintptr(hwnd), pid: pid, appPID: appPID, parentPID: info.parentPID,
		class: class, path: info.path, modelID: info.modelID, minimized: minimized}
	// 正常窗口切换网页或文档时不要触发 Dock 重排。
	if w.minimized || w.path == "" || class == "ApplicationFrameWindow" && appPID == pid {
		w.title = strings.TrimSpace(windows.UTF16ToString(caption[:n]))
	}
	scan.items = append(scan.items, w)
	return 1
}

// 登录框等附属窗口可能不进 Dock 列表。启动进程已显示前台窗口时，单独结束它的启动提示。
func (d *desktop) confirmLaunchFocus(h win.HWND) {
	if len(d.launches) == 0 || h == 0 || !win.IsWindowVisible(h) {
		return
	}
	if pid := windowPID(h); pid != 0 {
		for _, m := range d.launches {
			if m.pid == pid {
				m.ready = true
			}
		}
	}
}

// 在本进程的消息线程处理焦点与任务栏显示事件，完整的窗口扫描仍由后台执行。
func (d *desktop) listenWindows() func() {
	var hooks []win.HWINEVENTHOOK
	changed := func(_ win.HWINEVENTHOOK, event uint32, h win.HWND, object, child int32, _, _ uint32) uintptr {
		if h != 0 && object == 0 && child == 0 {
			if event == win.EVENT_SYSTEM_FOREGROUND {
				d.lastForeground = h
				d.confirmLaunchFocus(h)
				d.activity.remember(uintptr(h))
				win.PostMessage(d.hwnd, wmCheckScreen, 0, 0)
			}
			if event == win.EVENT_OBJECT_SHOW || event == win.EVENT_SYSTEM_FOREGROUND {
				d.keepTaskbarsHidden(h)
			}
			d.signalWindows()
		}
		return 0
	}
	for _, events := range [][2]uint32{
		{win.EVENT_SYSTEM_FOREGROUND, win.EVENT_SYSTEM_FOREGROUND},
		{win.EVENT_SYSTEM_MINIMIZESTART, win.EVENT_SYSTEM_MINIMIZEEND},
		{win.EVENT_OBJECT_DESTROY, win.EVENT_OBJECT_HIDE},
	} {
		h, err := win.SetWinEventHook(events[0], events[1], 0, changed, 0, 0, win.WINEVENT_OUTOFCONTEXT|win.WINEVENT_SKIPOWNPROCESS)
		if err == nil {
			hooks = append(hooks, h)
		}
	}
	return func() {
		for _, h := range hooks {
			win.UnhookWinEvent(h)
		}
	}
}

func (d *desktop) signalWindows() {
	select {
	case d.windowChanges <- struct{}{}:
	default:
	}
}

func (d *desktop) watchWindows() {
	// 事件触发快速刷新，保留定时检查以处理漏报、桌面切换和权限限制。
	tick := time.NewTicker(750 * time.Millisecond)
	defer tick.Stop()
	done := make(chan struct{}, 1)
	for {
		scan := windowScan{processes: make(map[uint32]processInfo)}
		if windows.EnumWindows(enumCallback, unsafe.Pointer(&scan)) == nil {
			// EnumWindows 默认按前后遮挡顺序枚举，切换焦点时保持应用位置稳定。
			slices.SortFunc(scan.items, func(a, b appWindow) int { return cmp.Compare(a.handle, b.handle) })
			d.post(func() {
				if !d.dragging && !d.menuOpen && d.pressed.action == "" && !slices.Equal(d.snapshot, scan.items) {
					onlyTitles := slices.EqualFunc(d.snapshot, scan.items, sameWindow)
					d.snapshot = scan.items
					d.setWindows(d.snapshot)
					d.activity.remember(uintptr(win.GetForegroundWindow()))
					if !onlyTitles {
						d.repaintDock()
						d.requestIcons()
					} else if d.motion.label != "" {
						d.repaintDock()
					}
				}
				done <- struct{}{}
			})
			select {
			case <-done:
			case <-d.stopping:
				return
			}
		}
		select {
		case <-tick.C:
		case <-d.windowChanges:
			// 合并一批窗口的显示、激活与尺寸变化，避免连续枚举。
			select {
			case <-time.After(65 * time.Millisecond):
			case <-d.stopping:
				return
			}
			select {
			case <-d.windowChanges:
			default:
			}
		case <-d.stopping:
			return
		}
	}
}

func (d *desktop) switchWindow(w appWindow) {
	d.activation++
	if !liveWindow(w) {
		d.notify("该窗口已关闭")
		d.signalWindows()
		return
	}
	d.dismiss()
	hwnd := win.HWND(w.handle)
	previous := win.GetForegroundWindow()
	if win.IsIconic(hwnd) {
		ok, _, _ := showAsync.Call(w.handle, win.SW_RESTORE)
		if ok == 0 && win.IsIconic(hwnd) {
			d.notify("无法还原窗口，请用 Alt + Tab 切换")
			d.signalWindows()
			return
		}
	}
	d.activateWindow(w, previous, d.activation, 0)
	d.signalWindows()
}

// ShowWindowAsync 只表示请求已送出。短暂等待窗口还原，用户切到其他应用时停止尝试。
func (d *desktop) activateWindow(w appWindow, previous win.HWND, request uint64, step int) {
	if request != d.activation || d.panelOpen || d.menuOpen {
		return
	}
	hwnd := win.HWND(w.handle)
	front := win.GetForegroundWindow()
	if step > 0 {
		if !liveWindow(w) {
			d.signalWindows()
			return
		}
		if front != 0 && front != previous && front != hwnd && win.GetAncestor(front, win.GA_ROOTOWNER) != hwnd {
			return
		}
	}
	target := hwnd
	if !win.IsWindowEnabled(hwnd) {
		if dialog := win.GetWindow(hwnd, win.GW_ENABLEDPOPUP); dialog != 0 && win.IsWindowVisible(dialog) {
			target = dialog
		}
	}
	if !win.IsIconic(hwnd) && (front == target || win.SetForegroundWindow(target)) {
		d.activity.remember(w.handle)
		return
	}
	delays := [...]time.Duration{45, 100, 200, 300}
	if step >= len(delays) {
		d.notify("窗口未能切到前台，请用 Alt + Tab 切换")
		return
	}
	time.AfterFunc(delays[step]*time.Millisecond, func() {
		d.post(func() { d.activateWindow(w, previous, request, step+1) })
	})
}
