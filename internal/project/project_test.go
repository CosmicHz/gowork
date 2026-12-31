package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func hasWarning(warnings []Warning, substr string) bool {
	for _, w := range warnings {
		if strings.Contains(w.Message, substr) {
			return true
		}
	}
	return false
}

func TestResolveWarnsOnIndexNameCollision(t *testing.T) {
	ws := t.TempDir()
	mkdirs(t, ws, "-1", "other")
	t.Chdir(ws)
	projects := List(ws)

	target, warnings, err := Resolve(ws, "-1", projects)
	if err != nil {
		t.Fatalf("意外错误：%v", err)
	}
	if want := filepath.Join(ws, projects[0].Name); target != want {
		t.Errorf("-1 = %q, 想要 %q", target, want)
	}
	if len(warnings) != 1 || !hasWarning(warnings, "-1") {
		t.Fatalf("应提示 -1 目录与索引同名：%+v", warnings)
	}
	if details := strings.Join(warnings[0].Details, ""); !strings.Contains(details, "（'--' -1）") || strings.Contains(details, "work ") {
		t.Errorf("应给出按项目名进入的消歧写法（不带完整命令）：%+v", warnings[0])
	}

	// 用 ./-1 明确指定时没有歧义，不该再提示。
	if _, warnings, err := Resolve(ws, "./-1", projects); err != nil || len(warnings) != 0 {
		t.Errorf("./-1 应静默进入，warnings=%+v err=%v", warnings, err)
	}
}

func TestResolveWarnsOnIndexPrefixCollision(t *testing.T) {
	cases := []struct {
		name        string
		token       string
		dirs        []string
		wantDetails []string
	}{
		{"-1 前缀", "-1", []string{"-1-app", "-1-service", "other"}, []string{"-1-app", "-1-service"}},
		{"-2 前缀", "-2", []string{"-2-tool", "other"}, []string{"-2-tool"}},
		{"同名加前缀", "-1", []string{"-1", "-1-app"}, []string{"-1", "-1-app"}},
		{"无同名前缀", "-1", []string{"alpha", "beta"}, nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws := t.TempDir()
			mkdirs(t, ws, c.dirs...)
			projects := List(ws)

			_, warnings, err := Resolve(ws, c.token, projects)
			if err != nil {
				t.Fatalf("意外错误：%v", err)
			}
			if len(c.wantDetails) == 0 {
				if len(warnings) != 0 {
					t.Errorf("没有同名前缀时不该提示：%+v", warnings)
				}
				return
			}
			if len(warnings) != 1 || !hasWarning(warnings, "索引") {
				t.Fatalf("应提示索引与目录名冲突：%+v", warnings)
			}
			details := strings.Join(warnings[0].Details, "\n")
			for _, name := range c.wantDetails {
				if !strings.Contains(details, "（'--' "+name+"）") {
					t.Errorf("提示应给出 %q 的按项目名进入写法：\n%s", name, details)
				}
			}
			if strings.Contains(details, "work ") || strings.Contains(details, "-s ") {
				t.Errorf("单来源提示不应带完整命令或 -s：\n%s", details)
			}
		})
	}
}

func TestResolveWithoutIndexTreatsDashNumberAsName(t *testing.T) {
	ws := t.TempDir()
	mkdirs(t, ws, "normal")
	projects := List(ws)

	// 没有名为 -1 的目录时，ResolveWithoutIndex 不能退化成索引。
	if _, _, err := ResolveWithoutIndex(ws, "-1", projects); err == nil {
		t.Fatal("-1 没有同名目录时应报目录不存在，而不是按索引跳转")
	}
	// 同样的输入，普通 Resolve 仍按索引解析。
	if _, _, err := Resolve(ws, "-1", projects); err != nil {
		t.Fatalf("-1 在普通 Resolve 中应作为索引：%v", err)
	}

	mkdirs(t, ws, "-1")
	projects = List(ws)
	target, warnings, err := ResolveWithoutIndex(ws, "-1", projects)
	if err != nil {
		t.Fatalf("应进入名为 -1 的目录：%v", err)
	}
	if filepath.Base(target) != "-1" {
		t.Errorf("应进入 -1，得到 %q", target)
	}
	if len(warnings) != 0 {
		t.Errorf("按名字进入时不应再提示索引冲突：%v", warnings)
	}
}

func TestResolveDotSlashIsLocalPath(t *testing.T) {
	ws := t.TempDir()
	mkdirs(t, ws, "-114514")
	t.Chdir(ws)
	projects := List(ws)

	if _, _, err := Resolve(ws, "./-114", projects); err == nil {
		t.Fatal("./-114 不应前缀匹配 -114514")
	}
	if target, _, err := Resolve(ws, "./-114514", projects); err != nil {
		t.Fatalf("./-114514 应进入完整名目录：%v", err)
	} else if want := filepath.Join(ws, "-114514"); target != want {
		t.Errorf("target = %q, 想要 %q", target, want)
	}
}

func TestResolveDoesNotWarnOnInitPrefixOnly(t *testing.T) {
	ws := t.TempDir()
	mkdirs(t, ws, "init-app", "init-service")
	projects := List(ws)

	_, warnings, err := Resolve(ws, "init", projects)
	if err != nil {
		t.Fatalf("意外错误：%v", err)
	}
	if len(warnings) != 1 || !hasWarning(warnings, "前缀") {
		t.Errorf("只有前缀歧义时不该报 init 同名：%+v", warnings)
	}
}

func mkdirs(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(root, n), 0o755); err != nil {
			t.Fatalf("创建目录 %s: %v", n, err)
		}
	}
}

func projectNames(ps []Project) []string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = p.Name
	}
	return names
}

func TestListSkipsHiddenAndFiles(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "alpha", "beta", ".hidden")
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := projectNames(List(root))
	slices.Sort(got)
	if want := []string{"alpha", "beta"}; !slices.Equal(got, want) {
		t.Errorf("List = %v, 想要 %v", got, want)
	}
}

func TestListSortsByModTimeDesc(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "old", "mid", "new")

	base := time.Now()
	for name, offset := range map[string]time.Duration{"old": -3 * time.Hour, "mid": -2 * time.Hour, "new": -1 * time.Hour} {
		ts := base.Add(offset)
		if err := os.Chtimes(filepath.Join(root, name), ts, ts); err != nil {
			t.Fatal(err)
		}
	}

	if got, want := projectNames(List(root)), []string{"new", "mid", "old"}; !slices.Equal(got, want) {
		t.Errorf("List 顺序 = %v, 想要 %v", got, want)
	}
}

func TestListMissingRoot(t *testing.T) {
	if got := List(filepath.Join(t.TempDir(), "不存在")); got != nil {
		t.Errorf("工作区不存在时应返回 nil，得到 %v", got)
	}
}

func TestListFollowsDirLink(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(t.TempDir(), "real")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(root, "link")
	linkDir(t, real, link)
	// 创建成功不代表能跟随：沙箱或杀软可能改写链接目标，跟随失败时跳过。
	if _, err := os.Stat(link); err != nil {
		t.Skipf("当前环境无法跟随目录符号链接：%v", err)
	}
	if got, want := projectNames(List(root)), []string{"link"}; !slices.Equal(got, want) {
		t.Errorf("指向目录的链接应算项目，得到 %v", got)
	}
}

func TestCatalogExplicitRelativePathStaysLocal(t *testing.T) {
	cwd := t.TempDir()
	other := t.TempDir()
	mkdirs(t, cwd, "gowork")
	mkdirs(t, other, "gowork", "missing")
	c := scanForTest(t, Sources{Main: other, Standalone: map[string]string{"elsewhere": filepath.Join(other, "gowork")}}, "")
	p, warnings, err := c.Resolve("./gowork", cwd, "error", true)
	if err != nil || p.Path != filepath.Join(cwd, "gowork") || len(warnings) != 0 {
		t.Fatalf("显式相对路径应保持当前目录：%+v, %v, %v", p, warnings, err)
	}
	if _, _, err := c.Resolve("./missing", cwd, "error", true); err == nil || !strings.Contains(err.Error(), filepath.Join(cwd, "missing")) {
		t.Fatalf("当前目录缺失时不应回退到其他来源：%v", err)
	}
}

func TestResolve(t *testing.T) {
	ws := t.TempDir()
	mkdirs(t, ws, "my-app", "my-service", "other")
	projects := List(ws)

	cases := []struct {
		desc    string
		want    string
		target  string
		warns   bool
		wantErr bool
	}{
		{desc: "空参数回到工作区根", want: "", target: ws},
		{desc: "完整名", want: "my-app", target: filepath.Join(ws, "my-app")},
		{desc: "唯一前缀", want: "oth", target: filepath.Join(ws, "other")},
		{desc: "前缀大小写不敏感", want: "MY-A", target: filepath.Join(ws, "my-app")},
		{desc: "多命中取最短并告警", want: "my", target: filepath.Join(ws, "my-app"), warns: true},
		{desc: "零命中报错", want: "nope", wantErr: true},
	}

	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			target, warns, err := Resolve(ws, c.want, projects)
			if c.wantErr {
				if err == nil {
					t.Fatal("想要错误，得到 nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("意外错误：%v", err)
			}
			if target != c.target {
				t.Errorf("target = %q, 想要 %q", target, c.target)
			}
			if gotWarns := len(warns) > 0; gotWarns != c.warns {
				t.Errorf("warnings = %v, 想要有告警=%v", warns, c.warns)
			}
		})
	}
}

func TestResolveIndex(t *testing.T) {
	ws := t.TempDir()
	mkdirs(t, ws, "a", "b", "c")
	projects := List(ws)

	target, _, err := Resolve(ws, "-1", projects)
	if err != nil {
		t.Fatalf("意外错误：%v", err)
	}
	if want := filepath.Join(ws, projects[0].Name); target != want {
		t.Errorf("-1 = %q, 想要 %q", target, want)
	}

	for _, bad := range []string{"-0", "-4", "-99"} {
		if _, _, err := Resolve(ws, bad, projects); err == nil {
			t.Errorf("%s 应报越界，得到 nil", bad)
		}
	}
}

func scanForTest(t *testing.T, s Sources, scope string) Catalog {
	t.Helper()
	c, err := Scan(s, scope)
	if err != nil {
		t.Fatalf("扫描 %q：%v", scope, err)
	}
	return c
}

func TestScanSources(t *testing.T) {
	main, a, b, single := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	mkdirs(t, main, "same", "alpha", ".hidden")
	mkdirs(t, a, "same", "inner/child")
	mkdirs(t, b, "beta")
	mkdirs(t, single, "not-a-project")
	file := filepath.Join(main, "notes.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, path := range []string{filepath.Join(main, "alpha"), filepath.Join(main, "same"), filepath.Join(a, "same"), filepath.Join(a, "inner"), filepath.Join(b, "beta"), single} {
		if err := os.Chtimes(path, base, base); err != nil {
			t.Fatal(err)
		}
	}
	newest := base.Add(time.Hour)
	if err := os.Chtimes(single, newest, newest); err != nil {
		t.Fatal(err)
	}
	s := Sources{
		Main:       main,
		Workspaces: map[string]string{"b": b, "a": a},
		Standalone: map[string]string{"registered": single, "alias": filepath.Join(main, "alpha")},
	}
	c := scanForTest(t, s, "")
	want := []Project{
		{Name: "registered", Scope: "standalone", Path: single, Mod: newest},
		{Name: "alpha", Scope: "main", Path: filepath.Join(main, "alpha"), Mod: base},
		{Name: "same", Scope: "main", Path: filepath.Join(main, "same"), Mod: base},
		{Name: "inner", Scope: "a", Path: filepath.Join(a, "inner"), Mod: base},
		{Name: "same", Scope: "a", Path: filepath.Join(a, "same"), Mod: base},
		{Name: "beta", Scope: "b", Path: filepath.Join(b, "beta"), Mod: base},
	}
	equal := func(a, b Project) bool {
		return a.Name == b.Name && a.Scope == b.Scope && a.Path == b.Path && a.Mod.Equal(b.Mod)
	}
	if c.Root != main || len(c.Warnings) != 0 || !slices.EqualFunc(c.Projects, want, equal) {
		t.Fatalf("全局扫描结果 = %+v，想要 %+v", c, want)
	}
	if got := projectNames(c.Candidates); !slices.Equal(got, []string{"registered", "alpha", "same", "inner", "same", "beta", "alias"}) {
		t.Errorf("候选 = %v", got)
	}
	for _, name := range []string{"alias", "ALI"} {
		p, warnings, err := c.Resolve(name, "", "error", true)
		if err != nil || p.Path != filepath.Join(main, "alpha") || p.Name != "alias" || p.Scope != "standalone" || len(warnings) != 0 {
			t.Errorf("按别名 %q 查找 = %+v, %v, %v", name, p, warnings, err)
		}
	}
	for _, name := range []string{".hidden", "notes.txt", "not-a-project", "inner/child", filepath.Base(single)} {
		if _, _, err := c.Resolve(name, "", "", true); err == nil {
			t.Errorf("不应匹配未登记的 %q", name)
		}
	}
	for _, tc := range []struct {
		scope, root string
		names       []string
	}{
		{"main", main, []string{"alpha", "same"}},
		{"a", a, []string{"inner", "same"}},
		{"standalone", "", []string{"registered", "alias"}},
	} {
		c := scanForTest(t, s, tc.scope)
		if c.Root != tc.root || !slices.Equal(projectNames(c.Projects), tc.names) || !slices.Equal(c.Candidates, c.Projects) {
			t.Errorf("限定 %s = %+v", tc.scope, c)
		}
		p, warnings, err := c.Resolve("", "", "", true)
		if tc.root == "" {
			if err == nil || !strings.Contains(err.Error(), "独立项目没有共同的根目录") || strings.Contains(err.Error(), "standalone") {
				t.Errorf("独立项目集合不能回根：%v", err)
			}
		} else if err != nil || p.Path != tc.root || p.Name != "" || p.Scope != tc.scope || len(warnings) != 0 {
			t.Errorf("回到 %s 根目录 = %+v, %v, %v", tc.scope, p, warnings, err)
		}
	}
}

func TestScanUnavailableSources(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "available")
	missing := filepath.Join(root, "missing")
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	s := Sources{Workspaces: map[string]string{"ok": root, "bad": missing}, Standalone: map[string]string{"invalid": file}}
	for _, main := range []string{"", missing} {
		s.Main = main
		c := scanForTest(t, s, "")
		if c.Root != "" || !hasWarning(c.Warnings, "bad") || !hasWarning(c.Warnings, "invalid") || hasWarning(c.Warnings, "主工作区") != (main != "") || hasWarning(c.Warnings, "main") {
			t.Fatalf("来源不可用时的扫描结果 = %+v", c)
		}
		p, warnings, err := c.Resolve("available", "", "", true)
		if err != nil || p.Path != filepath.Join(root, "available") || len(warnings) != 0 {
			t.Errorf("没有可用主区时应能进入附加区，且不重复返回扫描提示：%+v, %v, %v", p, warnings, err)
		}
		if _, _, err := c.Resolve("", "", "", true); err == nil || !strings.Contains(err.Error(), "主工作区") {
			t.Errorf("没有可用主区时不能回根：%v", err)
		}
	}
	for _, scope := range []string{"main", "bad", "unknown"} {
		if _, err := Scan(s, scope); err == nil || !strings.Contains(err.Error(), ScopeLabel(scope)) || (scope != "unknown" && !strings.Contains(err.Error(), missing)) {
			t.Errorf("指定不可用来源 %s 的错误 = %v", scope, err)
		}
	}
	if c := scanForTest(t, s, "ok"); len(c.Warnings) != 0 || c.Root != root {
		t.Errorf("限定有效工作区不应扫描其他来源：%+v", c)
	}
	if c := scanForTest(t, s, "standalone"); len(c.Warnings) != 1 || !hasWarning(c.Warnings, file) || len(c.Projects) != 0 {
		t.Errorf("限定独立项目应单独报告失效登记：%+v", c)
	}
}

func TestScanDeduplicatesLinks(t *testing.T) {
	root := t.TempDir()
	mkdirs(t, root, "app")
	app := filepath.Join(root, "app")
	link := filepath.Join(root, "app-link")
	linkDir(t, app, link)
	if _, err := os.Stat(link); err != nil {
		t.Skipf("当前环境无法跟随目录符号链接：%v", err)
	}
	aliasRoot := filepath.Join(t.TempDir(), "alias-root")
	linkDir(t, root, aliasRoot)
	if _, err := os.Stat(aliasRoot); err != nil {
		t.Skipf("当前环境无法跟随工作区链接：%v", err)
	}
	c := scanForTest(t, Sources{
		Main:       root,
		Workspaces: map[string]string{"copy": aliasRoot},
		Standalone: map[string]string{"registered": link},
	}, "")
	if len(c.Projects) != 1 || len(c.Candidates) != 5 || c.Projects[0].Path != app {
		t.Fatalf("不同入口应仅计数一次：%+v", c)
	}
	for _, name := range []string{"app", "app-link", "registered", "ap"} {
		p, warnings, err := c.Resolve(name, "", "error", true)
		if err != nil || len(warnings) != 0 || !IsDir(p.Path) {
			t.Errorf("同一实际目录的入口 %q 不应有歧义：%+v, %v, %v", name, p, warnings, err)
		}
	}
	if _, _, err := c.Resolve("-2", "", "", true); err == nil {
		t.Error("别名不应占用额外索引")
	}

	other := t.TempDir()
	mkdirs(t, other, "app")
	c = scanForTest(t, Sources{Main: aliasRoot, Workspaces: map[string]string{"other": other}}, "")
	for _, cwd := range []string{aliasRoot, root, filepath.Join(aliasRoot, "app-link")} {
		p, warnings, err := c.Resolve("app", cwd, "current", true)
		if err != nil || p.Path != filepath.Join(aliasRoot, "app") || !hasWarning(warnings, "同名") {
			t.Errorf("链接工作区内 %q 的同名选择 = %+v, %v, %v", cwd, p, warnings, err)
		}
	}
}

func TestCatalogSameNamePolicies(t *testing.T) {
	main := t.TempDir()
	nested := filepath.Join(main, "nested")
	other := t.TempDir()
	standalone := t.TempDir()
	mkdirs(t, main, "app/src", "nested-other", "only-main")
	mkdirs(t, nested, "app/src")
	mkdirs(t, other, "app", "only-main")
	mkdirs(t, standalone, "src")
	c := scanForTest(t, Sources{
		Main:       main,
		Workspaces: map[string]string{"nested": nested, "other": other},
		Standalone: map[string]string{"app": standalone},
	}, "")
	for _, tc := range []struct {
		name, cwd, policy, scope, path string
	}{
		{"app", main, "", "main", filepath.Join(main, "app")},
		{"app", filepath.Join(main, "nested-other"), "current", "main", filepath.Join(main, "app")},
		{"app", filepath.Join(nested, "app", "src"), "current", "nested", filepath.Join(nested, "app")},
		{"app", other, "current", "other", filepath.Join(other, "app")},
		{"AP", filepath.Join(standalone, "src"), "current", "standalone", standalone},
		{"app", nested, "main", "main", filepath.Join(main, "app")},
		{"app", "", "main", "main", filepath.Join(main, "app")},
	} {
		p, warnings, err := c.Resolve(tc.name, tc.cwd, tc.policy, true)
		if err != nil || p.Path != tc.path || p.Scope != tc.scope || p.Name != "app" || !hasWarning(warnings, "同名") || !hasWarning(warnings, "已选择 "+ScopeLabel(tc.scope)+"：") || !hasWarning(warnings, tc.path) {
			t.Errorf("%+v = %+v, %v, %v", tc, p, warnings, err)
		}
	}
	for _, tc := range []struct{ name, cwd, policy string }{
		{"app", main, "error"},
		{"app", "", "current"},
		{"app", main + "-other", "current"},
		{"only-main", nested, "current"}, // 嵌套区没有匹配项时不能退回外层区
	} {
		_, warnings, err := c.Resolve(tc.name, tc.cwd, tc.policy, true)
		if err == nil || len(warnings) != 0 {
			t.Fatalf("%+v 不应猜测：%v, %v", tc, warnings, err)
		}
		for _, p := range c.Candidates {
			if p.Name == tc.name && (!strings.Contains(err.Error(), ScopeLabel(p.Scope)+"："+p.Path) || !strings.Contains(err.Error(), "（-s "+p.Scope+" "+p.Name+"）")) {
				t.Errorf("歧义错误缺少来源或写法：%v", err)
			}
		}
	}
}

func TestCatalogSameNameWithSharedDirectory(t *testing.T) {
	main, other := t.TempDir(), t.TempDir()
	mkdirs(t, main, "shared", "same name")
	mkdirs(t, other, "same name")
	s := Sources{
		Main:       main,
		Workspaces: map[string]string{"other": other},
		Standalone: map[string]string{"shared": filepath.Join(main, "shared"), "same name": filepath.Join(other, "same name")},
	}
	c := scanForTest(t, s, "")
	if len(c.Projects) != 3 || len(c.Candidates) != 5 {
		t.Fatalf("同名同路径不应重复计数，不同路径不应合并：%+v", c)
	}
	if p, warnings, err := c.Resolve("shared", "", "error", true); err != nil || p.Path != filepath.Join(main, "shared") || len(warnings) != 0 {
		t.Errorf("同名同路径不应产生歧义：%+v, %v, %v", p, warnings, err)
	}
	if p, warnings, err := c.Resolve("same name", other, "current", true); err != nil || p.Scope != "other" || !hasWarning(warnings, "同名") {
		t.Errorf("同一目标有多个入口时仍能按当前区选择：%+v, %v, %v", p, warnings, err)
	}
	if _, _, err := c.Resolve("same name", "", "error", true); err == nil || !strings.Contains(err.Error(), "（-s other 'same name'）") || strings.Contains(err.Error(), "work ") {
		t.Errorf("带空格的名称应给出带引号的限定写法：%v", err)
	}
	s.Workspaces["copy"] = main
	if _, _, err := scanForTest(t, s, "").Resolve("same name", main, "current", true); err == nil {
		t.Error("同一根属于两个来源时不能任意选择当前区")
	}
}

func TestCatalogPrefixes(t *testing.T) {
	main, other := t.TempDir(), t.TempDir()
	mkdirs(t, main, "alpha", "tool-a", "tool-b", "tool-long", "multi-long")
	mkdirs(t, other, "alpha-extra", "multi", "multi-other", "tool-z")
	s := Sources{Main: main, Workspaces: map[string]string{"extra": other}}
	c := scanForTest(t, s, "")
	for _, tc := range []struct{ name, path string }{
		{"alpha", filepath.Join(main, "alpha")},
		{"multi", filepath.Join(other, "multi")},
		{"ALPHA-E", filepath.Join(other, "alpha-extra")},
	} {
		p, warnings, err := c.Resolve(tc.name, main, "error", true)
		if err != nil || p.Path != tc.path || len(warnings) != 0 {
			t.Errorf("%q 应优先精确匹配：%+v, %v, %v", tc.name, p, warnings, err)
		}
	}
	for _, policy := range []string{"current", "main", "error"} {
		for _, name := range []string{"tool", "ALP", "mu"} {
			if _, _, err := c.Resolve(name, main, policy, true); err == nil || !strings.Contains(err.Error(), "-s main ") || !strings.Contains(err.Error(), "-s extra ") {
				t.Errorf("%s 下跨区不同名字的前缀 %q 不应猜测：%v", policy, name, err)
			}
		}
	}
	for _, tc := range []struct{ scope, name, want string }{{"main", "TOOL", "tool-a"}, {"extra", "MU", "multi"}} {
		p, warnings, err := scanForTest(t, s, tc.scope).Resolve(tc.name, "", "error", true)
		if err != nil || p.Name != tc.want || !hasWarning(warnings, "最短") {
			t.Errorf("同区多前缀 %+v = %+v, %v, %v", tc, p, warnings, err)
		}
	}
	if _, _, err := c.Resolve("./ALP", "", "", true); err == nil {
		t.Error("./ 不应做前缀匹配")
	}
}

func TestCatalogIndexAndLiteralNames(t *testing.T) {
	main, other, standalone := t.TempDir(), t.TempDir(), t.TempDir()
	mkdirs(t, main, "same", "-1", "-1-app")
	mkdirs(t, other, "same", "-1")
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, path := range []string{standalone, filepath.Join(other, "same"), filepath.Join(main, "same"), filepath.Join(main, "-1"), filepath.Join(other, "-1"), filepath.Join(main, "-1-app")} {
		ts := base.Add(time.Duration(3-i) * time.Hour)
		if err := os.Chtimes(path, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	c := scanForTest(t, Sources{
		Main:       main,
		Workspaces: map[string]string{"other": other},
		Standalone: map[string]string{"-1-alias": standalone},
	}, "")
	for _, tc := range []struct{ name, path string }{{"-1", standalone}, {"-2", filepath.Join(other, "same")}, {"-3", filepath.Join(main, "same")}} {
		p, warnings, err := c.Resolve(tc.name, main, "error", true)
		if err != nil || p.Path != tc.path || (tc.name == "-1") != hasWarning(warnings, "索引") {
			t.Errorf("索引 %s 应直接选择对应记录：%+v, %v, %v", tc.name, p, warnings, err)
		}
		if tc.name == "-1" && len(warnings) == 1 {
			details := strings.Join(warnings[0].Details, "\n")
			for _, syntax := range []string{"（-s main '--' -1）", "（-s other '--' -1）", "（-s standalone '--' -1-alias）"} {
				if !strings.Contains(details, syntax) {
					t.Errorf("索引提示缺少 %q：%s", syntax, details)
				}
			}
		}
	}
	for _, tc := range []struct {
		name  string
		index bool
	}{{"./-1", true}, {"-1", false}} {
		p, warnings, err := c.Resolve(tc.name, other, "current", tc.index)
		if err != nil || p.Path != filepath.Join(other, "-1") || hasWarning(warnings, "索引") {
			t.Errorf("按名字选择 %+v = %+v, %v, %v", tc, p, warnings, err)
		}
	}
	for _, name := range []string{"-0", "-7", "-9999999999999999999999999999", "./-1-a"} {
		if _, _, err := c.Resolve(name, "", "", true); err == nil {
			t.Errorf("%q 应报错", name)
		}
	}
}

func TestGitInfo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("未安装 git")
	}

	dir := t.TempDir()
	if _, _, ok := GitInfo(dir); ok {
		t.Error("非 git 目录不该返回 ok")
	}

	runGit(t, dir, "init")
	runGit(t, dir, "add", "-A")

	if _, changes, ok := GitInfo(dir); !ok || changes != 0 {
		t.Errorf("空仓库 changes = %d, ok = %v, 想要 0/true", changes, ok)
	}

	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	branch, changes, ok := GitInfo(dir)
	if !ok || branch == "" {
		t.Fatalf("ok = %v, branch = %q", ok, branch)
	}
	if changes != 1 {
		t.Errorf("changes = %d, 想要 1", changes)
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=tests", "GIT_AUTHOR_EMAIL=tests@example.com",
		"GIT_COMMITTER_NAME=tests", "GIT_COMMITTER_EMAIL=tests@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v 失败：%v\n%s", args, err, out)
	}
}
