// 在当前用户的 Windows 登录启动项中登记常驻副本，只响应用户的显式开关操作。
package main

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	startupKey  = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupName = "LumaDock"
)

// 注册表是开关的唯一依据，避免配置文件覆盖用户在系统中删除启动项的操作。
func readStartup() (bool, string) {
	key, err := registry.OpenKey(registry.CURRENT_USER, startupKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, ""
	}
	if err != nil {
		return false, "无法读取当前用户的启动项。"
	}
	defer key.Close()
	cmd, _, err := key.GetStringValue(startupName)
	if errors.Is(err, registry.ErrNotExist) {
		return false, ""
	}
	exe, exeErr := os.Executable()
	if err != nil || exeErr != nil || !strings.EqualFold(cmd, `"`+exe+`"`) {
		return false, "已存在其他同名启动项，未对其进行修改。"
	}
	return true, ""
}

func writeStartup(enable bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, startupKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	cmd := `"` + exe + `"`
	old, _, err := key.GetStringValue(startupName)
	if errors.Is(err, registry.ErrNotExist) {
		if !enable {
			return nil
		}
		return key.SetStringValue(startupName, cmd)
	}
	if err != nil {
		return err
	}
	if !strings.EqualFold(cmd, old) {
		return errors.New("同名启动项已存在")
	}
	if !enable {
		return key.DeleteValue(startupName)
	}
	return nil
}

func (d *desktop) changeStartup() {
	want := !d.autostart
	err := writeStartup(want)
	d.autostart, d.startupError = readStartup()
	if (err != nil || d.autostart != want) && d.startupError == "" {
		d.startupError = "无法更改启动项，请检查 Windows 启动应用设置。"
	}
	d.invalidate()
}
