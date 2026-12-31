// 微光的原生 Windows 入口，管理单实例、桌面窗口、工作区预留和快捷键。
package main

import (
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	title            = "微光 LumaDock"
	windowClass      = "LumaDock.Desktop.1"
	wmTray           = win.WM_APP + 1
	wmRun            = win.WM_APP + 2
	wmOpen           = win.WM_APP + 3
	wmPlace          = win.WM_APP + 4
	wmStop           = win.WM_APP + 5
	wmHoverFrame     = win.WM_APP + 6
	wmShowPanel      = win.WM_APP + 7
	wmAppBar         = win.WM_APP + 8
	wmCheckScreen    = win.WM_APP + 9
	focusKey         = 4
	openBusy         = 2 // 旧版收到 wmOpen 返回 0，保留为成功
	visibilityTimer  = 1
	relayoutTimer    = 2
	hideTimer        = 3
	iconTimer        = 5
	releaseTimer     = 6
	noticeTimer      = 7
	barRetryTimer    = 8
	dockLeaveTimer   = 9
	barPositionTimer = 10
	barUpdateTimer   = 11
	radioTimer       = 12
)

type desktop struct {
	interfaceState
	glass                                      backdrop
	top                                        statusBar
	bottom                                     reservedBar
	explorer                                   int
	focusMode, focusHotkey                     bool
	frames                                     hoverClock
	hwnd, popup, edit                          win.HWND
	dockBitmap, panelBitmap                    bitmap
	editFont                                   win.HFONT
	editBrush                                  win.HBRUSH
	monitor, work                              win.RECT
	dpi, panelScale                            float64
	tray                                       win.NOTIFYICONDATA
	taskbarRestart                             uint32
	barRetries                                 int
	lastForeground                             win.HWND
	activation                                 uint64
	savePath                                   string
	taskbar                                    taskbarControl
	barMu, trayMu                              sync.Mutex
	atBottom, menuOpen, changingBar, composing bool
	pressPoint                                 image.Point
	queue                                      chan func()
	iconJobs                                   chan []application
	snapshot                                   []appWindow
	windowChanges                              chan struct{}
	quitOnce                                   sync.Once
	stopping, stopped                          chan struct{}
}

func fail(message string) {
	win.MessageBox(0, wide(message), wide(title), win.MB_ICONERROR)
	os.Exit(1)
}

func main() {
	runtime.LockOSThread()
	if len(os.Args) == 2 && os.Args[1] == "--quit" {
		stopResident()
		return
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		fail("无法读取用户数据目录。")
	}
	dir = filepath.Join(dir, "LumaDock")
	if len(os.Args) == 2 && os.Args[1] == "--taskbar-recovery" {
		recoverTaskbar(dir)
		return
	}
	if os.MkdirAll(dir, 0700) != nil {
		fail("无法创建微光的用户目录。")
	}
	mutex := startResident(dir)
	if mutex == 0 {
		return
	}
	defer windows.CloseHandle(mutex)
	d := &desktop{
		savePath: filepath.Join(dir, "settings.json"),
		taskbar:  newTaskbarControl(dir),
		queue:    make(chan func(), 16), iconJobs: make(chan []application, 1),
		stopping: make(chan struct{}), stopped: make(chan struct{}),
		windowChanges: make(chan struct{}, 1),
	}
	d.prefs = readPrefs(d.savePath)
	d.icons = builtinIcons()
	d.taskbarRestart = win.RegisterWindowMessage(wide("TaskbarCreated"))
	d.createWindows()
	d.startBar()
	d.refreshGlass()
	d.listenQuit()
	d.addTray()
	ok, _, _ := registerHotKey.Call(uintptr(d.hwnd), 1, 0x4003, win.VK_SPACE)
	d.hotkey = ok != 0
	if d.hotkey {
		defer unregisterHotKey.Call(uintptr(d.hwnd), 1)
	}
	ok, _, _ = registerHotKey.Call(uintptr(d.hwnd), focusKey, 0x4007, 'F')
	d.focusHotkey = ok != 0
	if d.focusHotkey {
		defer unregisterHotKey.Call(uintptr(d.hwnd), focusKey)
	}
	win.SetTimer(d.hwnd, visibilityTimer, 150, 0)
	d.install(builtins(), false)
	d.place()
	d.scheduleHide()
	d.changeTaskbar(d.prefs.AutoHideTaskbar)
	go d.imageWorker()
	unsubscribe := d.listenWindows()
	defer unsubscribe()
	go d.watchWindows()
	d.scan()
	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		if msg.HWnd == d.edit {
			switch msg.Message {
			case 0x10d:
				d.composing = true // WM_IME_STARTCOMPOSITION
			case 0x10e:
				d.composing = false // WM_IME_ENDCOMPOSITION
			}
		}
		if msg.HWnd == d.edit && msg.Message == win.WM_KEYDOWN && !d.composing && d.key(msg.WParam) {
			continue
		}
		if msg.HWnd == d.edit && msg.Message == win.WM_MOUSEWHEEL {
			d.wheel(msg.WParam)
			continue
		}
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
	d.quit()
	<-d.stopped
	runtime.KeepAlive(d)
}

func (d *desktop) createWindows() {
	instance := win.GetModuleHandle(nil)
	exe, _ := os.Executable()
	icon := win.ExtractIcon(instance, wide(exe), 0)
	if icon <= 1 {
		icon = win.LoadIcon(0, win.MAKEINTRESOURCE(win.IDI_APPLICATION))
	}
	create := func(name string, proc uintptr, extra, style uint32) win.HWND {
		wc := win.WNDCLASSEX{HInstance: instance, LpszClassName: wide(name), LpfnWndProc: proc,
			HCursor: win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)), HIcon: icon, HIconSm: icon}
		wc.CbSize = uint32(unsafe.Sizeof(wc))
		if win.RegisterClassEx(&wc) == 0 {
			fail("无法注册窗口。")
		}
		h := win.CreateWindowEx(win.WS_EX_TOOLWINDOW|win.WS_EX_TOPMOST|extra, wc.LpszClassName, wide(title), win.WS_POPUP|style, 0, 0, 1, 1, 0, 0, instance, nil)
		if h == 0 && (name == windowClass || name == "LumaDock.Launcher.1") {
			fail("无法创建桌面窗口。")
		}
		return h
	}
	const noRedirectionBitmap = 0x00200000
	d.glass.hwnd = create("LumaDock.Glass.1", syscall.NewCallback(win.DefWindowProc), noRedirectionBitmap|win.WS_EX_NOACTIVATE|win.WS_EX_TRANSPARENT, 0)
	d.hwnd = create(windowClass, syscall.NewCallback(d.dockProc), win.WS_EX_LAYERED|win.WS_EX_NOACTIVATE, 0)
	d.popup = create("LumaDock.Launcher.1", syscall.NewCallback(d.panelProc), 0, win.WS_CLIPCHILDREN)
	d.top.hwnd = create("LumaDock.Status.1", syscall.NewCallback(d.barProc), win.WS_EX_LAYERED|win.WS_EX_NOACTIVATE, 0)
	d.top.popup = create("LumaDock.Controls.1", syscall.NewCallback(d.statusPopProc), 0, 0)
	d.top.backdrop.hwnd = create("LumaDock.StatusGlass.1", syscall.NewCallback(win.DefWindowProc), noRedirectionBitmap|win.WS_EX_NOACTIVATE|win.WS_EX_TRANSPARENT, 0)
	d.bottom.hwnd = create("LumaDock.DockSpace.1", syscall.NewCallback(d.spaceProc), win.WS_EX_NOACTIVATE|win.WS_EX_TRANSPARENT|win.WS_EX_LAYERED, 0)
	if h := d.bottom.hwnd; h != 0 {
		// LWA_ALPHA，整个占位窗口完全透明，鼠标穿透到底层桌面。
		if ok, _, _ := user32.NewProc("SetLayeredWindowAttributes").Call(uintptr(h), 0, 0, 2); ok == 0 {
			win.DestroyWindow(h)
			d.bottom.hwnd = 0
		}
	}
	d.edit = win.CreateWindowEx(0, wide("EDIT"), nil, win.WS_CHILD|win.ES_AUTOHSCROLL, 0, 0, 1, 1, d.popup, 1, instance, nil)
	if d.edit == 0 {
		fail("无法创建搜索框。")
	}
	win.SendMessage(d.edit, win.EM_SETLIMITTEXT, 128, 0)
	win.SendMessage(d.edit, win.EM_SETCUEBANNER, 1, uintptr(unsafe.Pointer(wide("应用程序"))))
	d.initTray(icon)
}

func (d *desktop) closing() bool {
	select {
	case <-d.stopping:
		return true
	default:
		return false
	}
}

func (d *desktop) post(fn func()) {
	select {
	case <-d.stopping:
		return
	case d.queue <- fn:
		win.PostMessage(d.hwnd, wmRun, 0, 0)
	}
}
