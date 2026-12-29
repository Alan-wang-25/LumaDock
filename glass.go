// 绘制并缓存 Dock 的圆角底板，分开处理磨砂、纯色和无底板模式。
package main

import "image"

// 只缓存当前底板及阴影所在的窄条。悬停时复用背景，不重复生成圆角和磨砂纹理。
type dockBackground struct {
	strip canvas
	plate image.Rectangle
	style dockStyle
	blur  bool
}

func (b *dockBackground) paint(c *canvas, plate image.Rectangle, style dockStyle, blur bool) {
	if style == styleClear {
		// 画布在每帧开始时已经清空。透明模式连底板阴影和边框也不绘制。
		*b = dockBackground{}
		return
	}
	blur = style == styleGlass && blur
	top := max(0, plate.Min.Y-c.px(4))
	bounds := image.Rect(0, 0, c.Bounds().Dx(), c.Bounds().Dy()-top)
	if b.strip.RGBA == nil || b.plate != plate || b.style != style || b.blur != blur || b.strip.scale != c.scale || b.strip.Bounds() != bounds {
		b.plate, b.style, b.blur = plate, style, blur
		b.strip = canvas{RGBA: image.NewRGBA(bounds), scale: c.scale}
		b.strip.drawPlate(plate.Sub(image.Pt(0, top)), style, blur)
	}
	copy(c.Pix[top*c.Stride:], b.strip.Pix)
}

func plateRadius(r image.Rectangle) int {
	return min(r.Dx()/2, (r.Dy()+1)/3)
}

// 额外留一个物理像素，避开圆弧切点的半透明像素。
func blurInset(r image.Rectangle) int { return plateRadius(r) + 1 }

// DWM 材质有时会忽略窗口区域的圆角。只给它留出完全位于底板内的矩形。
func (c *canvas) blurBounds(r image.Rectangle) image.Rectangle {
	inset := blurInset(r)
	return r.Inset(max(1, c.px(1))).Intersect(image.Rect(r.Min.X+inset, r.Min.Y, r.Max.X-inset, r.Max.Y))
}

// 两端的实色逐渐过渡到中央的透明材质，在系统模糊窗口的左右边缘完全遮住接缝。
func capWeight(distance, radius int) int {
	if distance <= radius {
		return 255
	}
	if distance >= radius*3 {
		return 0
	}
	t := (radius*3 - distance) * 255 / (radius * 2)
	return (t*t*(765-2*t) + 32512) / 65025
}

func (c *canvas) drawPlate(r image.Rectangle, style dockStyle, blur bool) {
	radius := plateRadius(r)
	shadowRadius := int(float64(radius)/c.scale + .5)
	for i := 4; i > 0; i-- {
		c.round(r.Inset(-c.px(i)).Add(image.Pt(0, c.px(2))), shadowRadius+i, fade(rgb(0x090c1a), 7))
	}
	// 纯色底板完全不透明，沿用磨砂底板的圆角和外阴影，不叠加纹理或描边。
	switch style {
	case styleWhite:
		c.round(r, shadowRadius, rgb(0xffffff))
		return
	case styleBlack:
		c.round(r, shadowRadius, rgb(0x000000))
		return
	}
	inset := blurInset(r)
	stroke := max(1, c.px(1))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		line := c.Pix[y*c.Stride:]
		dy := min(y-r.Min.Y, r.Max.Y-1-y)
		shade := 54 - (y-r.Min.Y)*13/r.Dy()
		rim := 142 - (y-r.Min.Y)*43/r.Dy()
		for x := r.Min.X; x < r.Max.X; x++ {
			dx := min(x-r.Min.X, r.Max.X-1-x)
			outer := roundedAlpha(dx, dy, radius)
			if outer == 0 {
				continue
			}
			inner := roundedAlpha(dx-stroke, dy-stroke, radius-stroke)
			// 纹理相对底板固定，开关放大或自动隐藏时不会闪烁。
			noise := (uint32(x-r.Min.X)*1973 + uint32(y-r.Min.Y)*9277) * 2654435761
			base := shade + int(noise>>29)
			alpha := 169 + int(noise>>30)
			if style == styleGray {
				base, alpha = 35, 228
			} else if blur {
				weight := capWeight(dx, inset)
				base += 15 * weight / 255
				alpha = 103 + int(noise>>30)
				alpha += (255 - alpha) * weight / 255
			}
			// 分别计算底色和细边框的像素覆盖率，四角不会透出矩形底色。
			body := inner * alpha
			edge := (outer - inner) * 175
			b := line[x*4 : x*4+4]
			b[0] = byte((base*body + rim*edge + 32512) / 65025)
			b[1] = byte(((base+1)*body + (rim+2)*edge + 32512) / 65025)
			b[2] = byte(((base+4)*body + (rim+7)*edge + 32512) / 65025)
			b[3] = byte((body + edge + 127) / 255)
		}
	}
}
