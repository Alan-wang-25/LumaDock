// 让系统释放任务栏工作区，并协调持续隐藏、恢复快捷键和退出清理。
package main

import (
	"errors"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	appBarMessage = shell.NewProc("SHAppBarMessage")
	windowAtPoint = user32.NewProc("WindowFromPoint")
)

type appBarData struct {
	Size           uint32
	Window         win.HWND
	Callback, Edge uint32
	Rect           win.RECT
	Param          uintptr
}

func appBarCall(msg, param uintptr) (uintptr, error) {
	data := appBarData{Window: win.FindWindow(wide("Shell_TrayWnd"), nil), Param: param}
	if data.Window == 0 {
		return 0, errors.New("未找到 Windows 任务栏")
	}
	data.Size = uint32(unsafe.Sizeof(data))
	state, _, _ := appBarMessage.Call(msg, uintptr(unsafe.Pointer(&data)))
	return state, nil
}

func readTaskbar() (uintptr, error) {
	return appBarCall(0x04, 0) // ABM_GETSTATE，0 表示未启用自动隐藏
}

func writeTaskbar(state uintptr) error {
	// ABM_SETSTATE 的返回值不代表系统接受了选项，需回读确认。
	if _, err := appBarCall(0x0a, state); err != nil {
		return err
	}
	for _, delay := range []time.Duration{0, 30 * time.Millisecond, 80 * time.Millisecond} {
		if delay > 0 {
			time.Sleep(delay)
		}
		actual, err := readTaskbar()
		if err != nil {
			return err
		}
		if actual&autoHideFlag == state&autoHideFlag {
			return nil
		}
	}
	return errors.New("系统未应用任务栏设置")
}

// 仅在微光没有接管任务栏时，为 Windows 自己弹出的任务栏让位。
// 两个 32 位坐标在 Windows x64 和 ARM64 上作为一个 64 位 POINT 按值传递。
func taskbarRaised(screen win.RECT) bool {
	point := uint64(uint32(screen.Left+8)) | uint64(uint32(screen.Bottom-10))<<32
	hwnd, _, _ := windowAtPoint.Call(uintptr(point))
	if hwnd == 0 {
		return false
	}
	root := win.GetAncestor(win.HWND(hwnd), win.GA_ROOT)
	var class [32]uint16
	win.GetClassName(root, &class[0], len(class))
	return windows.UTF16ToString(class[:]) == "Shell_TrayWnd"
}

const restoreBarKey = 3

// 不在窗口线程上等待 Explorer。与退出清理串行，防止程序退出后再次隐藏任务栏。
func (d *desktop) changeTaskbar(enable bool) {
	if d.changingBar || d.closing() {
		return
	}
	win.KillTimer(d.hwnd, barRetryTimer)
	d.changingBar = true
	go func() {
		d.barMu.Lock()
		if d.closing() {
			d.barMu.Unlock()
			return
		}
		var err error
		if enable {
			err = d.taskbar.enable()
			if err != nil {
				_ = d.taskbar.restore()
			}
		} else {
			err = d.taskbar.restore()
		}
		d.barMu.Unlock()
		d.post(func() {
			d.changingBar = false
			d.top.taskbarHidden = enable && err == nil
			// 系统任务栏恢复或隐藏时，屏幕分辨率没变，底栏可用的位置会改变。
			d.positionBar(true)
			// 登录或重启 Explorer 时，任务栏窗口可能还未创建。仅重试用户曾开启的隐藏选项。
			if err != nil && enable && d.prefs.AutoHideTaskbar && d.barRetries < 3 {
				d.barRetries++
				win.SetTimer(d.hwnd, barRetryTimer, uint32(1000*d.barRetries), 0)
				return
			}
			d.barRetries = 0
			if err != nil {
				d.notify("系统任务栏未响应，请稍后重试")
			}
			if (err == nil || !enable) && d.prefs.AutoHideTaskbar != enable {
				d.prefs.AutoHideTaskbar = enable
				d.save()
			}
			if enable && err == nil && !d.restoreHotkey {
				ok, _, _ := registerHotKey.Call(uintptr(d.hwnd), restoreBarKey, 0x4007, 'T')
				d.restoreHotkey = ok != 0
			} else if !enable && d.restoreHotkey {
				unregisterHotKey.Call(uintptr(d.hwnd), restoreBarKey)
				d.restoreHotkey = false
			}
			d.place()
			win.SetTimer(d.hwnd, relayoutTimer, 450, 0)
		})
	}()
}
