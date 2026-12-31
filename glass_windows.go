// 在 Dock 的实际位置绘制磨砂底板，限制模糊面积并与图标层同步显隐。
package main

import (
	"image"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	dwm            = windows.NewLazySystemDLL("dwmapi.dll")
	setAttribute   = dwm.NewProc("DwmSetWindowAttribute")
	extendFrame    = dwm.NewProc("DwmExtendFrameIntoClientArea")
	setComposition = user32.NewProc("SetWindowCompositionAttribute")
)

type backdrop struct {
	hwnd   win.HWND
	bounds image.Rectangle
	shown  bool
}

func (b *backdrop) enable() bool {
	if b.hwnd == 0 {
		return false
	}
	if key, err := registry.OpenKey(registry.CURRENT_USER,
		"Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize", registry.QUERY_VALUE); err == nil {
		defer key.Close()
		if enabled, _, err := key.GetIntegerValue("EnableTransparency"); err == nil && enabled == 0 {
			return false
		}
	}
	hwnd := uintptr(b.hwnd)
	// Windows 11 22H2 及以上优先使用系统的桌面亚克力材质。
	if windows.RtlGetVersion().BuildNumber >= 22621 {
		margins := [4]int32{-1, -1, -1, -1}
		dark, acrylic := uint32(1), uint32(3)
		// 外框和圆角由上层位图绘制，避免系统在内部材质四周再描边。
		noBorder, square := uint32(0xfffffffe), uint32(1)
		setAttribute.Call(hwnd, 34, uintptr(unsafe.Pointer(&noBorder)), 4)
		setAttribute.Call(hwnd, 33, uintptr(unsafe.Pointer(&square)), 4)
		setAttribute.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
		extended, _, _ := extendFrame.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
		if int32(extended) >= 0 {
			hr, _, _ := setAttribute.Call(hwnd, 38, uintptr(unsafe.Pointer(&acrylic)), 4)
			if int32(hr) >= 0 {
				return true
			}
		}
	}
	// 旧版系统按可用性尝试 Accent，接口缺失时由前景绘制半透明背景。
	if setComposition.Find() != nil {
		return false
	}
	policy := struct{ State, Flags, Tint, Animation uint32 }{4, 0, 0x70423d38, 0}
	if windows.RtlGetVersion().BuildNumber < 17134 {
		policy.State = 3
	}
	data := struct {
		Attribute uint32
		Data      unsafe.Pointer
		Size      uintptr
	}{19, unsafe.Pointer(&policy), unsafe.Sizeof(policy)}
	ok, _, _ := setComposition.Call(hwnd, uintptr(unsafe.Pointer(&data)))
	return ok != 0
}

func (d *desktop) syncGlass() {
	b := &d.glass
	if b.hwnd == 0 {
		return
	}
	if d.prefs.Background != styleGlass || !d.blurActive || d.collapsed || d.plate.Empty() || !win.IsWindowVisible(d.hwnd) {
		if b.shown {
			win.ShowWindow(b.hwnd, win.SW_HIDE)
			b.shown = false
		}
		return
	}
	w, h := d.dockBitmap.w, d.dockBitmap.h
	area := d.dockArea()
	origin := image.Pt((int(area.Left+area.Right)-w)/2, int(area.Bottom)-h)
	r := d.dock.blurBounds(d.plate).Add(origin)
	if b.shown && r == b.bounds {
		return
	}
	if r.Empty() || !win.SetWindowPos(b.hwnd, d.hwnd, int32(r.Min.X), int32(r.Min.Y), int32(r.Dx()), int32(r.Dy()), win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW) {
		win.ShowWindow(b.hwnd, win.SW_HIDE)
		b.shown = false
		d.blurActive = false
		d.repaintDock()
		return
	}
	b.shown = true
	b.bounds = r
}

func (d *desktop) refreshGlass() {
	d.blurActive = d.prefs.Background == styleGlass && d.glass.enable()
	d.glass.bounds = image.Rectangle{}
	if !d.blurActive {
		d.syncGlass()
	}
}
