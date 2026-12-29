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
	// 只有原本常驻的任务栏需要恢复。异常退出留下的标记可供下次启动使用。
	_, err := os.Stat(t.marker)
	owned := err == nil
	if !owned && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !enable && !owned {
		return nil
	}
	state, err := t.read()
	if err != nil {
		return err
	}
	if enable && state&autoHideFlag == 0 {
		if !owned {
			if err := os.WriteFile(t.marker, []byte("restore-visible\n"), 0600); err != nil {
				return err
			}
		}
		if err := t.write(state | autoHideFlag); err != nil {
			return err
		}
	}
	if !enable {
		if state&autoHideFlag != 0 {
			if err := t.write(state &^ autoHideFlag); err != nil {
				return err
			}
		}
		return os.Remove(t.marker)
	}
	return nil
}
