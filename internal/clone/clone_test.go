package clone

import (
	"bytes"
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
	}
	for in, want := range cases {
		if got := repoName(in); got != want {
			t.Errorf("repoName(%q) = %q, 想要 %q", in, got, want)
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
	argv, err := os.ReadFile(capture)
	if err != nil || string(argv) != "clone\n"+raw+"\n"+dest+"\n" {
		t.Errorf("git argv = %q, %v", argv, err)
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
