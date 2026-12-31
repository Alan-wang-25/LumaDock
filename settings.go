// 管理本地偏好、顶部状态栏与 Dock 背景，兼容旧版配置并原子保存。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

const maxPins = 32

type dockStyle string

const (
	styleGlass dockStyle = "glass"
	styleClear dockStyle = "transparent"
	styleWhite dockStyle = "white"
	styleBlack dockStyle = "black"
	styleGray  dockStyle = "gray"
)

var backgroundOptions = [...]struct {
	style dockStyle
	label string
}{
	{styleGlass, "磨砂玻璃"},
	{styleClear, "纯透明"},
	{styleWhite, "纯白"},
	{styleBlack, "纯黑"},
	{styleGray, "经典灰"},
}

func (style dockStyle) valid() bool {
	for _, option := range backgroundOptions {
		if option.style == style {
			return true
		}
	}
	return false
}

type preferences struct {
	Pins            []string
	Excluded        []string
	AutoFill        bool
	Size            int
	DockWidth       int
	Background      dockStyle
	Dark            bool
	Zoom            bool
	AutoHide        bool
	AutoHideTaskbar bool
	TopBar          string
	TopGlass        bool
	HideBattery     bool
}

func (p preferences) showTopBar(taskbarHidden bool) bool {
	return p.TopBar == "always" || p.TopBar == "auto" && taskbarHidden
}

func readPrefs(path string) preferences {
	defaults := preferences{Size: 58, DockWidth: 92, Background: styleGlass, Zoom: true, AutoFill: true, TopBar: "auto"}
	data, err := os.ReadFile(path)
	p := defaults
	// 单独解析背景，未知样式或类型错误不影响用户的固定项和其他设置。
	saved := struct {
		*preferences
		Frost      bool
		Background json.RawMessage
	}{preferences: &p, Frost: true}
	if err != nil || json.Unmarshal(data, &saved) != nil || !p.valid() {
		return defaults
	}
	if p.TopBar != "always" && p.TopBar != "off" {
		p.TopBar = "auto"
	}
	if saved.Background == nil {
		if !saved.Frost {
			p.Background = styleGray
		}
	} else if json.Unmarshal(saved.Background, &p.Background) != nil || !p.Background.valid() {
		p.Background = styleGlass
	}
	return p
}

func (p preferences) valid() bool {
	if !p.Background.valid() {
		return false
	}
	if p.DockWidth != 0 && (p.DockWidth < 50 || p.DockWidth > 96) {
		return false
	}
	if p.Size < 36 || p.Size > 72 || len(p.Pins) > maxPins {
		return false
	}
	seen := map[string]bool{}
	for _, ids := range [][]string{p.Pins, p.Excluded} {
		for _, id := range ids {
			if id == "" || len(id) > 256 || seen[id] {
				return false
			}
			seen[id] = true
		}
	}
	return true
}

// 只持久化固定项与主动移除的应用，自动补齐的部分随屏幕和应用目录变化。
func (p *preferences) editPin(id, before string, remove bool) bool {
	if fixed(id) || id == "" {
		return false
	}
	if !remove && len(p.Pins) >= maxPins && !slices.Contains(p.Pins, id) {
		return false
	}
	if id == before && !slices.Contains(p.Pins, id) {
		before = ""
	}
	p.Pins = ordered(p.Pins, id, before, remove)
	if remove {
		if !slices.Contains(p.Excluded, id) {
			p.Excluded = append(p.Excluded, id)
		}
	} else if i := slices.Index(p.Excluded, id); i >= 0 {
		p.Excluded = slices.Delete(p.Excluded, i, i+1)
	}
	return true
}

func (p preferences) save(path string) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), "prefs-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}
