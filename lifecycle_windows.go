// 从用户目录运行，提供独立退出通道，清理上下栏的预留空间并恢复任务栏。
package main

import (
	"errors"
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

var sendWithTimeout = user32.NewProc("SendMessageTimeoutW")

// 再次启动时确认旧实例已接收打开请求。退出中的窗口会拒绝交接，让新实例稍后重试。
func wakeResident() bool {
	other := win.FindWindow(wide(windowClass), nil)
	if other == 0 {
		return false
	}
	const flags = 0x0002 | 0x0020 // SMTO_ABORTIFHUNG | SMTO_ERRORONEXIT
	var reply uintptr
	ok, _, _ := sendWithTimeout.Call(uintptr(other), wmOpen, 0, 0, flags, 1500, uintptr(unsafe.Pointer(&reply)))
	if ok == 0 && win.FindWindow(wide(windowClass), nil) == other {
		fail("微光正在运行，但没有响应。请按 Ctrl + Alt + Shift + Q 退出后重新打开。")
	}
	return ok != 0 && reply != openBusy
}

// 将当前工作目录和进程映像都移出解压目录。已经在运行时直接唤起窗口。
func startResident(dir string) windows.Handle {
	source, err := os.Executable()
	if err != nil || os.Chdir(dir) != nil {
		fail("无法切换到微光的用户数据目录。")
	}
	target := filepath.Join(dir, "LumaDock.exe")
	resident := strings.EqualFold(filepath.Clean(source), target)
	deadline := time.Now().Add(2500 * time.Millisecond)
	for {
		if wakeResident() {
			return 0
		}
		if resident {
			mutex, err := windows.CreateMutex(nil, false, wide("Local\\LumaDock.Desktop.1"))
			if err == nil {
				return mutex
			}
			if err != windows.ERROR_ALREADY_EXISTS {
				fail("无法创建应用实例。\n" + err.Error())
			}
			// 窗口创建前和销毁后都可能只剩互斥量。先释放新句柄，避免自己阻止旧实例退出。
			windows.CloseHandle(mutex)
		} else {
			err := prepareRuntime(source, target)
			if err == nil {
				break
			}
			if !errors.Is(err, windows.ERROR_SHARING_VIOLATION) && !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				fail("无法更新运行文件。\n" + err.Error())
			}
		}
		if time.Now().After(deadline) {
			fail("微光仍在启动或退出，运行文件可能被占用。请稍后重试。")
		}
		time.Sleep(100 * time.Millisecond)
	}
	child := exec.Command(target)
	child.Dir = dir
	if err := child.Start(); err != nil {
		fail("微光无法启动。\n" + err.Error())
	}
	child.Process.Release()
	return 0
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
		// 上下栏并行注销，在窗口销毁前共用同一等待期限。
		go func() {
			timer := time.NewTimer(700 * time.Millisecond)
			defer timer.Stop()
			for _, stopped := range []chan struct{}{d.top.stopped, d.bottom.stopped} {
				select {
				case <-stopped:
				case <-timer.C:
					win.PostMessage(d.hwnd, wmStop, 0, 0)
					return
				}
			}
			win.PostMessage(d.hwnd, wmStop, 0, 0)
		}()
		go func() {
			finishWithin(1500*time.Millisecond,
				func() {
					d.barMu.Lock()
					defer d.barMu.Unlock()
					// 恢复失败时保留 taskbar.restore，避免弹出阻塞退出流程的对话框。
					_ = d.taskbar.restore()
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
