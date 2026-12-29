// 通过 Windows Shell 调整系统任务栏的自动隐藏选项，并验证实际生效状态。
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

// 自动隐藏时检查底部边缘的实际窗口。任务栏弹出后，Dock 暂时让出点击区域。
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

// 不在窗口线程上等待 Explorer。与退出清理串行，防止程序退出后再次隐藏任务栏。
func (d *desktop) changeTaskbar(enable bool) {
	if d.changingBar {
		return
	}
	d.changingBar = true
	go func() {
		d.barMu.Lock()
		defer d.barMu.Unlock()
		if d.closing() {
			return
		}
		err := d.taskbar.apply(enable)
		if err != nil && enable {
			_ = d.taskbar.apply(false)
		}
		d.post(func() {
			d.changingBar = false
			if err != nil {
				d.notify("未能更改系统任务栏，请检查 Windows 设置")
			} else if d.prefs.AutoHideTaskbar != enable {
				d.prefs.AutoHideTaskbar = enable
				d.save()
			}
			d.place()
			win.SetTimer(d.hwnd, relayoutTimer, 450, 0)
		})
	}()
}
