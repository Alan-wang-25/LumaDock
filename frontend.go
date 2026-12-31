// 用预乘透明度位图绘制原生界面；文字交由 Windows 字体引擎排版。
package main

import (
	"bytes"
	"embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"unicode/utf8"

	scaleimg "golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

//go:embed assets/*.png
var artwork embed.FS

func builtinIcons() map[string]*image.RGBA {
	result := map[string]*image.RGBA{}
	for _, id := range []string{"files", "launcher", "downloads", "trash", "settings"} {
		b, err := artwork.ReadFile("assets/" + id + ".png")
		if err != nil {
			panic(err)
		}
		src, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			panic(err)
		}
		result[id] = image.NewRGBA(src.Bounds())
		draw.Draw(result[id], src.Bounds(), src, image.Point{}, draw.Src)
	}
	return result
}

type label struct {
	box   image.Rectangle
	value string
	size  int
	ink   color.RGBA
	left  bool
}
type target struct {
	box        image.Rectangle
	action, id string
}
type canvas struct {
	*image.RGBA
	scale   float64
	labels  []label
	targets []target
}

func (c *canvas) px(v int) int { return int(math.Round(float64(v) * c.scale)) }
func (c *canvas) start(w, h int, scale float64) {
	c.startPixels(int(math.Round(float64(w)*scale)), int(math.Round(float64(h)*scale)), scale)
}
func (c *canvas) startPixels(w, h int, scale float64) {
	c.scale = scale
	r := image.Rect(0, 0, w, h)
	if c.RGBA == nil || c.Bounds() != r {
		c.RGBA = image.NewRGBA(r)
	} else {
		clear(c.Pix)
	}
	c.labels = c.labels[:0]
	c.targets = c.targets[:0]
}
func (c *canvas) box(x, y, w, h int) image.Rectangle {
	return image.Rect(c.px(x), c.px(y), c.px(x+w), c.px(y+h))
}
func (c *canvas) bind(r image.Rectangle, action, id string) {
	c.targets = append(c.targets, target{r, action, id})
}
func (c *canvas) hit(pt image.Point) target {
	for i := len(c.targets) - 1; i >= 0; i-- {
		if pt.In(c.targets[i].box) {
			return c.targets[i]
		}
	}
	return target{}
}

func rgb(hex uint32) color.RGBA {
	return color.RGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 255}
}
func fade(col color.RGBA, a int) color.RGBA {
	return color.RGBA{byte(int(col.R) * a / 255), byte(int(col.G) * a / 255), byte(int(col.B) * a / 255), byte(int(col.A) * a / 255)}
}
func (c *canvas) round(r image.Rectangle, radius int, col color.RGBA) {
	n := min(c.px(radius), r.Dx()/2, r.Dy()/2)
	uniform := image.NewUniform(col)
	fill := func(q image.Rectangle) { draw.Draw(c.RGBA, q, uniform, image.Point{}, draw.Over) }
	if n <= 0 {
		fill(r)
		return
	}
	fill(image.Rect(r.Min.X, r.Min.Y+n, r.Max.X, r.Max.Y-n))
	for row := 0; row < n; row++ {
		dy := float64(n-row) - .5
		width := math.Sqrt(float64(n*n) - dy*dy)
		margin := n - int(width)
		edge := image.NewUniform(fade(col, int(255*(width-math.Floor(width)))))
		for _, y := range [2]int{r.Min.Y + row, r.Max.Y - 1 - row} {
			x1, x2 := r.Min.X+margin, r.Max.X-margin
			fill(image.Rect(x1, y, x2, y+1))
			draw.Draw(c.RGBA, image.Rect(x1-1, y, x1, y+1), edge, image.Point{}, draw.Over)
			draw.Draw(c.RGBA, image.Rect(x2, y, x2+1, y+1), edge, image.Point{}, draw.Over)
		}
	}
}
func (c *canvas) text(r image.Rectangle, s string, size int, col color.RGBA, left bool) {
	c.labels = append(c.labels, label{r, s, c.px(size), col, left})
}

// 按像素中心到圆弧的距离计算覆盖率，图标和背景共用同一套抗锯齿规则。
func roundedAlpha(xInset, yInset, radius int) int {
	if xInset < 0 || yInset < 0 {
		return 0
	}
	if xInset >= radius || yInset >= radius {
		return 255
	}
	dx, dy := float64(radius-xInset)-.5, float64(radius-yInset)-.5
	coverage := float64(radius) + .5 - math.Sqrt(dx*dx+dy*dy)
	return max(0, min(255, int(coverage*255+.5)))
}

func (c *canvas) icon(r image.Rectangle, id, name string, pic *image.RGBA) {
	radius := max(3, int(float64(r.Dx())/c.scale*.24))
	if id != "trash" {
		c.round(r.Add(image.Pt(0, c.px(2))), radius, fade(rgb(0x111727), 32))
	}
	if pic == nil {
		ch, _ := utf8.DecodeRuneInString(name)
		c.round(r, radius, rgb(0x437cea))
		c.text(r.Inset(r.Dx()/8), strings.ToUpper(string(ch)), int(float64(r.Dx())/c.scale*.56), rgb(0xffffff), false)
		return
	}
	scaleimg.ApproxBiLinear.Scale(c.RGBA, r, pic, pic.Bounds(), draw.Over, nil)
}

// 每个可见位置仅保留一张原尺寸图标和阴影，放大过程中的中间尺寸不进缓存。
type dockSprite struct {
	source *image.RGBA
	layer  canvas
}

func (s *dockSprite) paint(c *canvas, r image.Rectangle, id string, pic *image.RGBA, offsetY float64) {
	// 上下各一行透明像素，为亚像素平移留出采样边界。
	bounds := image.Rect(0, -1, r.Dx(), r.Dy()+c.px(2)+1)
	if s.source != pic || s.layer.scale != c.scale || s.layer.Bounds() != bounds {
		s.source = pic
		s.layer = canvas{RGBA: image.NewRGBA(bounds), scale: c.scale}
		s.layer.icon(r.Sub(r.Min), id, "", pic)
	}
	if offsetY == 0 {
		draw.Draw(c.RGBA, bounds.Add(r.Min), s.layer.RGBA, bounds.Min, draw.Over)
		return
	}
	// 保留不足一个像素的位移，尤其是跳到最高点和缓慢落地时。
	move := f64.Aff3{1, 0, float64(r.Min.X), 0, 1, float64(r.Min.Y) + offsetY}
	scaleimg.ApproxBiLinear.Transform(c.RGBA, move, s.layer.RGBA, bounds, draw.Over, nil)
}
