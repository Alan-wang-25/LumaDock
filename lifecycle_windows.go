// 从用户目录运行，提供不依赖主窗口和资源管理器的退出通道。
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const quitEvent = "Local\\LumaDock.Quit.1"

// 将当前工作目录和进程映像都移出解压目录。已经在运行时直接唤起窗口。
func startResident(dir string) bool {
	source, err := os.Executable()
	if err != nil || os.Chdir(dir) != nil {
		fail("无法切换到微光的用户数据目录。")
	}
	target := filepath.Join(dir, "LumaDock.exe")
	if strings.EqualFold(filepath.Clean(source), target) {
		return true
	}
	if other := win.FindWindow(wide(windowClass), nil); other != 0 {
		win.PostMessage(other, wmOpen, 0, 0)
		return false
	}
	if err := prepareRuntime(source, target); err != nil {
		fail("无法更新运行文件。请退出旧版微光后再试。\n" + err.Error())
	}
	child := exec.Command(target)
	child.Dir = dir
	if err := child.Start(); err != nil {
		fail("微光无法启动。\n" + err.Error())
	}
	child.Process.Release()
	return false
}

func stopResident() {
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, wide(quitEvent))
	if err == nil {
		windows.SetEvent(event)
		windows.CloseHandle(event)
	} else if hwnd := win.FindWindow(wide(windowClass), nil); hwnd != 0 {
		win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	}
}

func (d *desktop) listenQuit() {
	if event, err := windows.CreateEvent(nil, 1, 0, wide(quitEvent)); err == nil {
		go func() {
			defer windows.CloseHandle(event)
			if result, err := windows.WaitForSingleObject(event, windows.INFINITE); err == nil && result == windows.WAIT_OBJECT_0 {
				d.quit()
			}
		}()
	}
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		// Ctrl + Alt + Shift + Q，独立于 UI 线程和 Explorer。
		ok, _, _ := registerHotKey.Call(0, 2, 0x4007, 'Q')
		if ok == 0 {
			d.post(func() { d.notify("退出快捷键已被占用，请通过托盘或 Dock 退出") })
			return
		}
		defer unregisterHotKey.Call(0, 2)
		var msg win.MSG
		for win.GetMessage(&msg, 0, 0, 0) > 0 {
			if msg.Message == win.WM_HOTKEY && msg.WParam == 2 {
				d.quit()
				return
			}
			win.TranslateMessage(&msg)
			win.DispatchMessage(&msg)
		}
	}()
}

// 消息循环可能正阻塞在 Shell 内。倒计时和两项清理互不等待，只结束本进程。
func (d *desktop) quit() {
	d.quitOnce.Do(func() {
		close(d.stopping)
		time.AfterFunc(2*time.Second, func() { os.Exit(0) })
		win.PostMessage(d.hwnd, wmStop, 0, 0)
		go func() {
			finishWithin(1500*time.Millisecond,
				func() {
					d.barMu.Lock()
					defer d.barMu.Unlock()
					// 恢复失败时保留 taskbar.restore，避免弹出阻塞退出流程的对话框。
					_ = d.taskbar.apply(false)
				},
				func() {
					d.trayMu.Lock()
					defer d.trayMu.Unlock()
					win.Shell_NotifyIcon(win.NIM_DELETE, &d.tray)
				})
			close(d.stopped)
		}()
	})
}

func (d *desktop) initTray(icon win.HICON) {
	d.tray = win.NOTIFYICONDATA{HWnd: d.hwnd, UID: 1, UFlags: win.NIF_ICON | win.NIF_TIP | win.NIF_MESSAGE, UCallbackMessage: wmTray, HIcon: icon}
	d.tray.CbSize = uint32(unsafe.Sizeof(d.tray))
	copy(d.tray.SzTip[:], windows.StringToUTF16("微光 · 左键打开，右键菜单 · 退出 Ctrl+Alt+Shift+Q"))
}
func (d *desktop) addTray() {
	go func() {
		d.trayMu.Lock()
		defer d.trayMu.Unlock()
		if !d.closing() {
			win.Shell_NotifyIcon(win.NIM_ADD, &d.tray)
		}
	}()
}
