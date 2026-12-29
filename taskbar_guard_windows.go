// 持续隐藏 Explorer 的主、副任务栏，只还原带有微光标记的窗口，异常结束时由恢复进程善后。
package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	barTag      = wide("LumaDock.TaskbarHidden.1")
	getBarTag   = user32.NewProc("GetPropW")
	setBarTag   = user32.NewProc("SetPropW")
	clearBarTag = user32.NewProc("RemovePropW")
)

type taskbarControl struct {
	taskbarSession
	active   bool
	recovery io.WriteCloser
}

func newTaskbarControl(dir string) taskbarControl {
	return taskbarControl{taskbarSession: taskbarSession{
		marker: filepath.Join(dir, "taskbar.restore"), read: readTaskbar, write: writeTaskbar,
	}}
}

// 按类名查找桌面顶层窗口，核对 Explorer 进程，显示器增减时不复用失效的句柄。
func taskbars() []win.HWND {
	shellPID := windowPID(win.HWND(windows.GetShellWindow()))
	if shellPID == 0 {
		return nil
	}
	var list []win.HWND
	for _, name := range []string{"Shell_TrayWnd", "Shell_SecondaryTrayWnd"} {
		class := wide(name)
		var prev uintptr
		for range 64 {
			h, _, _ := findChild.Call(0, prev, uintptr(unsafe.Pointer(class)), 0)
			if h == 0 || h == prev {
				break
			}
			prev = h
			if windowPID(win.HWND(h)) == shellPID {
				list = append(list, win.HWND(h))
			}
		}
	}
	return list
}

func taggedTaskbar(h win.HWND) bool {
	marked, _, _ := getBarTag.Call(uintptr(h), uintptr(unsafe.Pointer(barTag)))
	return marked != 0
}

func setBarVisible(h win.HWND, visible bool) {
	command, flag := uintptr(win.SW_HIDE), uint32(win.SWP_HIDEWINDOW)
	if visible {
		command, flag = win.SW_SHOWNA, win.SWP_SHOWWINDOW
	}
	if ok, _, _ := showAsync.Call(uintptr(h), command); ok == 0 {
		win.SetWindowPos(h, 0, 0, 0, 0, 0, flag|win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_ASYNCWINDOWPOS)
	}
}

// 窗口属性由系统随窗口销毁。只在任务栏当前可见时取得管理权，不改变别的软件隐藏的窗口。
func hideTaskbar(h win.HWND) {
	if !win.IsWindowVisible(h) {
		return
	}
	if !taggedTaskbar(h) {
		ok, _, _ := setBarTag.Call(uintptr(h), uintptr(unsafe.Pointer(barTag)), 1)
		if ok == 0 {
			return
		}
	}
	setBarVisible(h, false)
}

// 使用异步窗口消息，等待确认只发生在后台，绝不在界面线程等待 Explorer。
func setTaskbarWindows(hidden bool) error {
	for _, wait := range []time.Duration{0, 30 * time.Millisecond, 80 * time.Millisecond, 150 * time.Millisecond, 200 * time.Millisecond} {
		if wait > 0 {
			time.Sleep(wait)
		}
		list := taskbars()
		settled := !hidden || len(list) > 0
		for _, h := range list {
			if hidden {
				if win.IsWindowVisible(h) {
					settled = false
					hideTaskbar(h)
				}
			} else if taggedTaskbar(h) {
				// 首轮无条件排入显示请求，与可能仍在队列中的隐藏请求保持先后顺序。
				if wait == 0 || !win.IsWindowVisible(h) {
					settled = false
					setBarVisible(h, true)
				} else {
					clearBarTag.Call(uintptr(h), uintptr(unsafe.Pointer(barTag)))
				}
			}
		}
		if settled {
			return nil
		}
	}
	return errors.New("任务栏未响应显示设置")
}

// 只在隐藏期间保留一个等待管道的恢复进程。主进程正常恢复后发送一个字节，强制结束则产生 EOF。
func (t *taskbarControl) armRecovery() error {
	if t.recovery != nil {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--taskbar-recovery")
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		pipe.Close()
		return err
	}
	t.recovery = pipe
	go cmd.Wait()
	return nil
}

func (t *taskbarControl) restore() error {
	t.active = false
	// 先恢复窗口，避免 Shell 接口迟迟不返回时用户失去任务栏入口。
	err := setTaskbarWindows(false)
	err = errors.Join(err, t.apply(false))
	if err == nil && t.recovery != nil {
		_, _ = t.recovery.Write([]byte{1})
		t.recovery.Close()
		t.recovery = nil
	}
	return err
}

func (t *taskbarControl) enable() error {
	if err := t.armRecovery(); err != nil {
		return err
	}
	if err := t.apply(true); err != nil {
		return err
	}
	if err := setTaskbarWindows(true); err != nil {
		return err
	}
	t.active = true
	return nil
}

func recoverTaskbar(dir string) {
	parent, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(os.Getppid()))
	if err == nil {
		defer windows.CloseHandle(parent)
	}
	var signal [1]byte
	if n, err := os.Stdin.Read(signal[:]); n != 0 || err != io.EOF {
		return
	}
	// 管道可能先于主窗口关闭，等父进程结束再判断是否已有新实例。
	if parent != 0 {
		windows.WaitForSingleObject(parent, 2000)
	}
	// 主进程曾被强制结束。若新实例已接管，交由新实例管理。
	if win.FindWindow(wide(windowClass), nil) != 0 {
		return
	}
	t := newTaskbarControl(dir)
	finishWithin(2*time.Second, func() { _ = t.restore() })
}

// 窗口显示通知会立即触发隐藏，定时检查补偿漏报；不等待后台的任务栏设置操作。
func (d *desktop) keepTaskbarsHidden(shown win.HWND) {
	if !d.prefs.AutoHideTaskbar || d.changingBar || d.closing() || !d.barMu.TryLock() {
		return
	}
	defer d.barMu.Unlock()
	if !d.taskbar.active {
		return
	}
	if shown != 0 {
		class := windowClassName(shown)
		if class == "Shell_TrayWnd" || class == "Shell_SecondaryTrayWnd" {
			if pid := windowPID(shown); pid != 0 && pid == windowPID(win.HWND(windows.GetShellWindow())) {
				hideTaskbar(shown)
			}
		}
		return
	}
	for _, h := range taskbars() {
		hideTaskbar(h)
	}
}
