// 将 Go 位图转换为 Windows 32 位 DIB，并以系统字体绘制文字。
package main

import (
	"image/color"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
)

var updateLayered = user32.NewProc("UpdateLayeredWindow")
var flushGDI = windowsGDI.NewProc("GdiFlush")

func font(size int) win.HFONT {
	lf := win.LOGFONT{LfHeight: -int32(size), LfWeight: 400, LfCharSet: 1, LfQuality: win.CLEARTYPE_QUALITY}
	copy(lf.LfFaceName[:], syscall.StringToUTF16("Microsoft YaHei UI"))
	return win.CreateFontIndirect(&lf)
}
func colorRef(v color.RGBA) win.COLORREF {
	return win.COLORREF(uint32(v.R) | uint32(v.G)<<8 | uint32(v.B)<<16)
}

type bitmap struct {
	dc     win.HDC
	old    win.HGDIOBJ
	bitmap win.HBITMAP
	w, h   int
	pixels []byte
}

func (b *bitmap) free() {
	if b.dc != 0 {
		win.SelectObject(b.dc, b.old)
		win.DeleteObject(win.HGDIOBJ(b.bitmap))
		win.DeleteDC(b.dc)
	}
	*b = bitmap{}
}
func (b *bitmap) paint(c *canvas, alpha bool) bool {
	w, h := c.Bounds().Dx(), c.Bounds().Dy()
	if b.w != w || b.h != h {
		b.free()
		hdr := win.BITMAPINFOHEADER{BiWidth: int32(w), BiHeight: -int32(h), BiPlanes: 1, BiBitCount: 32}
		hdr.BiSize = uint32(unsafe.Sizeof(hdr))
		var p unsafe.Pointer
		b.dc = win.CreateCompatibleDC(0)
		b.bitmap = win.CreateDIBSection(b.dc, &hdr, win.DIB_RGB_COLORS, &p, 0, 0)
		if b.dc == 0 || b.bitmap == 0 || p == nil {
			b.free()
			return false
		}
		b.old = win.SelectObject(b.dc, win.HGDIOBJ(b.bitmap))
		b.w, b.h = w, h
		b.pixels = unsafe.Slice((*byte)(p), w*h*4)
	}
	flushGDI.Call()
	src, dst := c.Pix, b.pixels
	for i := 0; i < len(src); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src[i+2], src[i+1], src[i], src[i+3]
	}
	win.SetBkMode(b.dc, win.TRANSPARENT)
	fonts := map[int]win.HFONT{}
	for _, label := range c.labels {
		r := label.box
		if fonts[label.size] == 0 {
			fonts[label.size] = font(label.size)
		}
		prev := win.SelectObject(b.dc, win.HGDIOBJ(fonts[label.size]))
		win.SetTextColor(b.dc, colorRef(label.ink))
		rect := win.RECT{Left: int32(r.Min.X), Top: int32(r.Min.Y), Right: int32(r.Max.X), Bottom: int32(r.Max.Y)}
		flags := uint32(win.DT_VCENTER | win.DT_SINGLELINE | win.DT_END_ELLIPSIS | win.DT_NOPREFIX)
		if !label.left {
			flags |= win.DT_CENTER
		}
		win.DrawTextEx(b.dc, wide(label.value), -1, &rect, flags, nil)
		win.SelectObject(b.dc, prev)
	}
	for _, f := range fonts {
		win.DeleteObject(win.HGDIOBJ(f))
	}

	if alpha && len(c.labels) > 0 {
		flushGDI.Call()
		// GDI 会清零文字的 alpha。顶栏半透明底色上按白字覆盖率恢复透明度。
		for _, label := range c.labels {
			r := label.box.Intersect(c.Bounds())
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					i := (y*w + x) * 4
					a := int(src[i+3])
					if a < 255 && label.ink == rgb(0xffffff) {
						coverage := 0
						for k := range 3 {
							base := int(src[i+2-k])
							coverage = max(coverage, (int(dst[i+k])-base)*255/(255-base))
						}
						dst[i+3] = byte(a + (255-a)*coverage/255)
					} else {
						dst[i+3] = 255
					}
				}
			}
		}
	}
	return true
}

func (b *bitmap) present(hwnd win.HWND, x, y int32) bool {
	pos := win.POINT{X: x, Y: y}
	size := win.SIZE{CX: int32(b.w), CY: int32(b.h)}
	start := win.POINT{}
	blend := win.BLENDFUNCTION{SourceConstantAlpha: 255, AlphaFormat: win.AC_SRC_ALPHA}
	ok, _, _ := updateLayered.Call(uintptr(hwnd), 0, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), uintptr(b.dc),
		uintptr(unsafe.Pointer(&start)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	return ok != 0
}
