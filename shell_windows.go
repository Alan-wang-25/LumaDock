// 通过 Windows Shell 枚举应用、读取原生图标，并按系统项目标识启动应用。
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	shell      = windows.NewLazySystemDLL("shell32.dll")
	knownItem  = shell.NewProc("SHGetKnownFolderItem")
	idListItem = shell.NewProc("SHCreateItemFromIDList")
	parseItem  = shell.NewProc("SHCreateItemFromParsingName")
	getIDList  = shell.NewProc("SHGetIDListFromObject")
	idListSize = shell.NewProc("ILGetSize")
	executeEx  = shell.NewProc("ShellExecuteExW")
	iidItem    = guid("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
	iidItem2   = guid("{7E9FB0D3-919F-4307-AB2E-9B1860310C93}")
	appIDKey   = propertyKey{guid("{9F4C2855-9F79-4B39-A8D0-E1D42DE1D5F3}"), 5}
	linkKey    = propertyKey{guid("{B9B4B3FC-2B51-4A42-B5D8-324146AFCF25}"), 2}
	bhidEnum   = guid("{94F60519-2850-4924-AA5A-D15E84868039}")
	iidEnum    = guid("{70629033-E363-4A28-A567-0DB78006E6D7}")
	iidImage   = guid("{BCC18B79-BA16-442F-80C4-8A59C30C463B}")
)

func guid(value string) windows.GUID {
	id, err := windows.GUIDFromString(value)
	if err != nil {
		panic(err)
	}
	return id
}

func wide(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

// 只调用 IUnknown、IShellItem、IEnumShellItems 和 IShellItemImageFactory 的前几个方法。
type shellObject struct{ methods *[6]uintptr }

func (s *shellObject) release() {
	syscall.SyscallN(s.methods[2], uintptr(unsafe.Pointer(s)))
}

func (s *shellObject) name(kind uintptr) string {
	var p *uint16
	hr, _, _ := syscall.SyscallN(s.methods[5], uintptr(unsafe.Pointer(s)), kind, uintptr(unsafe.Pointer(&p)))
	if int32(hr) < 0 || p == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p)
}

type propertyKey struct {
	format windows.GUID
	id     uint32
}

type shellItem2 struct{ methods *[18]uintptr }

// IShellItem2.GetString 只用于识别运行中的应用，不改变原有快捷方式的启动方式和固定项 ID。
func (s *shellObject) identity() (model, path string) {
	var item *shellItem2
	hr, _, _ := syscall.SyscallN(s.methods[0], uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&iidItem2)), uintptr(unsafe.Pointer(&item)))
	if int32(hr) < 0 || item == nil {
		return "", ""
	}
	defer syscall.SyscallN(item.methods[2], uintptr(unsafe.Pointer(item)))
	get := func(key *propertyKey) string {
		var p *uint16
		hr, _, _ := syscall.SyscallN(item.methods[17], uintptr(unsafe.Pointer(item)), uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&p)))
		if int32(hr) < 0 || p == nil {
			return ""
		}
		defer windows.CoTaskMemFree(unsafe.Pointer(p))
		return windows.UTF16PtrToString(p)
	}
	return get(&appIDKey), get(&linkKey)
}

// 复制绝对 PIDL 后即可在界面线程启动，不跨线程传递 COM 接口。
func (s *shellObject) pidl() []byte {
	var p *byte
	hr, _, _ := getIDList.Call(uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&p)))
	if int32(hr) < 0 || p == nil {
		return nil
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	n, _, _ := idListSize.Call(uintptr(unsafe.Pointer(p)))
	if n < 3 || n > 1<<20 {
		return nil
	}
	return bytes.Clone(unsafe.Slice(p, n))
}

func (a application) icon() *image.RGBA {
	var s *shellObject
	var result uintptr
	if len(a.pidl) > 0 {
		result, _, _ = idListItem.Call(uintptr(unsafe.Pointer(&a.pidl[0])), uintptr(unsafe.Pointer(&iidItem)), uintptr(unsafe.Pointer(&s)))
	} else if filepath.IsAbs(a.targetPath) && strings.EqualFold(filepath.Ext(a.targetPath), ".exe") && !strings.HasPrefix(a.targetPath, `\\`) {
		result, _, _ = parseItem.Call(uintptr(unsafe.Pointer(wide(a.targetPath))), 0, uintptr(unsafe.Pointer(&iidItem)), uintptr(unsafe.Pointer(&s)))
	} else {
		return nil
	}
	if int32(result) < 0 || s == nil {
		return nil
	}
	defer s.release()

	var factory *shellObject
	hr, _, _ := syscall.SyscallN(s.methods[0], uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(&iidImage)), uintptr(unsafe.Pointer(&factory)))
	if int32(hr) < 0 || factory == nil {
		return nil
	}
	defer factory.release()

	// x64 和 ARM64 均将 8 字节 SIZE 按值传递。SIIGBF_ICONONLY 不生成文件预览。
	var bmp win.HBITMAP
	hr, _, _ = syscall.SyscallN(factory.methods[3], uintptr(unsafe.Pointer(factory)), 96|96<<32, 4, uintptr(unsafe.Pointer(&bmp)))
	if int32(hr) < 0 || bmp == 0 {
		return nil
	}
	defer win.DeleteObject(win.HGDIOBJ(bmp))
	var info win.BITMAP
	if win.GetObject(win.HGDIOBJ(bmp), unsafe.Sizeof(info), unsafe.Pointer(&info)) == 0 {
		return nil
	}
	w, h := info.BmWidth, info.BmHeight
	if w < 1 || h < 1 || w > 192 || h > 192 {
		return nil
	}
	dc := win.GetDC(0)
	defer win.ReleaseDC(0, dc)
	var dib win.BITMAPINFO
	dib.BmiHeader = win.BITMAPINFOHEADER{
		BiSize: uint32(unsafe.Sizeof(dib.BmiHeader)), BiWidth: w, BiHeight: -h, BiPlanes: 1, BiBitCount: 32,
	}
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	pix := img.Pix
	if win.GetDIBits(dc, bmp, 0, uint32(h), &pix[0], &dib, win.DIB_RGB_COLORS) != h {
		return nil
	}
	normalizeShellBGRA(pix)
	return img
}

type executeInfo struct {
	Size, Mask                        uint32
	Owner                             win.HWND
	Verb, File, Parameters, Directory *uint16
	Show                              int32
	Instance                          win.HINSTANCE
	IDList                            *byte
	Class                             *uint16
	ClassKey                          uintptr
	HotKey                            uint32
	Icon, Process                     uintptr
}

func (app application) launch(owner win.HWND) (uint32, bool) {
	if len(app.pidl) == 0 {
		return 0, app.path != "" && windows.ShellExecute(windows.Handle(owner), nil, wide(app.path), nil, nil, win.SW_SHOWNORMAL) == nil
	}
	// SEE_MASK_NOASYNC 等待交接，SEE_MASK_NOCLOSEPROCESS 在 Shell 可提供时获取新进程 ID。
	ex := executeInfo{Mask: 0xC | 0x100 | 0x40, Owner: owner, IDList: &app.pidl[0], Show: win.SW_SHOWNORMAL}
	ex.Size = uint32(unsafe.Sizeof(ex))
	ok, _, _ := executeEx.Call(uintptr(unsafe.Pointer(&ex)))
	runtime.KeepAlive(app)
	if ok != 0 && ex.Process != 0 {
		handle := windows.Handle(ex.Process)
		defer windows.CloseHandle(handle)
		pid, _ := windows.GetProcessId(handle)
		return pid, true
	}
	return 0, ok != 0
}

func builtins() []application {
	downloads, _ := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	dir, _ := windows.GetWindowsDirectory()
	return []application{
		{ID: "files", Name: "文件资源管理器", path: filepath.Join(dir, "explorer.exe")},
		{ID: "downloads", Name: "下载", path: downloads},
		{ID: "trash", Name: "回收站", path: "shell:RecycleBinFolder"},
		{ID: "settings", Name: "设置", path: "ms-settings:"},
	}
}

// 优先使用 AppsFolder，它包含商店应用，也遵循系统对开始菜单快捷方式的去重。
func enumApps(accept func(*shellObject)) {
	var folder, items *shellObject
	hr, _, _ := knownItem.Call(uintptr(unsafe.Pointer(windows.FOLDERID_AppsFolder)), 0, 0,
		uintptr(unsafe.Pointer(&iidItem)), uintptr(unsafe.Pointer(&folder)))
	if int32(hr) < 0 || folder == nil {
		return
	}
	defer folder.release()
	hr, _, _ = syscall.SyscallN(folder.methods[3], uintptr(unsafe.Pointer(folder)), 0, uintptr(unsafe.Pointer(&bhidEnum)),
		uintptr(unsafe.Pointer(&iidEnum)), uintptr(unsafe.Pointer(&items)))
	if int32(hr) < 0 || items == nil {
		return
	}
	defer items.release()
	for {
		var item *shellObject
		var fetched uint32
		hr, _, _ = syscall.SyscallN(items.methods[3], uintptr(unsafe.Pointer(items)), 1,
			uintptr(unsafe.Pointer(&item)), uintptr(unsafe.Pointer(&fetched)))
		if hr != 0 || fetched != 1 || item == nil {
			break
		}
		accept(item)
	}
}

// Windows 应用目录不可用时，回退到当前用户和公共开始菜单下的程序快捷方式。
func enumLinks(accept func(*shellObject)) {
	for _, f := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms} {
		root, err := windows.KnownFolderPath(f, 0)
		if err != nil {
			continue
		}
		filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.EqualFold(filepath.Ext(path), ".lnk") {
				return nil
			}
			var item *shellObject
			hr, _, _ := parseItem.Call(uintptr(unsafe.Pointer(wide(path))), 0,
				uintptr(unsafe.Pointer(&iidItem)), uintptr(unsafe.Pointer(&item)))
			if int32(hr) >= 0 && item != nil {
				accept(item)
			}
			return nil
		})
	}
}

// 只用任务栏快捷方式的显示名称匹配已有应用，不执行快捷方式或更改系统固定项。
func taskbarNames() map[string]bool {
	names := make(map[string]bool)
	root, err := windows.KnownFolderPath(windows.FOLDERID_UserPinned, 0)
	if err != nil {
		return names
	}
	entries, _ := os.ReadDir(filepath.Join(root, "TaskBar"))
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(name), ".lnk") {
			names[appKey(strings.TrimSuffix(name, filepath.Ext(name)))] = true
		}
	}
	return names
}

func scanApps() []application {
	apps := builtins()
	seen := make(map[string]bool)
	accept := func(item *shellObject) {
		name := strings.TrimSpace(item.name(0))
		key := item.name(0x80028000) // SIGDN_DESKTOPABSOLUTEPARSING
		if key == "" {
			key = item.name(0x80018001)
		}
		if key == "" {
			key = name
		}
		id := fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
		pidl := item.pidl()
		switch strings.ToLower(name) {
		case "", "设置", "settings", "文件资源管理器", "file explorer":
			item.release()
			return
		}
		if len(pidl) == 0 || seen[id] {
			item.release()
			return
		}
		model, path := item.identity()
		if model == "" && strings.Contains(key, "!") {
			model = filepath.Base(key)
		}
		if path == "" && strings.EqualFold(filepath.Ext(key), ".exe") {
			path = key
		}
		apps = append(apps, application{ID: id, Name: name, pidl: pidl, modelID: model, targetPath: path})
		seen[id] = true
		item.release()
	}
	enumApps(accept)
	if len(seen) == 0 {
		enumLinks(accept)
	}
	pinned := taskbarNames()
	for i := range apps {
		apps[i].group = category(apps[i].Name)
		apps[i].onTaskbar = pinned[appKey(apps[i].Name)]
	}
	slices.SortStableFunc(apps, func(a, b application) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return apps
}
