// 独立线程读取应用目录和可见图标，窗口线程只处理当前视图仍然需要的结果。
package main

import (
	"image"
	"runtime"
	"slices"

	"github.com/lxn/win"
)

func (d *desktop) install(apps []application, loaded bool) {
	if loaded {
		d.icons = builtinIcons()
	}
	if d.setCatalog(apps, loaded) {
		d.save()
	}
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
				for id, pic := range batch {
					onDock := slices.Contains(d.pins, id) || slices.Contains(d.autoIDs, id)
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
	for _, ids := range [][]string{d.pins, d.autoIDs, d.visible()} {
		for _, id := range ids {
			if _, ok := d.icons[id]; !ok && !needed[id] {
				jobs = append(jobs, d.apps[id])
			}
			needed[id] = true
		}
	}
	for id := range d.icons {
		if !needed[id] && !fixed(id) && id != "settings" {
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
	d.save()
	d.redraw()
}

func (d *desktop) launch(id string) {
	if id == "launcher" {
		d.toggle()
		return
	}
	app, ok := d.apps[id]
	if !ok {
		return
	}
	d.dismiss()
	// Shell 扩展可能等待资源管理器，不在窗口线程上调用。
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if int32(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) >= 0 {
			defer win.CoUninitialize()
		}
		if !app.launch(0) {
			d.post(func() { d.notify("无法打开应用，请刷新列表") })
		}
	}()
}

func (d *desktop) scheduleIcons() {
	win.SetTimer(d.hwnd, iconTimer, 65, 0)
}
