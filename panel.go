// 绘制应用面板和偏好设置，管理 Dock 背景及顶部状态栏的显示方式。
package main

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
)

const (
	panelWidth  = 844
	panelHeight = 578
	columns     = 7
	rows        = 4
)

type palette struct{ bg, ink, dim, line, chip, hover, accent color.RGBA }

func (s *interfaceState) colors() palette {
	if s.prefs.Dark {
		return palette{rgb(0x20222b), rgb(0xf8f9ff), rgb(0xc4c6d0), rgb(0x434550), rgb(0x32343f), rgb(0x3b4154), rgb(0x385388)}
	}
	return palette{rgb(0xf6f7fb), rgb(0x222631), rgb(0x63697a), rgb(0xdedfe8), rgb(0xffffff), rgb(0xe8ebf3), rgb(0xd9e9ff)}
}
func (s *interfaceState) maxOffset() int { return max(0, (len(s.results)+columns-1)/columns-rows) }
func (s *interfaceState) visible() []string {
	if !s.panelOpen || s.options {
		return nil
	}
	start := min(len(s.results), s.offset*columns)
	return s.results[start:min(start+columns*rows, len(s.results))]
}
func (s *interfaceState) drawPanel(scale float64) {
	c, p := &s.panel, s.colors()
	c.start(panelWidth, panelHeight, scale)
	c.round(c.Bounds(), 0, p.bg)
	c.round(c.box(20, 59, 804, 1), 0, p.line)
	if s.options {
		s.drawOptions(p)
		return
	}
	c.round(c.box(22, 19, 18, 18), 9, p.dim)
	c.round(c.box(24, 21, 14, 14), 7, p.bg)
	for i := 0; i < 8; i++ {
		c.round(c.box(36+i, 33+i, 3, 3), 1, p.dim)
	}
	if s.query != "" {
		r := c.box(743, 12, 36, 36)
		c.bind(r, "clear", "")
		c.text(r, "×", 23, p.dim, false)
	}
	c.bind(c.box(785, 9, 43, 42), "options", "")
	c.round(c.box(795, 18, 23, 23), 12, p.dim)
	c.round(c.box(797, 20, 19, 19), 10, p.bg)
	for _, x := range []int{800, 805, 810} {
		c.round(c.box(x, 28, 3, 3), 2, p.dim)
	}
	for i, group := range categories {
		r := c.box(20+i*90, 70, 83, 28)
		col, ink := p.chip, p.dim
		if i == s.group {
			col, ink = rgb(0x2479ed), rgb(0xffffff)
		}
		c.round(r, 11, col)
		c.text(r, group, 14, ink, false)
		c.bind(r, "category", strconv.Itoa(i))
	}
	c.round(c.box(20, 108, 804, 1), 0, p.line)
	if len(s.results) == 0 {
		message := "没有找到匹配的应用"
		if s.busy {
			message = "正在读取应用…"
		}
		c.text(c.box(34, 205, 776, 52), message, 16, p.dim, false)
	}
	firstRow := s.offset == 0 && s.first > 0
	if firstRow {
		c.round(c.box(20, 222, 804, 1), 0, p.line)
	}
	for i, id := range s.visible() {
		row := i / columns
		x, y := 19+(i%columns)*115, 117+row*108
		if firstRow && row > 0 {
			y += 6
		}
		tile := c.box(x+2, y, 110, 102)
		c.bind(tile, "grid", id)
		if s.selected == s.offset*columns+i {
			c.round(tile, 15, p.accent)
		} else if s.hovered.action == "grid" && s.hovered.id == id {
			c.round(tile, 15, p.hover)
		}
		name := s.apps[id].Name
		c.icon(c.box(x+27, y+9, 60, 60), id, name, s.icons[id])
		c.text(c.box(x+3, y+75, 108, 21), name, 13, p.ink, false)
	}
	if m := s.maxOffset(); m > 0 {
		h := max(32, 432*rows/(m+rows))
		c.round(c.box(833, 115+s.offset*(432-h)/m, 6, h), 3, fade(p.dim, 145))
		c.bind(c.box(825, 115, 19, 432), "scroll", "")
	}
}

// 色样仅绘制在设置面板中。棋盘格表示透明，磨砂用带高光的渐变表示。
func (c *canvas) backgroundSwatch(x, y int, style dockStyle, p palette) {
	c.round(c.box(x-1, y-1, 20, 20), 6, fade(p.dim, 90))
	r := c.box(x, y, 18, 18)
	for j := 0; j < r.Dy(); j++ {
		for i := 0; i < r.Dx(); i++ {
			a := roundedAlpha(min(i, r.Dx()-1-i), min(j, r.Dy()-1-j), c.px(5))
			if a == 0 {
				continue
			}
			col := rgb(0xffffff)
			switch style {
			case styleGlass:
				v := (i + j) * 110 / (r.Dx() + r.Dy())
				col = color.RGBA{byte(172 - v), byte(200 - v), byte(229 - v), 255}
			case styleClear:
				if (i*4/r.Dx()+j*4/r.Dy())%2 == 0 {
					col = rgb(0xb9bec8)
				}
			case styleBlack:
				col = rgb(0x000000)
			case styleGray:
				col = rgb(0x333438)
			}
			pt := r.Min.Add(image.Pt(i, j))
			if a < 255 {
				under := c.RGBAAt(pt.X, pt.Y)
				blend := func(fg, bg byte) byte { return byte((int(fg)*a + int(bg)*(255-a)) / 255) }
				col = color.RGBA{blend(col.R, under.R), blend(col.G, under.G), blend(col.B, under.B), 255}
			}
			c.SetRGBA(pt.X, pt.Y, col)
		}
	}
}

func (s *interfaceState) drawBackgroundPicker(y int, p palette) {
	c := &s.panel
	c.round(c.box(56, y, 732, 1), 0, p.line)
	c.text(c.box(56, y+1, 212, 23), "Dock 背景", 16, p.ink, true)
	hint := "选择后立即生效并保存"
	switch s.prefs.Background {
	case styleGlass:
		if !s.blurActive {
			hint = "系统模糊不可用，使用半透明底板"
		}
	case styleClear:
		hint = "隐藏底框，只保留图标和状态点"
	case styleBlack:
		hint = "运行中的应用以白点标记"
	case styleGray:
		hint = "沿用旧版关闭磨砂时的深灰底板"
	}
	c.text(c.box(56, y+23, 213, 19), hint, 13, p.dim, true)
	x := 275
	for _, option := range backgroundOptions {
		w := 54 + 15*len([]rune(option.label))
		r := c.box(x, y+5, w, 34)
		selected := option.style == s.prefs.Background
		fill, edge := p.chip, p.line
		if selected {
			fill, edge = p.accent, rgb(0x2884ee)
		} else if s.hovered.action == "background" && s.hovered.id == string(option.style) {
			fill, edge = p.accent, p.dim
		}
		c.round(r, 10, edge)
		c.round(r.Inset(max(1, c.px(1))), 9, fill)
		c.backgroundSwatch(x+12, y+13, option.style, p)
		c.text(c.box(x+34, y+5, w-42, 34), option.label, 15, p.ink, false)
		c.bind(r, "background", string(option.style))
		x += w + 8
	}
}

func (s *interfaceState) drawOptions(p palette) {
	c := &s.panel
	c.text(c.box(30, 6, 500, 48), "微光 · 偏好设置", 21, p.ink, true)
	c.text(c.box(201, 8, 120, 46), "v0.3.3", 13, p.dim, true)
	button := func(x, y, w int, action, name string, col color.RGBA) {
		r := c.box(x, y, w, 36)
		fill := p.chip
		if s.hovered.action == action {
			fill = p.hover
		}
		c.round(r, 11, fill)
		c.text(r, name, 15, col, false)
		c.bind(r, action, "")
	}
	button(730, 12, 85, "done", "完成", rgb(0x3785ed))
	c.text(c.box(56, 71, 255, 36), "Dock 最大长度", 16, p.ink, true)
	width := "自适应"
	if s.prefs.DockWidth != 0 {
		width = fmt.Sprintf("%d%%", s.prefs.DockWidth)
	}
	button(364, 71, 100, "compact", "自适应", p.ink)
	button(476, 71, 116, "wide", "默认 92%", rgb(0x2884ee))
	button(617, 71, 40, "shorten", "−", p.ink)
	button(747, 71, 40, "lengthen", "+", p.ink)
	c.text(c.box(657, 71, 90, 36), width, 15, p.ink, false)
	c.text(c.box(56, 119, 360, 36), "图标大小", 16, p.ink, true)
	button(617, 119, 40, "smaller", "−", p.ink)
	button(747, 119, 40, "larger", "+", p.ink)
	c.text(c.box(657, 119, 90, 36), fmt.Sprintf("%d px", s.prefs.Size), 15, p.dim, false)
	s.drawBackgroundPicker(159, p)
	c.round(c.box(56, 203, 732, 1), 0, p.line)
	c.text(c.box(56, 204, 220, 23), "顶部状态栏", 16, p.ink, true)
	c.text(c.box(56, 226, 260, 19), "跟随模式仅在微光隐藏任务栏后显示。", 13, p.dim, true)
	for _, opt := range []struct {
		x, w              int
		action, id, label string
		selected          bool
	}{
		{322, 110, "topMode", "auto", "跟随任务栏", s.prefs.TopBar == "auto"},
		{440, 94, "topMode", "always", "始终显示", s.prefs.TopBar == "always"},
		{542, 66, "topMode", "off", "关闭", s.prefs.TopBar == "off"},
		{635, 72, "topStyle", "black", "纯黑", !s.prefs.TopGlass},
		{715, 72, "topStyle", "glass", "磨砂", s.prefs.TopGlass},
	} {
		r := c.box(opt.x, 208, opt.w, 34)
		fill, ink := p.chip, p.ink
		if opt.selected {
			fill, ink = rgb(0x237df4), rgb(0xffffff)
		} else if s.hovered.action == opt.action && s.hovered.id == opt.id {
			fill = p.hover
		}
		c.round(r, 10, fill)
		c.text(r, opt.label, 15, ink, false)
		c.bind(r, opt.action, opt.id)
	}
	c.round(c.box(621, 213, 1, 24), 0, p.line)
	startupHint := "登录当前 Windows 账户时自动启动微光。"
	taskbarHint := "隐藏所有屏幕的任务栏和托盘。移到边缘不会唤出，退出微光时恢复。"
	if s.prefs.AutoHideTaskbar {
		taskbarHint = "可在此关闭，或右击 Dock 选择「恢复原任务栏设置」。退出时自动恢复。"
		if s.restoreHotkey {
			taskbarHint = "按 Ctrl + Alt + Shift + T 恢复系统任务栏和托盘，或在此关闭。"
		}
	}
	if s.startupError != "" {
		startupHint = s.startupError
	}
	for i, item := range []struct {
		key, title, hint string
		checked          bool
	}{
		{"fill", "自动补齐应用", "优先显示任务栏中可识别的应用，再补入本机常用软件。应用较少时底板会缩短。", s.prefs.AutoFill},
		{"zoom", "悬停放大", "图标随鼠标位置平滑放大，移开时逐渐回落。稍作停留可查看应用名。", s.prefs.Zoom},
		{"taskbar", "持续隐藏系统任务栏", taskbarHint, s.prefs.AutoHideTaskbar},
		{"auto", "自动隐藏 Dock", "关闭时 Dock 常驻，最大化窗口停在上方。开启后移到工作区底边唤出。", s.prefs.AutoHide},
		{"startup", "开机自启动", startupHint, s.autostart},
		{"dark", "深色应用面板", "切换启动器和偏好设置的外观。", s.prefs.Dark},
	} {
		y := 247 + 44*i
		c.round(c.box(56, y, 732, 1), 0, p.line)
		c.text(c.box(56, y+1, 620, 23), item.title, 16, p.ink, true)
		c.text(c.box(56, y+23, 650, 19), item.hint, 13, p.dim, true)
		x, bg := 744, rgb(0xa9adb9)
		if item.checked {
			x += 18
			bg = rgb(0x237df4)
		}
		c.round(c.box(741, y+8, 46, 28), 14, bg)
		c.round(c.box(x, y+11, 22, 22), 11, rgb(0xffffff))
		c.bind(c.box(56, y, 732, 44), item.key, "")
	}
	c.round(c.box(56, 511, 732, 1), 0, p.line)
	hotkey := "Ctrl + Alt + 空格"
	if !s.hotkey {
		hotkey = "快捷键已被占用"
	}
	c.text(c.box(193, 527, 457, 36), "打开面板  "+hotkey+"      退出  Ctrl + Alt + Shift + Q", 13, p.dim, false)
	refresh := "刷新应用"
	if s.busy {
		refresh = "刷新中…"
	}
	button(56, 527, 130, "refresh", refresh, p.ink)
	button(657, 527, 130, "quit", "退出微光", rgb(0xe24d59))
}
