package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateRegistryConfigDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
}

func TestRegistryRoundTripAndPreserveOtherData(t *testing.T) {
	isolateRegistryConfigDir(t)
	r := Registry{
		Workspaces: map[string]string{"开发 空间": filepath.Join(t.TempDir(), "workspace")},
		Projects:   map[string]string{"demo": filepath.Join(t.TempDir(), "demo")},
	}
	if err := SaveRegistry(r); err != nil {
		t.Fatal(err)
	}
	path, err := RegistryPath()
	if err != nil {
		t.Fatal(err)
	}
	fileRaw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("unknown = \"kept\"\n"), fileRaw...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := AddRegistry("workspace", map[string]string{"other": filepath.Join(t.TempDir(), "other")}); err != nil {
		t.Fatal(err)
	}
	r2, err := LoadRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if len(r2.Workspaces) != 2 || r2.Projects["demo"] == "" {
		t.Fatalf("登记丢失：%#v", r2)
	}
	if raw, err := os.ReadFile(path); err != nil || !strings.Contains(string(raw), `unknown = "kept"`) {
		t.Fatalf("未知键未保留：%v\n%s", err, raw)
	}
}

func TestRegistryMissingAndBroken(t *testing.T) {
	isolateRegistryConfigDir(t)
	r, err := LoadRegistry()
	if err != nil || len(r.Workspaces) != 0 || len(r.Projects) != 0 {
		t.Fatalf("缺失登记应为空：%#v, %v", r, err)
	}
	path, err := RegistryPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[workspaces\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = LoadRegistry()
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("损坏登记应带路径报错：%v", err)
	}
}

func TestRegistryBatchConflictDoesNotWrite(t *testing.T) {
	isolateRegistryConfigDir(t)
	path, err := RegistryPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := AddRegistry("project", map[string]string{"old": filepath.Join(t.TempDir(), "old")}); err != nil {
		t.Fatal(err)
	}
	rawBefore, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := AddRegistry("project", map[string]string{"new": filepath.Join(t.TempDir(), "new"), "OLD": filepath.Join(t.TempDir(), "other")}); err == nil {
		t.Fatal("存量大小写冲突应失败")
	}
	rawAfter, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawBefore) != string(rawAfter) {
		t.Fatal("批量冲突不应写入部分结果")
	}
}

func TestRegistryRemoveBatchAndDirectoryRemains(t *testing.T) {
	isolateRegistryConfigDir(t)
	dir := t.TempDir()
	if err := AddRegistry("workspace", map[string]string{"one": dir, "two": filepath.Join(t.TempDir(), "two")}); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveRegistry("workspace", []string{"one", "missing"}, false); err == nil {
		t.Fatal("未知名称应使整批失败")
	}
	r, err := LoadRegistry()
	if err != nil || len(r.Workspaces) != 2 {
		t.Fatalf("失败批次不应移除：%#v, %v", r, err)
	}
	if n, err := RemoveRegistry("workspace", []string{"one"}, false); err != nil || n != 1 {
		t.Fatalf("移除失败：%d, %v", n, err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("移除登记不应删除真实目录：%v", err)
	}
}

func TestConfigDuplicateStrategyEditing(t *testing.T) {
	isolateRegistryConfigDir(t)
	if err := Set("match.on_duplicate", "main"); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil || c.OnDuplicate != "main" {
		t.Fatalf("match.on_duplicate 未生效：%q, %v", c.OnDuplicate, err)
	}
	if err := Set("match.on_duplicate", "invalid"); err == nil || !strings.Contains(err.Error(), "match.on_duplicate") {
		t.Fatalf("非法策略应被拒绝：%v", err)
	}
	c, err = Load()
	if err != nil || c.OnDuplicate != "main" {
		t.Fatalf("非法策略不应覆盖旧值：%q, %v", c.OnDuplicate, err)
	}
}
