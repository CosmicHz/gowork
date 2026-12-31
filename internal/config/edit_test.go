package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetCreatesCommentedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), configFileName)
	if err := setAt(path, "indent", "5"); err != nil {
		t.Fatalf("setAt: %v", err)
	}
	c, err := load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.Indent != 5 {
		t.Errorf("indent = %d, 想要 5", c.Indent)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"# gowork 配置", "# 主工作区根目录", "indent = 5", "[rainbow]", "# 主色换成彩虹的概率"} {
		if !strings.Contains(text, want) {
			t.Errorf("首次创建应写出带注释的模板，缺少 %q：\n%s", want, text)
		}
	}
}

func TestSetWorkspaceAnchorsRelativePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), configFileName)
	caller := t.TempDir()
	t.Chdir(caller)
	t.Setenv(workspaceEnv, "")
	if err := setAt(path, "workspace", filepath.Join("work spaces", "code")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	c, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := c.ResolveWorkspace(""); err != nil || got != filepath.Join(caller, "work spaces", "code") {
		t.Errorf("持久工作区 = %q, %v；应相对于 %q", got, err, caller)
	}
	if got, err := c.ResolveWorkspace("relative"); err != nil || got != "relative" {
		t.Errorf("临时工作区 = %q, %v；应保持相对", got, err)
	}
	if err := setAt(path, "workspace", ""); err != nil {
		t.Fatal(err)
	}
	c, err = load(path)
	if err != nil || c.Workspace != "" {
		t.Errorf("清空后的工作区 = %q, %v", c.Workspace, err)
	}
}

func TestSetParsesEachType(t *testing.T) {
	path := filepath.Join(t.TempDir(), configFileName)
	workspace := filepath.Join(t.TempDir(), "Projects")
	sets := [][2]string{
		{"no_color", "true"},
		{"disk.show", "false"},
		{"disk.warn_gb", "5.5"},
		{"recent.limit", "6"},
		{"rainbow.chance", "0.5"},
		{"workspace", workspace},
		{"quotes", `["甲", "乙"]`},
	}
	for _, s := range sets {
		if err := setAt(path, s[0], s[1]); err != nil {
			t.Fatalf("setAt(%s, %s): %v", s[0], s[1], err)
		}
	}

	c, err := load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !c.NoColor {
		t.Error("no_color 应为 true")
	}
	if c.ShowDisk {
		t.Error("disk.show 应为 false")
	}
	if c.DiskWarnGB != 5.5 {
		t.Errorf("disk.warn_gb = %v", c.DiskWarnGB)
	}
	if c.RecentLimit != 6 {
		t.Errorf("recent.limit = %d", c.RecentLimit)
	}
	if c.RainbowChance != 0.5 {
		t.Errorf("rainbow.chance = %v", c.RainbowChance)
	}
	if got, want := c.Workspace, workspace; got != want {
		t.Errorf("workspace = %q, 想要 %q（反斜杠应原样保留）", got, want)
	}
	if got, want := strings.Join(c.Quotes, "/"), "甲/乙"; got != want {
		t.Errorf("quotes = %q, 想要 %q", got, want)
	}
}

func TestSetKeepsOtherKeys(t *testing.T) {
	path := writeConfig(t, "workspace = '/work'\nbogus = 1\n\n[git]\nshow = false\n")
	if err := setAt(path, "disk.warn_gb", "20"); err != nil {
		t.Fatalf("setAt: %v", err)
	}

	c, err := load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.Workspace != "/work" {
		t.Errorf("workspace 应保留，得到 %q", c.Workspace)
	}
	if c.ShowGit {
		t.Error("git.show 应保留 false")
	}
	if c.DiskWarnGB != 20 {
		t.Errorf("disk.warn_gb = %v, 想要 20", c.DiskWarnGB)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{"bogus = 1", `workspace = "/work"`, "[disk]", "warn_gb = 20"} {
		if !strings.Contains(got, want) {
			t.Errorf("文件应包含 %q：\n%s", want, got)
		}
	}
}

func TestSetRejectsBadValues(t *testing.T) {
	cases := []struct {
		desc string
		key  string
		raw  string
		want string
	}{
		{"非整数", "indent", "abc", "需要整数"},
		{"非数字", "disk.warn_gb", "x", "需要数字"},
		{"非布尔", "git.show", "maybe", "true 或 false"},
		{"数组不是 TOML", "quotes", "甲", "字符串数组"},
		{"越界校验", "indent", "2", "indent=2"},
		{"概率越界", "rainbow.chance", "2", "rainbow.chance=2"},
		{"NaN", "disk.warn_gb", "NaN", "有限数字"},
		{"正无穷", "rainbow.chance", "+Inf", "有限数字"},
		{"负无穷", "rainbow.spread", "-Inf", "有限数字"},
		{"未知键", "nope", "1", "未知配置项"},
	}
	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), configFileName)
			err := setAt(path, c.key, c.raw)
			if err == nil {
				t.Fatal("想要错误，得到 nil")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误信息应包含 %q：%v", c.want, err)
			}
			if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
				t.Errorf("失败时不该写文件：%v", statErr)
			}
		})
	}
}

// TestSetFixesInvalidValue 钉住 set 不会先被文件里已有的非法值拦住。
func TestSetFixesInvalidValue(t *testing.T) {
	path := writeConfig(t, "indent = 2")
	if err := setAt(path, "indent", "4"); err != nil {
		t.Fatalf("setAt: %v", err)
	}
	c, err := load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.Indent != 4 {
		t.Errorf("indent = %d, 想要 4", c.Indent)
	}
}

func TestUnsetRestoresDefaultAndRemovesEmptyFile(t *testing.T) {
	path := writeConfig(t, "indent = 5\n")
	if err := unsetAt(path, "indent"); err != nil {
		t.Fatalf("unsetAt: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("全部 unset 后应删除空文件：%v", err)
	}
	c, err := load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.Indent != DefaultIndent {
		t.Errorf("indent = %d, 想要默认值 %d", c.Indent, DefaultIndent)
	}
}

func TestUnsetKeepsOtherKeys(t *testing.T) {
	path := writeConfig(t, "indent = 5\n\n[disk]\nwarn_gb = 20\n")
	if err := unsetAt(path, "disk.warn_gb"); err != nil {
		t.Fatalf("unsetAt: %v", err)
	}

	c, err := load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.Indent != 5 {
		t.Errorf("indent 应保留 5，得到 %d", c.Indent)
	}
	if c.DiskWarnGB != DefaultDiskWarnGB {
		t.Errorf("disk.warn_gb = %v, 想要默认值 %v", c.DiskWarnGB, DefaultDiskWarnGB)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "[disk]") {
		t.Errorf("空表应被清掉：\n%s", raw)
	}
}

func TestEntriesShowEffectiveValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.toml")
	entries, err := entriesAt(path)
	if err != nil {
		t.Fatalf("entriesAt: %v", err)
	}
	if len(entries) != len(keySpecs) {
		t.Fatalf("条目数 = %d, 想要 %d", len(entries), len(keySpecs))
	}

	values := make(map[string]string, len(entries))
	for _, e := range entries {
		values[e.Key] = e.Value
	}
	for key, want := range map[string]string{
		"indent":         "3",
		"no_color":       "false",
		"disk.warn_gb":   "10.0",
		"recent.limit":   "4",
		"rainbow.chance": "0.05",
		"quotes":         "[]",
	} {
		if got := values[key]; got != want {
			t.Errorf("%s = %s, 想要 %s", key, got, want)
		}
	}
	if entries[0].Key != "workspace" {
		t.Errorf("首项应是 workspace，得到 %s", entries[0].Key)
	}
}

func TestUnsetAllRemovesFile(t *testing.T) {
	path := writeConfig(t, "indent = 5\nbogus = 1\n\n[disk]\nwarn_gb = 20\n")
	removed, err := unsetAllAt(path)
	if err != nil {
		t.Fatalf("unsetAllAt: %v", err)
	}
	if !removed {
		t.Error("文件存在时应返回 removed=true")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("unset --all 后应删除配置文件：%v", err)
	}

	c, err := load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if c.Indent != DefaultIndent || c.DiskWarnGB != DefaultDiskWarnGB {
		t.Errorf("删除后应回到默认值：indent=%d, warn_gb=%v", c.Indent, c.DiskWarnGB)
	}
}

func TestUnsetAllMissingFileIsNoop(t *testing.T) {
	removed, err := unsetAllAt(filepath.Join(t.TempDir(), configFileName))
	if err != nil {
		t.Fatalf("文件不存在不该报错：%v", err)
	}
	if removed {
		t.Error("文件不存在时应返回 removed=false")
	}
}

// TestUnsetAllIgnoresBrokenFile 钉住 unset --all 不解析内容：配置写坏了也能用它恢复。
func TestUnsetAllIgnoresBrokenFile(t *testing.T) {
	path := writeConfig(t, "indent = [")
	removed, err := unsetAllAt(path)
	if err != nil {
		t.Fatalf("unsetAllAt: %v", err)
	}
	if !removed {
		t.Error("坏文件也应被删除")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("删除后文件不应存在：%v", err)
	}
}

// TestSetRewritesWithoutComments 钉住 set 会整份重写、不再保留手写注释：
// 注释只出现在首次创建的模板里。
func TestSetRewritesWithoutComments(t *testing.T) {
	path := writeConfig(t, "# 手写注释\nindent = 3\nno_color = true\n")
	if err := setAt(path, "indent", "4"); err != nil {
		t.Fatalf("setAt: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "手写注释") {
		t.Errorf("set 应整份重写、不保留手写注释：\n%s", text)
	}
	for _, want := range []string{"indent = 4", "no_color = true"} {
		if !strings.Contains(text, want) {
			t.Errorf("应保留配置值 %q：\n%s", want, text)
		}
	}
}
