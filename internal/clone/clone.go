// Package clone 负责识别仓库地址、推断仓库名并调用 git 克隆。
package clone

import (
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"gowork/internal/console"
	"gowork/internal/project"
	"gowork/internal/render"
)

// scpLikePattern 匹配 git 的 scp 形式地址：可带用户名的 [user@]host:path。
// 与 git 一致，用户名可以省略（如 github.com:owner/repo.git）。
var scpLikePattern = regexp.MustCompile(`^([^/\\:@]+@)?[^/\\:]+:.+$`)

// urlSchemes 是 git 认的协议。带 + 的两个是 git 对 ssh 的别名。
var urlSchemes = []string{
	"https://", "http://", "ssh://", "git://", "ftp://", "ftps://",
	"git+ssh://", "ssh+git://", "file://",
}

// IsURL 判断参数是不是仓库地址。判定范围与 git 自身保持一致：
// 带协议的 URL 与 scp 形式算地址；裸写域名（github.com/foo/bar）与
// 单字母主机（C:\x 这类盘符路径）不认。
func IsURL(arg string) bool {
	if scpLikePattern.MatchString(arg) && !windowsDrivePath(arg) {
		return true
	}
	return hasURLScheme(arg)
}

func hasURLScheme(arg string) bool {
	lower := strings.ToLower(arg)
	for _, scheme := range urlSchemes {
		if strings.HasPrefix(lower, scheme) {
			return true
		}
	}
	return false
}

// windowsDrivePath 匹配 C:\x、C:/x、C:relative 这类盘符写法。
// git 把单字母主机当盘符处理成本地路径，我们照做。
func windowsDrivePath(s string) bool {
	if len(s) < 2 || s[1] != ':' {
		return false
	}
	c := s[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// DisplayURL 返回可放进 gowork 自建消息的地址。scp 的冒号之后是字面路径，
// 不是 URL 的 query/fragment，不改写；冒号之前的登录名则不显示。
func DisplayURL(raw string) string {
	if hasURLScheme(raw) {
		u, err := url.Parse(raw)
		if err != nil {
			return "（无效的仓库地址）" // Parse 的错误包含原地址，不可输出。
		}
		u.User = nil
		u.RawQuery, u.Fragment, u.RawFragment = "", "", ""
		u.ForceQuery = false
		return u.String()
	}
	if scpLikePattern.MatchString(raw) && !windowsDrivePath(raw) {
		host, path, _ := strings.Cut(raw, ":")
		if i := strings.LastIndexByte(host, '@'); i >= 0 {
			return host[i+1:] + ":" + path
		}
	}
	return raw
}

// repoName 只从仓库路径推断目录名，不把 URL 的主机、凭据或 query/fragment 当路径。
func repoName(raw string) string {
	s := strings.TrimSpace(raw)
	if hasURLScheme(s) {
		if _, err := url.Parse(s); err != nil {
			return ""
		}
		// 保留原始路径的中文和百分号编码；不要把 %2F 当成分隔符。
		_, authorityAndPath, _ := strings.Cut(s, "://")
		if end := strings.IndexAny(authorityAndPath, "?#"); end >= 0 {
			authorityAndPath = authorityAndPath[:end]
		}
		if start := strings.IndexByte(authorityAndPath, '/'); start >= 0 {
			return repoLeaf(authorityAndPath[start:])
		}
		return ""
	}
	// scp 只有第一个冒号分隔主机与路径；后面的冒号属于路径。
	if _, path, ok := strings.Cut(s, ":"); ok {
		s = path
	}
	return repoLeaf(s)
}

func repoLeaf(s string) string {
	s = strings.TrimRight(s, "/")
	return strings.TrimSuffix(s[strings.LastIndexByte(s, '/')+1:], ".git")
}

// validRepoName 挡住 . / .. / 路径分隔符等会跑出工作区的名字。
func validRepoName(name string) bool {
	switch name {
	case "", ".", "..":
		return false
	}
	return !strings.ContainsAny(name, `/\:*?"<>|`)
}

// Project 把仓库克隆到工作区并返回目标目录。
// 目录已存在时什么都不做，直接进去，所以重复执行是幂等的。
func Project(workspace, rawURL string, r *render.Renderer, con *console.Console) (string, error) {
	if !project.IsDir(workspace) {
		return "", fmt.Errorf("目录不存在：%s", workspace)
	}

	display := DisplayURL(rawURL)
	name := repoName(rawURL)
	if !validRepoName(name) {
		return "", fmt.Errorf("无法从地址推断仓库名：%s", display)
	}

	dest := filepath.Join(workspace, name)
	if project.IsDir(dest) {
		return dest, nil
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return "", fmt.Errorf("未找到 git，无法克隆 %s", display)
	}

	r.CloneNotice(display, dest)

	// 让 git 直接占用当前控制台，进度条和凭据提示都能正常工作。
	cmd := exec.Command(git, "clone", rawURL, dest)
	con.Attach(cmd)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("克隆失败：%s", display)
	}
	return dest, nil
}
