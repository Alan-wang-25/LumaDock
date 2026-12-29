// 计算悬浮栏的图标位置、放大效果、标签和点击区域。
package main

import (
	"image"
	"unicode/utf8"
)

type interfaceState struct {
	prefs                                       preferences
	all                                         []application
	apps                                        map[string]application
	icons                                       map[string]*image.RGBA
	pins, suggestions, autoIDs, results         []string
	query                                       string
	notice                                      string
	group, first, selected, offset              int
	panelOpen, options, collapsed, hotkey, busy bool
	hovered, pressed                            target
	dragging                                    bool
	dropID                                      string
	dock, panel                                 canvas
	plate                                       image.Rectangle
	blurActive                                  bool
	size                                        int
	motion                                      dockMotion
	backing                                     dockBackground
	rest                                        [maxPins + 4]dockSprite
}

func (s *interfaceState) syncPins() {
	s.pins = nil
	for _, id := range s.prefs.Pins {
		if _, ok := s.apps[id]; ok && !fixed(id) {
			s.pins = append(s.pins, id)
		}
	}
	s.suggestions = recommendations(s.all, s.prefs)
	s.filter()
}

func (s *interfaceState) filter() {
	s.results, s.first = filterApps(s.all, s.pins, categories[s.group], s.query, 7)
	s.offset = 0
	s.selected = -1
}

func (s *interfaceState) dockIDs() []string {
	ids := append([]string{"files", "launcher"}, s.pins...)
	ids = append(ids, s.autoIDs...)
	return append(ids, "downloads", "trash")
}

// 以图标尺寸决定间距，两端各留一格间距，组与组之间另留分隔线的位置。
func naturalWidth(count, size int, grouped bool) int {
	gap := (size*28 + 50) / 100
	width := count*(size+gap) + gap + size/3
	if grouped {
		width += size / 2
	}
	return width
}

// 长度设置只约束上限。先按首选图标大小选取自动项，固定项单独放不下时才缩小。
func (s *interfaceState) fitDock(screen int) int {
	limit := screen - 24
	if s.prefs.DockWidth != 0 {
		limit = min(limit, screen*s.prefs.DockWidth/100)
	}
	limit = max(100, limit)
	s.size = s.prefs.Size
	count := len(s.pins) + 4
	n := 0
	if s.prefs.AutoFill {
		for n < len(s.suggestions) && n+len(s.pins) < maxPins {
			if naturalWidth(count+n+1, s.size, true) > limit {
				break
			}
			n++
		}
	}
	s.autoIDs = s.suggestions[:n]
	for s.size > 1 && naturalWidth(count+n, s.size, n > 0) > limit {
		s.size--
	}
	return naturalWidth(count+n, s.size, n > 0)
}

func (s *interfaceState) drawDock(width int, scale float64) {
	c := &s.dock
	screen := int(float64(width) / scale)
	bar := s.fitDock(screen)
	size := s.size
	w := min(screen, bar+max(76, size+10))
	h := size*3/2 + 84
	if s.collapsed {
		s.resetHover()
		s.plate = image.Rectangle{}
		c.start(min(160, screen), 17, scale)
		c.round(c.box(8, 7, min(144, screen-16), 5), 3, fade(rgb(0xffffff), 238))
		return
	}
	ids := s.dockIDs()
	clear(s.rest[len(ids):])
	if c.scale != scale || len(c.targets) != len(ids) || s.dragging {
		s.resetHover()
	}
	c.start(w, h, scale)
	x := (w - bar) / 2
	y := h - 38 - size
	plate := c.box(x, y, bar, size+28)
	if plate != s.plate {
		s.resetHover()
	}
	s.plate = plate
	s.backing.paint(c, s.plate, s.prefs.Frost, s.blurActive)
	gap := (size*28 + 50) / 100
	firstAuto := 2 + len(s.pins)
	var positions [maxPins + 4]int
	for i := range ids {
		positions[i] = x + gap + i*(size+gap)
		if len(s.autoIDs) > 0 && i >= firstAuto {
			positions[i] += size / 2
		}
		if i >= len(ids)-2 {
			positions[i] += size / 3
		}
	}
	labelX := -1
	left := x + 1
	prevRight := 0
	for i, id := range ids {
		x = positions[i]
		item := &s.motion.items[i]
		item.base = c.box(x, y+13, size, size)
		icon := item.box()
		if s.motion.label == id {
			labelX = x + size/2
		}
		if id == "downloads" || i == firstAuto && len(s.autoIDs) > 0 {
			mid := (prevRight + icon.Min.X) / 2
			line := image.Rect(mid, c.px(y+10), mid+c.px(1), c.px(y+size+18))
			c.round(line, 0, fade(rgb(0x050507), 175))
			c.round(line.Add(image.Pt(c.px(1), 0)), 0, fade(rgb(0xffffff), 41))
		}
		prevRight = icon.Max.X
		name := s.apps[id].Name
		if icon == item.base && s.icons[id] != nil {
			s.rest[i].paint(c, icon, id, s.icons[id])
		} else {
			c.icon(icon, id, name, s.icons[id])
		}
		right := (w-bar)/2 + bar - 1
		if i+1 < len(ids) {
			right = (x + size + positions[i+1]) / 2
		}
		c.bind(c.box(left, y+1, right-left, size+26), "dock", id)
		if id == "launcher" && s.panelOpen {
			dot := c.box(x+size/2-2, y+size+18, 5, 5)
			c.round(dot.Add(image.Pt((icon.Min.X+icon.Max.X-item.base.Min.X-item.base.Max.X)/2, 0)), 3, rgb(0xffffff))
		}
		if s.dragging && s.dropID == id {
			c.round(c.box(left-1, y+13, 3, size), 1, rgb(0xffffff))
		}
		left = right
	}
	if s.notice != "" {
		tw := min(w-6, utf8.RuneCountInString(s.notice)*14+32)
		tip := c.box((w-tw)/2, 4, tw, 31)
		c.round(tip, 10, rgb(0x21283b))
		c.text(tip.Inset(c.px(4)), s.notice, 13, rgb(0xffffff), false)
	} else if labelX >= 0 && !s.dragging {
		name := s.apps[s.motion.label].Name
		tw := min(w-6, 276, utf8.RuneCountInString(name)*13+24)
		tx := max(3, min(w-tw-3, labelX-tw/2))
		ty := y - 37
		if s.prefs.Zoom {
			ty -= size * 36 / 100
		}
		tip := c.box(tx, ty, tw, 29)
		c.round(tip, 9, rgb(0xf9faff))
		c.text(tip.Inset(c.px(4)), name, 13, rgb(0x202431), false)
	}
}
