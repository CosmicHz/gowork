package cli

import (
	"bytes"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gowork/internal/config"
	"gowork/internal/console"
)

func runManagement(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	con := console.NewWith(&out, io.Discard, false, false)
	if handled, err := runSubcommand(append([]string{"gowork"}, args...), con); !handled || err != nil {
		t.Fatalf("gowork %v: handled=%v err=%v", args, handled, err)
	}
	return out.String()
}

// 从 shell 标记开始走完整的解析和跳转流程，只有成功时才应写出 cwd 文件。
func checkJump(t *testing.T, want string, args ...string) string {
	t.Helper()
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.ShowDisk, cfg.ShowHoliday, cfg.ShowGit = false, false, false
	cfg.RecentLimit = 20
	cwdFile := filepath.Join(t.TempDir(), "cwd")
	args = append([]string{"--cwd-file=" + cwdFile, "--" + shellMarker}, args...)
	var out, stderr bytes.Buffer
	con := console.NewWith(&out, &stderr, false, false)
	if handled, _ := runSubcommand(append([]string{"gowork"}, args...), con); handled {
		t.Fatalf("work 不应走子命令：%v", args)
	}
	o, err := Parse(args, cfg)
	if err != nil {
		t.Fatalf("解析 %v：%v", args, err)
	}
	err = Run(o, cfg, con)
	got, readErr := os.ReadFile(cwdFile)
	if want == "" {
		if err == nil || !os.IsNotExist(readErr) || out.Len() != 0 {
			t.Fatalf("%v 失败前不应输出或切换目录：err=%v cwd=%q out=%s", args, err, got, out.String())
		}
		return err.Error()
	}
	if err != nil || readErr != nil || string(got) != want {
		t.Fatalf("%v 得到 %q，想要 %q，err=%v，读文件=%v，stderr=%s", args, got, want, err, readErr, stderr.String())
	}
	return out.String()
}

func TestWorkAcrossSources(t *testing.T) {
	isolateConfigDir(t)
	t.Setenv("GOWORK_WORKSPACE", "")
	main, company, single := t.TempDir(), t.TempDir(), t.TempDir()
	mkdirs(t, main, "api", "toolkit", "workspace", "project")
	mkdirs(t, company, "api/src", "-1", "tool")
	primary := filepath.Join(main, "api")
	other := filepath.Join(company, "api")
	runManagement(t, "config", "set", "workspace", main)
	runManagement(t, "workspace", "add", company, "--as", "company")
	runManagement(t, "project", "add", single, "--as", "editor", primary, "--as", "alias")
	t.Chdir(filepath.Join(other, "src"))
	for i, path := range []string{other, single} {
		ts := time.Date(2040, 1, 1+i, 0, 0, 0, 0, time.Local)
		if err := os.Chtimes(path, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	out := checkJump(t, other, "api")
	for _, part := range []string{"8 个项目", "1  [独立项目] editor", "2  [company] api", "（-s main api）", "（-s company api）"} {
		if !strings.Contains(out, part) {
			t.Errorf("全局仪表盘缺少 %q：\n%s", part, out)
		}
	}
	checkJump(t, main)
	checkJump(t, single, "-1")
	checkJump(t, other, "--recent", "2")
	checkJump(t, company, "-s", "company")
	if out := checkJump(t, other, "--scope=company", "-1"); !strings.Contains(out, "仅 company") || strings.Contains(out, "editor") {
		t.Errorf("局部编号不应包含其他区：%s", out)
	}
	checkJump(t, filepath.Join(company, "-1"), "-s", "company", "--", "-1")
	checkJump(t, filepath.Join(company, "tool"), "tool")
	checkJump(t, filepath.Join(main, "workspace"), "workspace")
	checkJump(t, filepath.Join(main, "project"), "project")
	checkJump(t, primary, "-w", main, "api")
	if out := checkJump(t, primary, "alias"); !strings.Contains(out, "on alias") || !strings.Contains(out, primary) {
		t.Errorf("别名应和实际路径同时显示：%s", out)
	}
	runManagement(t, "config", "set", "match.on_duplicate", "main")
	checkJump(t, primary, "api")
	runManagement(t, "config", "set", "match.on_duplicate", "error")
	if err := checkJump(t, "", "api"); !strings.Contains(err, "（-s company api）") || strings.Contains(err, "work ") {
		t.Errorf("跨区歧义应提供限定写法：%s", err)
	}
	checkJump(t, other, "api", "-s", "company")
	if err := checkJump(t, "", "-s", "standalone"); !strings.Contains(err, "独立项目") || strings.Contains(err, "standalone") {
		t.Errorf("独立项目无根目录的提示 = %q", err)
	}
	checkJump(t, "", "-s", "unknown", "api")
	if got := runManagement(t, "complete", "scopes"); got != "main\ncompany\nstandalone\n" {
		t.Errorf("范围补全 = %q", got)
	}
	if got := runManagement(t, "complete", "projects"); strings.Count(got, "api\n") != 1 || !strings.Contains(got, "alias\n") {
		t.Errorf("全局补全应保留别名、合并同名：%q", got)
	}
	if got := runManagement(t, "-s", "company", "complete", "indexes"); got != "1\n2\n3\n" {
		t.Errorf("限定编号 = %q", got)
	}
	if got := runManagement(t, "complete", "projects", "-s", "standalone"); got != "editor\nalias\n" {
		t.Errorf("独立项目补全 = %q", got)
	}
	path, err := config.RegistryPath()
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	runManagement(t, "config", "unset", "--all", "-y")
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("重置普通配置改动了登记：%v", err)
	}
	checkJump(t, "")
	checkJump(t, single, "editor")
	checkJump(t, other, "api")
	checkJump(t, company, "-s", "company")
	checkJump(t, "", "file:///missing/repo.git")
}

func TestWorkExplicitRelativePath(t *testing.T) {
	isolateConfigDir(t)
	main, local := t.TempDir(), t.TempDir()
	mkdirs(t, main, "gowork", "missing")
	mkdirs(t, local, "gowork/child")
	t.Setenv("GOWORK_WORKSPACE", main)
	t.Chdir(local)
	checkJump(t, filepath.Join(local, "gowork"), "./gowork")
	checkJump(t, filepath.Join(main, "gowork"), "gowork")
	checkJump(t, filepath.Join(local, "gowork", "child"), "./gowork/child")
	checkJump(t, filepath.Join(local, "gowork"), "-s", "main", "./gowork")
	checkJump(t, filepath.Join(local, "gowork"), "-w", main, "--project=./gowork")
	checkJump(t, local, ".")
	t.Chdir(filepath.Join(local, "gowork"))
	checkJump(t, local, "..")
	checkJump(t, filepath.Join(local, "gowork", "child"), ".."+string(filepath.Separator)+filepath.Join("gowork", "child"))
	t.Chdir(local)
	if err := checkJump(t, "", "./missing"); !strings.Contains(err, filepath.Join(local, "missing")) {
		t.Errorf("应报告当前目录中的路径不存在：%s", err)
	}
	t.Setenv("GOWORK_WORKSPACE", "")
	checkJump(t, filepath.Join(local, "gowork"), "./gowork")
}

func TestRegistryDispatchAndIsolation(t *testing.T) {
	isolateConfigDir(t)
	main := t.TempDir()
	mkdirs(t, main, "editor")
	t.Setenv("GOWORK_WORKSPACE", main)
	base := t.TempDir()
	mkdirs(t, base, "one", "two")
	t.Chdir(base)
	one := filepath.Join(base, "one")
	runManagement(t, "workspace", "add", ".", "--as", "editor")
	runManagement(t, "project", "add", "one", "--as", "editor", "two")
	if err := os.Rename(one, filepath.Join(base, "moved")); err != nil {
		t.Fatal(err)
	}
	if got := runManagement(t, "project", "path", "editor"); got != one+"\n" {
		t.Errorf("离线登记 path = %q", got)
	}
	if got := runManagement(t, "workspace", "path", "editor"); got != base+"\n" {
		t.Errorf("同名工作区 path = %q", got)
	}
	con := console.NewWith(io.Discard, io.Discard, false, false)
	for _, args := range [][]string{
		{"project", "remove", "--all"}, {"workspace", "remove", "--all", "editor", "-f"},
		{"project", "remove", "editor", "editor"}, {"project", "remove", "two", "-y"},
		{"workspace", "add", "one", "--as"}, {"project", "add", ".", "--as", "foo", "--as", "bar"},
		{"project", "add", ""}, {"project", "add", ".", "--as", "test", "two", "--as", "TEST"},
	} {
		if handled, err := runSubcommand(append([]string{"gowork"}, args...), con); !handled || err == nil {
			t.Errorf("应拒绝 %v", args)
		}
	}
	runManagement(t, "project", "remove", "two", "editor")
	checkJump(t, filepath.Join(main, "editor"), "editor")
	runManagement(t, "project", "add", "two")
	runManagement(t, "workspace", "remove", "--all", "--yes")
	checkJump(t, filepath.Join(base, "two"), "two")
	runManagement(t, "project", "remove", "--force", "--all")
	checkJump(t, "", "two")
	checkJump(t, main)
	path, err := config.RegistryPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	checkJump(t, "", "editor")
	checkJump(t, filepath.Join(base, "two"), "-w", base, "two")
}

func TestTemporaryWorkspaceCollisionHints(t *testing.T) {
	isolateConfigDir(t)
	t.Setenv("GOWORK_WORKSPACE", "")

	optionWS := t.TempDir()
	mkdirs(t, optionWS, "-n")
	if out := checkJump(t, optionWS, "-w", optionWS, "-n"); !strings.Contains(out, "要进入该目录请写 '--' -n") || strings.Contains(out, "-s main") || strings.Contains(out, "work -s") {
		t.Errorf("-w 下选项同名提示不应带 -s 或完整命令：\n%s", out)
	}

	indexWS := t.TempDir()
	mkdirs(t, indexWS, "-1")
	if out := checkJump(t, filepath.Join(indexWS, "-1"), "-w", indexWS, "-1"); !strings.Contains(out, "（'--' -1）") || strings.Contains(out, "-s main") || strings.Contains(out, "work -s") {
		t.Errorf("-w 下索引同名提示不应带 -s 或完整命令：\n%s", out)
	}
}

func TestScopeValidation(t *testing.T) {
	for _, args := range [][]string{{"-w", ".", "-s", "main"}, {"--scope="}, {"-s", "oss", "--workspace=x"}} {
		if _, err := Parse(args, config.DefaultConfig()); err == nil {
			t.Errorf("应拒绝 %v", args)
		}
	}
}

func TestCloneOnlyIntoSelectedWorkspace(t *testing.T) {
	isolateConfigDir(t)
	main, oss := t.TempDir(), t.TempDir()
	t.Setenv("GOWORK_WORKSPACE", main)
	runManagement(t, "workspace", "add", oss, "--as", "oss")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("未安装 git")
	}
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	source := filepath.Join(t.TempDir(), "fixture.git")
	if output, err := exec.Command(git, "init", "--bare", source).CombinedOutput(); err != nil {
		t.Fatalf("创建本地仓库：%v\n%s", err, output)
	}
	u := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(source), "/")}
	if err := checkJump(t, "", "-s", "standalone", u.String()); !strings.Contains(err, "独立项目不能作为克隆目标") || strings.Contains(err, "standalone") {
		t.Errorf("独立项目克隆提示 = %q", err)
	}
	checkJump(t, filepath.Join(oss, "fixture"), "-s", "oss", u.String())
	if _, err := os.Stat(filepath.Join(main, "fixture")); !os.IsNotExist(err) {
		t.Fatal("指定 oss 不能写主区")
	}
	checkJump(t, filepath.Join(main, "fixture"), u.String())
	for _, root := range []string{main, oss} {
		if _, err := os.Stat(filepath.Join(root, "fixture", ".git")); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", t.TempDir())
	checkJump(t, filepath.Join(oss, "fixture"), "--scope=oss", u.String())
}
