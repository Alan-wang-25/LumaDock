// 统一 Windows 图标的透明度格式，在缩放后一次性绘制完整的圆角外轮廓。
package main

import (
	"image"
	"image/color"
	"image/draw"

	scaleimg "golang.org/x/image/draw"
)

// Shell 返回的 32 位位图可能使用直通透明度。若颜色通道超过透明度，
// 直接作为预乘像素叠加会发生溢出，白边会变成黑点，彩色边缘也会失真。
func normalizeShellBGRA(pix []byte) {
	straight := false
	for i := 0; i < len(pix); i += 4 {
		a := pix[i+3]
		if a != 0 && max(pix[i], pix[i+1], pix[i+2]) > a {
			straight = true
			break
		}
	}
	for i := 0; i < len(pix); i += 4 {
		p := pix[i : i+4]
		p[0], p[2] = p[2], p[0]
		a := int(p[3])
		if a == 0 {
			clear(p[:3])
		} else if straight && a != 255 {
			for j := 0; j < 3; j++ {
				p[j] = byte((int(p[j])*a + 127) / 255)
			}
		}
	}
}

const iconSide = 96

// 首先识别有底色的方形图标。细长的标志和带悬空角标的图形按原比例留白。
func nativeIcon(pic *image.RGBA) *image.RGBA {
	if pic == nil {
		return nil
	}
	var visible, solid image.Rectangle
	opaque := 0
	for y := pic.Rect.Min.Y; y < pic.Rect.Max.Y; y++ {
		for x := pic.Rect.Min.X; x < pic.Rect.Max.X; x++ {
			a := pic.RGBAAt(x, y).A
			if a < 12 {
				continue
			}
			pixel := image.Rect(x, y, x+1, y+1)
			visible = visible.Union(pixel)
			if a >= 192 {
				solid = solid.Union(pixel)
				opaque++
			}
		}
	}
	if visible.Empty() {
		return nil
	}
	tile := image.NewRGBA(image.Rect(0, 0, iconSide, iconSide))
	span := max(solid.Dx(), solid.Dy())
	full := span > 0 && min(solid.Dx(), solid.Dy())*100 >= 96*span && opaque*100 >= span*span*84
	if full {
		scaleimg.BiLinear.Scale(tile, tile.Bounds(), pic, solid, draw.Src, nil)
	} else {
		draw.Draw(tile, tile.Bounds(), image.NewUniform(rgb(0xf9fafc)), image.Point{}, draw.Src)
		span = max(visible.Dx(), visible.Dy())
		w, h := max(1, visible.Dx()*78/span), max(1, visible.Dy()*78/span)
		x, y := (iconSide-w)/2, (iconSide-h)/2
		scaleimg.BiLinear.Scale(tile, image.Rect(x, y, x+w, y+h), pic, visible, draw.Over, nil)
	}
	roundIcon(tile)
	return tile
}

// 对已带圆角的图标，从同一角稍靠内的像素延展底色，避免两次裁切产生缺口。
// 合成完成后再统一应用圆角，每张图标只在加载时计算一次。
func roundIcon(tile *image.RGBA) {
	const last = iconSide - 1
	for y := 0; y <= last; y++ {
		for x := 0; x <= last; x++ {
			dx, dy := min(x, last-x), min(y, last-y)
			a := roundedAlpha(dx, dy, 23)
			p := tile.RGBAAt(x, y)
			if a == 255 && p.A == 255 {
				continue
			}
			if a == 0 {
				tile.SetRGBA(x, y, color.RGBA{})
				continue
			}
			if p.A != 255 {
				base := rgb(0xf9fafc)
				if dx < 10 || dy < 10 {
					inner := tile.RGBAAt(max(10, min(x, last-10)), max(10, min(y, last-10)))
					if inner.A == 255 {
						base = inner
					}
				}
				inv := 255 - int(p.A)
				p.R += byte((int(base.R)*inv + 127) / 255)
				p.G += byte((int(base.G)*inv + 127) / 255)
				p.B += byte((int(base.B)*inv + 127) / 255)
				p.A = 255
			}
			tile.SetRGBA(x, y, fade(p, a))
		}
	}
}
