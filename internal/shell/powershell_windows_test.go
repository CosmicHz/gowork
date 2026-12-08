package shell

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

const workLifecycleDir = "GOWORK_TEST_PS_LIFECYCLE_DIR"
const workReleaseEvent = "GOWORK_TEST_PS_RELEASE_EVENT"
const workGrandchildArg = "--test-wait-for-work-release"
const workTarget = "project [demo]"

func TestPowerShellWorkLifecycle(t *testing.T) {
	for _, shell := range []string{"powershell", "pwsh"} {
		t.Run(shell, func(t *testing.T) {
			exe, err := exec.LookPath(shell)
			if err != nil {
				t.Skipf("未安装 %s", shell)
			}
			t.Run("success_with_live_grandchild", func(t *testing.T) { checkPowerShellWorkLifecycle(t, exe, 0) })
			t.Run("nonzero_keeps_location", func(t *testing.T) { checkPowerShellWorkLifecycle(t, exe, 37) })
		})
	}
}

func checkPowerShellWorkLifecycle(t *testing.T, shellExe string, wantCode int) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, workTarget), 0o700); err != nil {
		t.Fatal(err)
	}
	fake, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	eventName := ""
	var release windows.Handle
	if wantCode == 0 {
		id, err := windows.GenerateGUID()
		if err != nil {
			t.Fatal(err)
		}
		eventName = "Local\\gowork-test-" + id.String()
		release, err = windows.CreateEvent(nil, 1, 0, syscall.StringToUTF16Ptr(eventName))
		if err != nil {
			t.Fatal(err)
		}
		defer windows.CloseHandle(release)
	}

	wantPath := "$start"
	if wantCode == 0 {
		wantPath = "(Join-Path $start " + psQuote(workTarget) + ")"
	}
	// Capture LASTEXITCODE immediately, in the same PowerShell session.
	runner := fmt.Sprintf(`%s
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $env:%s
$start = (Get-Location).Path
$global:LASTEXITCODE = 99
work %d
$actual = $LASTEXITCODE
if ($actual -ne %d) { throw "work exit code: $actual (expected %d)" }
$expected = %s
$cwd = (Get-Location).Path
if ($cwd -ne $expected) { throw "work location: $cwd (expected $expected)" }
exit 0
`, initPowerShell, workLifecycleDir, wantCode, wantCode, wantCode, wantPath)
	path := filepath.Join(dir, "run.ps1")
	if err := os.WriteFile(path, []byte("\ufeff"+runner), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, shellExe, "-NoLogo", "-NoProfile", "-NonInteractive", "-File", path)
	cmd.Env = append(os.Environ(), "GOWORK_BIN="+fake, workLifecycleDir+"="+dir, workReleaseEvent+"="+eventName, "TMP="+dir, "TEMP="+dir)
	// 真文件避免捕获管道继承使外层等待孙进程关闭输出句柄。
	log, err := os.Create(filepath.Join(dir, "powershell.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd.Stdout, cmd.Stderr = log, log
	runErr := cmd.Run()
	timeoutErr := ctx.Err()
	if release != 0 {
		checkWorkGrandchild(t, dir, release, runErr == nil)
	}
	if runErr != nil {
		out, _ := os.ReadFile(log.Name())
		if timeoutErr != nil && release != 0 {
			t.Fatalf("work 未在超时前返回（孙进程要等 work 返回后才放行）：%v\n%s", timeoutErr, out)
		}
		t.Fatalf("执行 work 失败：%v\n%s", runErr, out)
	}
	cwdFile, err := os.ReadFile(filepath.Join(dir, "cwd-file.path"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(string(cwdFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("work 返回后 cwd 临时文件 %q 应已清理：%v", cwdFile, err)
	}
}

func checkWorkGrandchild(t *testing.T, dir string, release windows.Handle, wantAlive bool) {
	t.Helper()
	// 只有 work 返回后才放行；错误路径也放行，防止等待进程树的回归留下孙进程。
	raw, err := os.ReadFile(filepath.Join(dir, "grandchild.pid"))
	if err != nil {
		_ = windows.SetEvent(release)
		if wantAlive {
			t.Errorf("无法取得孙进程 PID：%v", err)
		}
		return
	}
	pid, err := strconv.ParseUint(string(raw), 10, 32)
	if err != nil {
		_ = windows.SetEvent(release)
		t.Errorf("无效的孙进程 PID：%v", err)
		return
	}
	proc, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		_ = windows.SetEvent(release)
		if wantAlive {
			t.Errorf("work 返回时孙进程应仍存活：%v", err)
		}
		return
	}
	defer windows.CloseHandle(proc)
	if wantAlive {
		if state, err := windows.WaitForSingleObject(proc, 0); state != uint32(windows.WAIT_TIMEOUT) || err != nil {
			t.Errorf("work 返回时孙进程应仍存活：state=%d, err=%v", state, err)
		}
	}
	if err := windows.SetEvent(release); err != nil {
		t.Errorf("无法放行孙进程：%v", err)
	}
	if state, err := windows.WaitForSingleObject(proc, 10_000); state != windows.WAIT_OBJECT_0 || err != nil {
		_ = windows.TerminateProcess(proc, 1)
		_, _ = windows.WaitForSingleObject(proc, 5_000)
		t.Errorf("放行后孙进程未退出：state=%d, err=%v", state, err)
	}
}

// 重用 Go 测试可执行文件，避免 cmd.exe 或另一层 PowerShell 参与进程树。
func init() {
	if dir := os.Getenv(workLifecycleDir); dir != "" && len(os.Args) > 1 &&
		(os.Args[1] == workGrandchildArg || strings.HasPrefix(os.Args[1], "--cwd-file=")) {
		os.Exit(runWorkLifecycleHelper(dir))
	}
}

func runWorkLifecycleHelper(dir string) int {
	event := os.Getenv(workReleaseEvent)
	if os.Args[1] == workGrandchildArg {
		release, err := windows.OpenEvent(windows.SYNCHRONIZE, false, syscall.StringToUTF16Ptr(event))
		if err != nil {
			return 1
		}
		defer windows.CloseHandle(release)
		// 独立的硬期限：连测试驱动自身意外结束都不会留下无限等待的进程。
		if state, err := windows.WaitForSingleObject(release, 60_000); state == windows.WAIT_OBJECT_0 && err == nil {
			return 0
		}
		return 1
	}

	cwdFile, ok := strings.CutPrefix(os.Args[1], "--cwd-file=")
	if !ok || len(os.Args) != 4 || os.Args[2] != "--__i-am-a-shell-function" {
		return 1
	}
	code, err := strconv.Atoi(os.Args[3])
	if err != nil {
		return 1
	}
	// 两个分支都写真正有效的目标；失败分支不能仅因为文件为空而没有切目录。
	if os.WriteFile(cwdFile, []byte(workTarget), 0o600) != nil ||
		os.WriteFile(filepath.Join(dir, "cwd-file.path"), []byte(cwdFile), 0o600) != nil {
		return 1
	}
	if event != "" {
		exe, err := os.Executable()
		if err != nil {
			return 1
		}
		cmd := exec.Command(exe, workGrandchildArg)
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS}
		if err := cmd.Start(); err != nil {
			return 1
		}
		pid := strconv.Itoa(cmd.Process.Pid)
		if err := os.WriteFile(filepath.Join(dir, "grandchild.pid"), []byte(pid), 0o600); err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return 1
		}
		_ = cmd.Process.Release()
	}
	return code
}
