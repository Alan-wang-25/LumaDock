// 原子更新用户目录中的运行副本，释放下载和解压路径，避免重复复制同一版本。
package main

import (
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"time"
)

// 即使某项系统清理遇到无响应的 Explorer，也能在期限内结束等待。
func finishWithin(limit time.Duration, jobs ...func()) {
	done := make(chan struct{}, len(jobs))
	timer := time.NewTimer(limit)
	defer timer.Stop()
	for _, job := range jobs {
		go func() { job(); done <- struct{}{} }()
	}
	for range jobs {
		select {
		case <-done:
		case <-timer.C:
			return
		}
	}
}

func digest(path string) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	h.Sum(sum[:0])
	return sum, err
}

func prepareRuntime(source, target string) error {
	want, err := digest(source)
	if err != nil {
		return err
	}
	if have, err := digest(target); err == nil && have == want {
		return nil
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(target), "LumaDock-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(out.Name(), target)
}
