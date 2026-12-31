package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gowork/internal/config"
	"gowork/internal/console"
)

func TestWorkspaceRegistryHandlerBatchAndPath(t *testing.T) {
	isolateConfigDir(t)
	one, two := t.TempDir(), t.TempDir()
	var out bytes.Buffer
	con := console.NewWith(&out, io.Discard, false, false)
	if err := workspaceSubcommand([]string{"add", one, "--as", "开发 空间", two}, con); err != nil {
		t.Fatal(err)
	}
	r, err := config.LoadRegistry()
	if err != nil || len(r.Workspaces) != 2 {
		t.Fatalf("批量登记失败：%#v, %v", r, err)
	}
	out.Reset()
	if err := workspaceSubcommand([]string{"path", "开发 空间"}, con); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != filepath.Clean(one) {
		t.Fatalf("path 输出 = %q，想要 %q", got, filepath.Clean(one))
	}
	out.Reset()
	if err := workspaceSubcommand(nil, con); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "主工作区：") || !strings.Contains(out.String(), "附加工作区 开发 空间：") || strings.Contains(out.String(), "main：") {
		t.Fatalf("list 未明确显示登记来源：%q", out.String())
	}
}

func TestRegistryHandlerBatchConflictAndInvalidName(t *testing.T) {
	isolateConfigDir(t)
	dir := t.TempDir()
	con := console.NewWith(io.Discard, io.Discard, false, false)
	if err := workspaceSubcommand([]string{"add", dir, "--as", "已有"}, con); err != nil {
		t.Fatal(err)
	}
	if err := workspaceSubcommand([]string{"add", t.TempDir(), "--as", "新", t.TempDir(), "--as", "已有"}, con); err == nil {
		t.Fatal("存量冲突应失败")
	}
	if err := workspaceSubcommand([]string{"add", t.TempDir(), "--as", "坏/名"}, con); err == nil {
		t.Fatal("带分隔符的名称应失败")
	}
	r, err := config.LoadRegistry()
	if err != nil || len(r.Workspaces) != 1 {
		t.Fatalf("失败批次不应写入：%#v, %v", r, err)
	}
	if err := workspaceSubcommand([]string{"add", t.TempDir(), "--as", "main"}, con); err == nil {
		t.Fatal("保留名应失败")
	}
}

func TestProjectRegistryRemoveAllKeepsDirectory(t *testing.T) {
	isolateConfigDir(t)
	dir := t.TempDir()
	con := console.NewWith(io.Discard, io.Discard, false, false)
	if err := projectSubcommand([]string{"add", "--", dir, "--as"}, con); err == nil {
		t.Fatal("-- 后参数都应按字面路径解析")
	}
	if err := projectSubcommand([]string{"add", "--", dir}, con); err != nil {
		t.Fatal(err)
	}
	if err := projectSubcommand([]string{"remove", "unknown", "-y"}, con); err == nil {
		t.Fatal("未知名称应失败")
	}
	if err := projectSubcommand([]string{"remove", "--all", "-y"}, con); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("remove --all 删除了真实目录：%v", err)
	}
	r, err := config.LoadRegistry()
	if err != nil || len(r.Projects) != 0 {
		t.Fatalf("项目登记未清空：%#v, %v", r, err)
	}
}

func TestRegistryRemoveAllEmptyDoesNotNeedTerminal(t *testing.T) {
	isolateConfigDir(t)
	var out bytes.Buffer
	con := console.NewWith(&out, io.Discard, false, false)
	if err := projectSubcommand([]string{"remove", "--all"}, con); err != nil {
		t.Fatalf("空登记不应要求终端确认：%v", err)
	}
	if !strings.Contains(out.String(), "没有登记") {
		t.Fatalf("空登记输出 = %q", out.String())
	}
}

func TestRegistryPathIsExactAndUsesExitCodeOne(t *testing.T) {
	isolateConfigDir(t)
	base := t.TempDir()
	con := console.NewWith(io.Discard, io.Discard, false, false)
	if err := projectSubcommand([]string{"add", base, "--as", "my-app"}, con); err != nil {
		t.Fatal(err)
	}
	if err := projectSubcommand([]string{"path", "my"}, con); err == nil {
		t.Fatal("path 不应按前缀匹配")
	} else {
		var ec exitCodeError
		if !errors.As(err, &ec) || ec.code != 1 {
			t.Fatalf("未登记应为退出码 1：%v", err)
		}
	}
}

func TestRegistryListShowsAutoDiscoveryAndInvalid(t *testing.T) {
	isolateConfigDir(t)
	workspace := t.TempDir()
	project := filepath.Join(workspace, "auto")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK_WORKSPACE", workspace)
	var out bytes.Buffer
	con := console.NewWith(&out, io.Discard, false, false)
	if err := projectSubcommand(nil, con); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "自动发现") || !strings.Contains(out.String(), "auto") {
		t.Fatalf("未显示自动发现项目：%q", out.String())
	}
	if err := workspaceSubcommand([]string{"add", workspace, "--as", "dev"}, con); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(workspace); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := workspaceSubcommand(nil, con); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "失效") {
		t.Fatalf("失效登记应明确显示：%q", out.String())
	}
}

func TestRegistryConfigResetKeepsRegistry(t *testing.T) {
	isolateConfigDir(t)
	con := console.NewWith(io.Discard, io.Discard, false, false)
	dir := t.TempDir()
	if err := workspaceSubcommand([]string{"add", dir, "--as", "saved"}, con); err != nil {
		t.Fatal(err)
	}
	if err := config.Set("indent", "5"); err != nil {
		t.Fatal(err)
	}
	if _, removed, err := config.UnsetAll(); err != nil || !removed {
		t.Fatalf("重置配置失败：%v, %v", removed, err)
	}
	r, err := config.LoadRegistry()
	if err != nil || r.Workspaces["saved"] != filepath.Clean(dir) {
		t.Fatalf("重置普通配置不应影响登记：%#v, %v", r, err)
	}
}
