// 从项目根目录执行 go run ./scripts，交叉编译两个 Windows 版本并打包中英文说明与许可文件。
package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func run(env []string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), env...)
	return cmd.Run()
}

func build(arch, name string) error {
	// 只清理本次独占创建的资源文件，避免覆盖已有工作。
	resource := "rsrc_windows_" + arch + ".syso"
	file, err := os.OpenFile(resource, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	file.Close()
	defer os.Remove(resource)
	if err := run(nil, "run", "github.com/akavel/rsrc@v0.10.2", "-arch", arch,
		"-manifest", "assets/app.manifest", "-ico", "assets/luma.ico", "-o", resource); err != nil {
		return err
	}

	base := filepath.Join("dist", "LumaDock-"+name)
	env := []string{"CGO_ENABLED=0", "GOOS=windows", "GOARCH=" + arch}
	if err := run(env, "build", "-trimpath", "-buildvcs=false", "-ldflags=-s -w -H=windowsgui", "-o", base+".exe", "."); err != nil {
		return err
	}
	out, err := os.Create(base + ".zip")
	if err != nil {
		return err
	}
	defer out.Close()
	z := zip.NewWriter(out)
	for _, path := range []string{base + ".exe", "docs/使用说明.md", "docs/UserGuide.en.md", "LICENSE", "docs/ThirdPartyNotices.txt"} {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		filename := filepath.Base(path)
		switch filename {
		case "LICENSE":
			filename = "LICENSE.txt"
		case "使用说明.md":
			filename = "README.txt"
		case "UserGuide.en.md":
			filename = "README.en.txt"
		}
		if filepath.Ext(path) == ".md" {
			text := strings.ReplaceAll(string(data), "\r\n", "\n")
			data = []byte("\ufeff" + strings.ReplaceAll(text, "\n", "\r\n"))
		}
		entry, err := z.Create(filename)
		if err != nil {
			return err
		}
		if _, err = entry.Write(data); err != nil {
			return err
		}
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	return nil
}

func main() {
	if err := os.MkdirAll("dist", 0755); err != nil {
		panic(err)
	}
	if err := build("amd64", "x64"); err != nil {
		panic(err)
	}
	if err := build("arm64", "arm64"); err != nil {
		panic(err)
	}
	var sums string
	for _, file := range []string{"LumaDock-x64.zip", "LumaDock-arm64.zip", "LumaDock-x64.exe", "LumaDock-arm64.exe"} {
		data, err := os.ReadFile(filepath.Join("dist", file))
		if err != nil {
			panic(err)
		}
		sums += fmt.Sprintf("%x  %s\n", sha256.Sum256(data), file)
	}
	if err := os.WriteFile("dist/SHA256SUMS.txt", []byte(sums), 0644); err != nil {
		panic(err)
	}
	fmt.Print(sums)
}
