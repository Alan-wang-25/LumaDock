// 整理右键菜单的窗口标题、当前窗口勾选和最小化标记，选择时按句柄定位。
package main

import (
	"fmt"
	"slices"
	"strings"
)

// 新最小化的窗口排在前面。只改变标题或枚举顺序时，左键还原的目标保持不变。
func orderMinimized(group, previous []appWindow) {
	if len(group) < 2 || len(previous) == 0 {
		return
	}
	type identity struct {
		handle uintptr
		pid    uint32
	}
	order := make(map[identity]int, len(previous))
	for i, w := range previous {
		order[identity{w.handle, w.pid}] = i + 1
	}
	slices.SortStableFunc(group, func(a, b appWindow) int {
		return order[identity{a.handle, a.pid}] - order[identity{b.handle, b.pid}]
	})
}

func (s *interfaceState) windowsForMenu(id string) []appWindow {
	if group, ok := s.activity.minGroups[id]; ok {
		return group
	}
	return s.activity.groups[s.iconID(id)]
}

type windowChoice struct {
	name    string
	window  appWindow
	checked bool
}

func menuText(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > 64 {
		text = string(r[:45]) + "…" + string(r[len(r)-16:])
	}
	return strings.ReplaceAll(text, "&", "&&")
}

func windowChoices(app string, group []appWindow, foreground uintptr) []windowChoice {
	choices := make([]windowChoice, 0, len(group))
	counts := map[string]int{}
	for _, w := range group {
		label := menuText(w.title)
		if label == "" {
			label = menuText(app)
		}
		if label == "" {
			label = "未命名窗口"
		}
		counts[label]++
		choices = append(choices, windowChoice{name: label, window: w, checked: !w.minimized && w.handle == foreground})
	}
	// 重名窗口分别编号，截短后看起来相同的长标题也能区分。
	seen := map[string]int{}
	for i := range choices {
		c := &choices[i]
		if counts[c.name] > 1 {
			seen[c.name]++
			c.name += fmt.Sprintf("  ·  %d", seen[c.name])
		}
		if c.window.minimized {
			c.name += "（已最小化）"
		}
	}
	return choices
}
