//go:build windows

package sysintegration

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func platformName() string { return runtime.GOOS }

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

type platformRegistry struct{}

func hiveKey(hive string) registry.Key {
	if hive == HiveLocalMachine {
		return registry.LOCAL_MACHINE
	}
	return registry.CURRENT_USER
}

func (platformRegistry) ReadDWORD(hive, path, name string) (uint32, bool) {
	key, err := registry.OpenKey(hiveKey(hive), path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return uint32(value), true
}

func (platformRegistry) ReadString(hive, path, name string) (string, bool) {
	key, err := registry.OpenKey(hiveKey(hive), path, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer key.Close()
	value, _, err := key.GetStringValue(name)
	if err != nil {
		return "", false
	}
	return value, true
}

func (platformRegistry) WriteString(hive, path, name, value string) error {
	key, _, err := registry.CreateKey(hiveKey(hive), path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(name, value)
}

func (platformRegistry) WriteDWORD(hive, path, name string, value uint32) error {
	key, _, err := registry.CreateKey(hiveKey(hive), path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetDWordValue(name, value)
}

func (platformRegistry) DeleteValue(hive, path, name string) error {
	key, err := registry.OpenKey(hiveKey(hive), path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(name); err != nil && err != registry.ErrNotExist {
		return err
	}
	return nil
}

// runnerPlatform is referenced by tests to document the platform under test.
const runnerPlatform = "windows"

// processElevated reports whether this process runs with an administrator token.
// A mapped drive created from an elevated token lives in a different logon
// session and is invisible to Explorer running as the normal user, so Mount
// refuses instead of creating a mapping the user cannot see.
func processElevated() bool {
	shell32 := windows.NewLazySystemDLL("shell32.dll")
	proc := shell32.NewProc("IsUserAnAdmin")
	result, _, _ := proc.Call()
	return result != 0
}

// ApplyElevatedWebDAVFix is the entire privileged side of the WebDAV setup.
// It runs only inside the short-lived helper started with the "runas" verb;
// the main Teldrive process never gets an administrator token.
func ApplyElevatedWebDAVFix(ctx context.Context) error {
	if platformName() != "windows" {
		return ErrUnsupported
	}
	if !processElevated() {
		return errors.New("提权修复进程没有获得管理员权限")
	}
	reg := platformRegistry{}
	if err := reg.WriteDWORD(HiveLocalMachine, webClientServicePath, serviceStartName, 2); err != nil {
		return fmt.Errorf("设置 WebClient 启动类型失败: %w", err)
	}
	if err := reg.WriteDWORD(HiveLocalMachine, webClientKeyPath, basicAuthLevelName, basicAuthLevelHTTP); err != nil {
		return fmt.Errorf("设置 WebClient BasicAuthLevel 失败: %w", err)
	}
	if err := reg.WriteDWORD(HiveLocalMachine, webClientKeyPath, fileSizeLimitName, recommendedFileSizeLimit); err != nil {
		return fmt.Errorf("设置 WebClient 文件大小上限失败: %w", err)
	}

	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("连接 Windows 服务管理器失败: %w", err)
	}
	defer manager.Disconnect()
	service, err := manager.OpenService("WebClient")
	if err != nil {
		return fmt.Errorf("打开 WebClient 服务失败: %w", err)
	}
	defer service.Close()

	cfg, err := service.Config()
	if err != nil {
		return fmt.Errorf("读取 WebClient 服务配置失败: %w", err)
	}
	cfg.StartType = mgr.StartAutomatic
	if err := service.UpdateConfig(cfg); err != nil {
		return fmt.Errorf("设置 WebClient 自动启动失败: %w", err)
	}
	status, err := service.Query()
	if err != nil {
		return fmt.Errorf("查询 WebClient 服务状态失败: %w", err)
	}
	if status.State == svc.Running {
		if _, err := service.Control(svc.Stop); err != nil {
			return fmt.Errorf("停止 WebClient 服务失败: %w", err)
		}
		if err := waitServiceState(ctx, service, svc.Stopped, 15*time.Second); err != nil {
			return err
		}
	}
	if err := service.Start(); err != nil {
		// Another agent may have started it between the stop and start calls.
		if current, queryErr := service.Query(); queryErr != nil || current.State != svc.Running {
			return fmt.Errorf("启动 WebClient 服务失败: %w", err)
		}
	}
	return waitServiceState(ctx, service, svc.Running, 15*time.Second)
}

func waitServiceState(ctx context.Context, service *mgr.Service, wanted svc.State, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		status, err := service.Query()
		if err != nil {
			return fmt.Errorf("查询 WebClient 服务状态失败: %w", err)
		}
		if status.State == wanted {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("等待 WebClient 服务进入状态 %d 超时（当前 %d）", wanted, status.State)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       uintptr
}

// runElevatedHelper starts "teldrive.exe elevated-helper webdav-prereq"
// through the UAC "runas" verb and waits for that helper to exit. The helper
// changes HKLM and restarts WebClient, then exits; nothing else runs elevated.
func runElevatedHelper(ctx context.Context, exePath string) (uint32, error) {
	shell32 := windows.NewLazySystemDLL("shell32.dll")
	shellExecuteEx := shell32.NewProc("ShellExecuteExW")
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, err
	}
	file, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return 0, err
	}
	params, err := windows.UTF16PtrFromString("elevated-helper webdav-prereq")
	if err != nil {
		return 0, err
	}
	const (
		seeMaskNoCloseProcess = 0x00000040
		seeMaskNoConsole      = 0x00008000
		swHide                = 0
	)
	info := shellExecuteInfoW{
		fMask:        seeMaskNoCloseProcess | seeMaskNoConsole,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: params,
		nShow:        swHide,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	ok, _, _ := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		callErr := windows.GetLastError()
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return 0, errElevationCancelled
		}
		return 0, fmt.Errorf("ShellExecuteEx(runas): %w", callErr)
	}
	if info.hProcess == 0 {
		return 0, errors.New("提权进程已启动但没有返回进程句柄")
	}
	handle := windows.Handle(info.hProcess)
	defer windows.CloseHandle(handle)
	for {
		event, err := windows.WaitForSingleObject(handle, 200)
		if err != nil {
			return 0, fmt.Errorf("等待提权进程失败: %w", err)
		}
		if event == windows.WAIT_OBJECT_0 {
			break
		}
		if event == uint32(windows.WAIT_TIMEOUT) {
			if ctx.Err() != nil {
				_ = windows.TerminateProcess(handle, 1)
				return 0, ctx.Err()
			}
			continue
		}
		return 0, fmt.Errorf("等待提权进程返回未知事件 %d", event)
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(handle, &exitCode); err != nil {
		return 0, fmt.Errorf("读取提权进程退出码失败: %w", err)
	}
	return exitCode, nil
}
