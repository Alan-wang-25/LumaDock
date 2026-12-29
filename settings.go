// 管理本地偏好、固定项顺序和图标尺寸，避免写入未完成的配置。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

const maxPins = 32

type preferences struct {
	Pins            []string
	Excluded        []string
	AutoFill        bool
	Size            int
	DockWidth       int
	Frost           bool
	Dark            bool
	Zoom            bool
	AutoHide        bool
	AutoHideTaskbar bool
}

func readPrefs(path string) preferences {
	defaults := preferences{Size: 58, DockWidth: 92, Frost: true, Zoom: true, AutoFill: true}
	data, err := os.ReadFile(path)
	p := defaults
	if err != nil || json.Unmarshal(data, &p) != nil || !p.valid() {
		return defaults
	}
	return p
}

func (p preferences) valid() bool {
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
