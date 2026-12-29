// 独立线程读取应用目录和可见图标，窗口线程只处理当前视图仍然需要的结果。
package main

import (
	"bytes"
	"image"
	"runtime"
	"slices"
	"time"

	"github.com/lxn/win"
)

func (d *desktop) install(apps []application, loaded bool) {
	if loaded {
		d.icons = builtinIcons()
	}
	if d.setCatalog(apps, loaded) {
		d.save()
	}
	d.setWindows(d.snapshot)
}

func (d *desktop) scan() {
	if d.busy {
		return
	}
	d.busy = true
	d.invalidate()
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if int32(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) < 0 {
			d.post(func() { d.busy = false; d.notify("无法读取应用目录") })
			return
		}
		defer win.CoUninitialize()
		all := scanApps()
		d.post(func() {
			d.busy = false
			d.install(all, true)
			d.redraw()
			if len(all) <= 4 {
				d.notify("未找到应用，请尝试刷新")
			}
		})
	}()
}

// 在每批图标读完后释放 COM，避免空闲的 STA 线程占着 Shell 对象却不处理消息。
func loadIcons(jobs []application) map[string]*image.RGBA {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if int32(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) < 0 {
		return nil
	}
	defer win.CoUninitialize()
	batch := make(map[string]*image.RGBA, len(jobs))
	for _, app := range jobs {
		batch[app.ID] = nativeIcon(app.icon())
	}
	return batch
}

func (d *desktop) imageWorker() {
	for {
		var jobs []application
		select {
		case <-d.stopping:
			return
		case jobs = <-d.iconJobs:
		}
		for len(jobs) > 0 {
			select {
			case <-d.stopping:
				return
			case jobs = <-d.iconJobs:
				continue
			default:
			}
			n := min(len(jobs), 6)
			batch := loadIcons(jobs[:n])
			jobs = jobs[n:]
			d.post(func() {
				dockChanged := false
				ids := d.dockIconIDs()
				for id, pic := range batch {
					onDock := slices.Contains(ids, id)
					if onDock || slices.Contains(d.visible(), id) {
						d.icons[id] = pic
						dockChanged = dockChanged || onDock
					}
				}
				if dockChanged {
					d.repaintDock()
				}
				d.invalidate()
			})
		}
	}
}

func (d *desktop) requestIcons() {
	var jobs []application
	needed := make(map[string]bool)
	for _, ids := range [][]string{d.dockIconIDs(), d.visible()} {
		for _, id := range ids {
			if id == moreRunning || id == moreMinimized {
				continue
			}
			if _, ok := d.icons[id]; !ok && !needed[id] {
				jobs = append(jobs, d.apps[id])
			}
			needed[id] = true
		}
	}
	for id := range d.icons {
		if !needed[id] && (!fixed(id) || transientID(id)) && id != "settings" {
			delete(d.icons, id)
		}
	}
	// 只保留最新请求，快速滚动时不用加载已经离开的页面。
	select {
	case <-d.iconJobs:
	default:
	}
	d.iconJobs <- jobs
}

func (d *desktop) save() {
	if !d.prefs.valid() || d.prefs.save(d.savePath) != nil {
		d.notify("无法保存偏好设置")
	}
}

func (d *desktop) pin(id, before string, remove bool) {
	if fixed(id) {
		return
	}
	if !d.prefs.editPin(id, before, remove) {
		d.notify("Dock 已满，请先移除一个图标")
		return
	}
	d.syncPins()
	d.setWindows(d.snapshot)
	d.save()
	d.redraw()
}

func (d *desktop) launch(id string) {
	if transientID(id) {
		return
	}
	if id == "launcher" {
		d.toggle()
		return
	}
	app, ok := d.apps[id]
	if !ok {
		d.notify("应用列表已变化，请刷新后重试")
		return
	}
	// 从应用面板打开其他等价快捷方式时，仍使用原启动目标，动画和状态共用固定入口。
	id = d.matcher.dockID(id)
	now := time.Now()
	if current := d.launches[id]; current != nil && !current.ready && now.Sub(current.started) < 750*time.Millisecond {
		return
	}
	d.activation++
	launch := d.beginLaunch(id, now)
	d.dismiss()
	if launch != nil {
		win.KillTimer(d.hwnd, hideTimer)
		d.collapsed = false
		d.repaintDock()
		d.requestIcons()
		d.startFrames(now)
	}
	// Shell 扩展可能等待资源管理器，不在窗口线程上调用。
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if int32(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) >= 0 {
			defer win.CoUninitialize()
		}
		original := app.pidl
		pid, err := app.launch()
		d.post(func() {
			current := d.launches[d.matcher.dockID(id)]
			if launch != nil && current != nil && current != launch {
				return
			}
			if err != nil {
				if launch != nil {
					launch.ready = true
				}
				d.notify(launchError(err))
				return
			}
			// 只更新这次请求使用的旧入口，避免覆盖用户按 F5 刷新后的目录。
			if !bytes.Equal(original, app.pidl) {
				if entry, found := d.apps[app.ID]; found && bytes.Equal(entry.pidl, original) {
					entry.pidl = app.pidl
					d.apps[app.ID] = entry
				}
			}
			if launch != nil && current == launch && pid != 0 {
				launch.pid = pid
				// 有的程序会在 Shell 返回前显示窗口，此时已有快照也要重新匹配。
				d.confirmLaunchFocus(win.GetForegroundWindow())
				d.setWindows(d.snapshot)
				d.repaintDock()
				d.requestIcons()
			}
			d.signalWindows()
		})
	}()
}

func (d *desktop) scheduleIcons() {
	win.SetTimer(d.hwnd, iconTimer, 65, 0)
}
