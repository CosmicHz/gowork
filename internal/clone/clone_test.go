package clone

import (
	"bytes"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gowork/internal/console"
	"gowork/internal/render"
)

func TestIsURL(t *testing.T) {
	yes := []string{
		"https://github.com/octocat/Hello-World.git",
		"http://host/a/b",
		"HTTPS://GITHUB.COM/a/b",
		"ssh://git@host:2222/o/r.git",
		"git://host/o/r",
		"ftp://host/o/r",
		"ftps://host/o/r",
		"git@github.com:owner/repo.git",
		// git 同样认的几种形式
		"github.com:owner/repo.git", // scp 形式可省略用户名
		"host:path",
		"git+ssh://host/o/r",
		"ssh+git://host/o/r",
		"file:///tmp/repo.git",
		"[::1]:owner/repo.git",
		"git@[::1]:owner/repo.git",
	}
	for _, s := range yes {
		if !IsURL(s) {
			t.Errorf("IsURL(%q) = false, 想要 true", s)
		}
	}

	// 裸写域名、本地路径、普通项目名都必须当成项目名，不能误判成地址。
	// 前两组在 git 眼里也是本地路径，所以这里必须保持不认。
	no := []string{
		"github.com/foo/bar",
		"my-app",
		"my-a",
		"-1",
		"",
		`C:\Projects\x`,
		"C:/Projects/x",
		"x:y", // 单字母主机 = 盘符
		"./local",
		"[::1]",
		"git@[::1]",
		"../sibling",
	}
	for _, s := range no {
		if IsURL(s) {
			t.Errorf("IsURL(%q) = true, 想要 false", s)
		}
	}
}

func TestRepoName(t *testing.T) {
	cases := map[string]string{
		"https://github.com/octocat/Hello-World.git": "Hello-World",
		"https://github.com/octocat/Hello-World":     "Hello-World",
		"https://github.com/octocat/Hello-World/":    "Hello-World",
		"git@github.com:owner/repo.git":              "repo",
		"git@github.com:owner/repo":                  "repo",
		"github.com:owner/repo.git":                  "repo",
		"ssh://git@host:2222/owner/repo.git":         "repo",
		"git+ssh://host/owner/repo.git":              "repo",
		"file:///tmp/repo.git":                       "repo",
		"https://host/a/b/c.git":                     "c",
		"https://host/org/中文.git?token=fixture/part": "中文",
		"https://host/org/one%2Ftwo.git":             "one%2Ftwo",
		"https://host/100%.git":                      "", // HTTP URL 仍校验转义
		"https://host?token=secret/other.git":        "",
		"ftp://host/a/repo.git#other.git":            "repo",
		"ftps://host/a/repo.git?secret=other.git":    "repo",
		"file:///tmp/repo.git#name":                  "repo.git#name",
		"FILE:///tmp/100%.git":                       "100%",
		"file:///tmp/one%2Ftwo.git":                  "one%2Ftwo",
		"ssh://git@host:2222/owner/repo.git#name":    "repo.git#name",
		"git+ssh://host/owner/repo.git?name":         "repo.git?name",
		"ssh+git://host/owner/100%.git":              "100%",
		"git://host/owner/repo.git#name":             "repo.git#name",
		"ssh://host":                                 "",
		"[::1]:repo.git":                             "repo",
		"git@[::1]:repo#name.git":                    "repo#name",
		"git@[::1]:dir/100%.git":                     "100%",
		"git@[::1]:dir:repo.git":                     "dir:repo",
	}
	for in, want := range cases {
		if got := repoName(in); got != want {
			t.Errorf("repoName(%q) = %q, 想要 %q", in, got, want)
		}
	}
}

func TestDisplayURLRedactsIncompleteSCPLogin(t *testing.T) {
	for raw, want := range map[string]string{
		"fixture-login@[::1]":                     "[::1]",
		"fixture-login@[::1]bad:repo.git":         "[::1]bad:repo.git",
		" ssh://fixture-login@host/dir/100%.git ": "（无效的仓库地址）",
	} {
		if got := DisplayURL(raw); got != want {
			t.Errorf("DisplayURL(%q) = %q, 想要 %q", raw, got, want)
		}
	}
}

func TestProjectKeepsCredentialsOutOfOwnOutput(t *testing.T) {
	const raw = "https://fixture-user:fixture-pass@example.invalid/org/repo.git?key=fixture-query/part#fixture-fragment"
	const safe = "https://example.invalid/org/repo.git"
	var out bytes.Buffer
	con := console.NewWith(&out, &out, false, false)
	r := render.New(render.DefaultOptions(), con)
	ws := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	_, err := Project(ws, raw, r, con)
	if err == nil || err.Error() != "未找到 git，无法克隆 "+safe {
		t.Errorf("无 git 的错误 = %v", err)
	}
	_, err = Project(ws, "https://fixture-user:fixture-pass@example.invalid?fixture-query#fixture-fragment", r, con)
	if err == nil || err.Error() != "无法从地址推断仓库名：https://example.invalid" {
		t.Errorf("URL 没有路径时的错误 = %v", err)
	}
	if runtime.GOOS == "windows" {
		return // 下面的本地 git 替身需要 /bin/sh。
	}
	capture := filepath.Join(t.TempDir(), "git-argv")
	t.Setenv("CAPTURE_ARGV", capture)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >\"$CAPTURE_ARGV\"\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal(err)
	}
	_, err = Project(ws, raw, r, con)
	if err == nil || err.Error() != "克隆失败："+safe {
		t.Errorf("克隆失败错误 = %v", err)
	}
	dest := filepath.Join(ws, "repo")
	if text := out.String(); !strings.Contains(text, safe) || !strings.Contains(text, dest) || strings.Contains(text, "fixture-") {
		t.Errorf("克隆提示 = %q", text)
	}
	assertCloneArgs(t, capture, raw, dest)

	for _, tc := range []struct{ raw, name, display string }{
		{
			"git+ssh://fixture-login@host:2222/dir/repo.git#fixture-fragment/fixture-leaf.git",
			"fixture-leaf", "git+ssh://host:2222/dir/repo.git",
		},
		{
			"ssh+git://fixture-login@host/dir/repo.git?fixture-query/fixture-leaf.git",
			"fixture-leaf", "ssh+git://host/dir/repo.git",
		},
		{
			"ssh://fixture-login@host/dir/100%.git",
			"100%", "（无效的仓库地址）",
		},
		{
			"fixture-login@[::1]:repo#name.git",
			"repo#name", "[::1]:repo#name.git",
		},
		{
			"-fixture-login@[::1]:repo.git",
			"repo", "[::1]:repo.git",
		},
	} {
		out.Reset()
		_, err := Project(ws, tc.raw, r, con)
		if err == nil || err.Error() != "克隆失败："+tc.display {
			t.Errorf("Project(%q) 错误 = %v", tc.raw, err)
		}
		if text := out.String(); !strings.Contains(text, tc.display) || strings.Contains(text, "fixture-") {
			t.Errorf("Project(%q) 克隆提示 = %q", tc.raw, text)
		}
		assertCloneArgs(t, capture, tc.raw, filepath.Join(ws, tc.name))
	}
}

func assertCloneArgs(t *testing.T, capture, raw, dest string) {
	t.Helper()
	argv, err := os.ReadFile(capture)
	if err != nil || string(argv) != "clone\n--\n"+raw+"\n"+dest+"\n" {
		t.Errorf("git argv = %q, %v", argv, err)
	}
}

func TestProjectClonesLiteralFileURL(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("需要本机 git 以验证 file:// 克隆")
	}
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)

	for _, tc := range []struct{ label, source, name string }{
		{"hash", "repo.git#fixture-secret", "repo.git#fixture-secret"},
		{"percent", "100%.git", "100%"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, tc.source)
			if out, err := exec.Command(git, "init", "--bare", source).CombinedOutput(); err != nil {
				t.Fatalf("初始化本地测试仓库: %v\n%s", err, out)
			}
			path := filepath.ToSlash(dir)
			if !strings.HasPrefix(path, "/") {
				path = "/" + path // Windows 的 file URL 路径以 /C:/ 开头。
			}
			// 仅转义临时父目录；Git 把末段的 # 和非法 % 当成文件名的一部分。
			u := url.URL{Scheme: "file", Path: path}
			raw := u.String() + "/" + tc.source
			var out, gitOut bytes.Buffer
			con := console.NewWith(&out, &gitOut, false, false)
			r := render.New(render.DefaultOptions(), con)
			ws := t.TempDir()
			// 旧逻辑会把 #name 截掉并误用已存在的 repo。
			if err := os.Mkdir(filepath.Join(ws, "repo"), 0o755); err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(ws, tc.name)
			if got, err := Project(ws, raw, r, con); err != nil || got != want {
				t.Fatalf("真实克隆 = %q, %v, 想要 %q；git: %s", got, err, want, gitOut.String())
			}
			if info, err := os.Stat(filepath.Join(want, ".git")); err != nil || !info.IsDir() {
				t.Fatalf("目标无 .git 目录: %v", err)
			}
			if strings.Contains(out.String(), "fixture-secret") {
				t.Errorf("gowork 的克隆提示泄露路径后缀：%q", out.String())
			}

			out.Reset()
			t.Setenv("PATH", t.TempDir()) // 已存在正确同名目录时，不应再查找 git。
			if got, err := Project(ws, raw, r, con); err != nil || got != want || out.Len() != 0 {
				t.Fatalf("再次选择 = %q, %v，提示 %q", got, err, out.String())
			}
		})
	}
}

func TestProjectRejectsUnsafeRepoNames(t *testing.T) {
	var out bytes.Buffer
	con := console.NewWith(&out, &out, false, false)
	r := render.New(render.DefaultOptions(), con)
	ws := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	for _, raw := range []string{
		"file:///tmp/../", "ssh://host/repo.git?secret", "git@[::1]:dir:repo.git", "ssh://host/repo\x1b.git",
	} {
		if dest, err := Project(ws, raw, r, con); dest != "" || err == nil || !strings.HasPrefix(err.Error(), "无法从地址推断仓库名：") || strings.Contains(err.Error(), "secret") {
			t.Errorf("Project(%q) = %q, %v", raw, dest, err)
		}
	}
	if out.Len() != 0 {
		t.Errorf("不安全的路径产生克隆提示：%q", out.String())
	}
}

func TestValidRepoName(t *testing.T) {
	bad := []string{"", ".", "..", "a/b", `a\b`, "a:b", "a*b", "a?b", `a"b`, "a<b", "a>b", "a|b"}
	for _, n := range bad {
		if validRepoName(n) {
			t.Errorf("validRepoName(%q) = true, 想要 false", n)
		}
	}

	good := []string{"repo", ".hidden", "a b", "中文项目", "Hello-World"}
	for _, n := range good {
		if !validRepoName(n) {
			t.Errorf("validRepoName(%q) = false, 想要 true", n)
		}
	}
}
