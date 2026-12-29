// 记录微光接管的任务栏状态，关闭选项或退出时只撤销微光做过的更改。
package main

import (
	"errors"
	"os"
)

const autoHideFlag = 1 // ABS_AUTOHIDE

type taskbarSession struct {
	marker string
	read   func() (uintptr, error)
	write  func(uintptr) error
}

func (t taskbarSession) apply(enable bool) error {
	// 持久化首次接管前的状态。资源管理器重启后重新应用设置时，不能覆盖最初的选择。
	data, err := os.ReadFile(t.marker)
	owned := err == nil
	if !owned && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	const visible = "restore-visible\n"
	const automatic = "restore-auto\n"
	if owned && string(data) != visible && string(data) != automatic {
		return errors.New("无法识别原任务栏设置")
	}
	if !enable && !owned {
		return nil
	}
	state, err := t.read()
	if err != nil {
		return err
	}
	if !owned {
		original := visible
		if state&autoHideFlag != 0 {
			original = automatic
		}
		if err := os.WriteFile(t.marker, []byte(original), 0600); err != nil {
			return err
		}
	}
	desired := state &^ autoHideFlag
	if enable || string(data) == automatic {
		desired |= autoHideFlag
	}
	if state != desired {
		if err := t.write(desired); err != nil {
			return err
		}
	}
	if !enable {
		return os.Remove(t.marker)
	}
	return nil
}
