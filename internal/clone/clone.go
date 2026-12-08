// Package clone 负责识别仓库地址、推断仓库名并调用 git 克隆。
package clone

import (
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"gowork/internal/console"
	"gowork/internal/project"
	"gowork/internal/render"
)

// scpLikePattern 分别捕获 [user@]host 和字面路径。方括号里的冒号
// 属于主机，不是路径分隔符。
var scpLikePattern = regexp.MustCompile(`^((?:[^/\\:@]+@)?(?:\[[^/\\\[\]]+\]|[^/\\:\[\]]+)):(.+)$`)

// 只用于脱敏：即使旧逻辑误认的地址不能用于克隆，也不回显旧逻辑曾隐藏的登录名。
var legacySCPLoginPattern = regexp.MustCompile(`^[^/\\:@]+@([^/\\:]+:.+)$`)

// IsURL 判断参数是不是仓库地址。支持的协议与 scp 形式算地址；
// 裸写域名（github.com/foo/bar）与单字母主机（C:\x 这类盘符）不认。
func IsURL(arg string) bool {
	if urlScheme(arg) != "" {
		return true
	}
	_, _, ok := splitSCP(arg)
	return ok
}

func urlScheme(s string) string {
	scheme, _, ok := strings.Cut(s, "://")
	if ok {
		switch scheme = strings.ToLower(scheme); scheme {
		case "https", "http", "ftp", "ftps", "ssh", "git+ssh", "ssh+git", "git", "file":
			return scheme
		}
	}
	return ""
}

func gitPathScheme(scheme string) bool {
	switch scheme {
	case "ssh", "git+ssh", "ssh+git", "git", "file":
		return true
	}
	return false
}

func splitSCP(raw string) (host, path string, ok bool) {
	if !windowsDrivePath(raw) {
		if parts := scpLikePattern.FindStringSubmatch(raw); parts != nil {
			return parts[1], parts[2], true
		}
	}
	return "", "", false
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
	if s := strings.TrimSpace(raw); urlScheme(s) != "" {
		u, err := url.Parse(s)
		if err != nil {
			return "（无效的仓库地址）" // Parse 的错误包含原地址，不可输出。
		}
		u.User = nil
		u.RawQuery, u.Fragment, u.RawFragment = "", "", ""
		u.ForceQuery = false
		return u.String()
	}
	if host, path, ok := splitSCP(raw); ok {
		if i := strings.LastIndexByte(host, '@'); i >= 0 {
			return host[i+1:] + ":" + path
		}
	} else if parts := legacySCPLoginPattern.FindStringSubmatch(raw); parts != nil {
		return parts[1]
	}
	return raw
}

// repoName 只从仓库路径推断目录名，保留原始路径的 Unicode 和百分号拼写。
func repoName(raw string) string {
	s := strings.TrimSpace(raw)
	if scheme := urlScheme(s); scheme != "" {
		_, authorityAndPath, _ := strings.Cut(s, "://")
		// HTTP(S) 和 FTP(S) 的查询和片段不属于路径。Git 原生 URL 则
		// 把 ?、# 视为路径字符，还允许不构成转义的 %；不走 net/url。
		if !gitPathScheme(scheme) {
			if _, err := url.Parse(s); err != nil {
				return ""
			}
			if end := strings.IndexAny(authorityAndPath, "?#"); end >= 0 {
				authorityAndPath = authorityAndPath[:end]
			}
		}
		if start := strings.IndexByte(authorityAndPath, '/'); start >= 0 {
			return repoLeaf(authorityAndPath[start:])
		}
		return ""
	}
	if _, path, ok := splitSCP(s); ok {
		return repoLeaf(path)
	}
	return ""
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
	return !strings.ContainsAny(name, `/\:*?"<>|`) && strings.IndexFunc(name, unicode.IsControl) < 0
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

	displayDest := dest
	if gitPathScheme(urlScheme(strings.TrimSpace(rawURL))) && strings.ContainsAny(rawURL, "?#") {
		// 地址提示仍隐藏 ?/# 之后的内容。不能从推断出的目录名把它们
		// 打印回来（分隔符之后可能还有 /，不一定出现在目录名里）。
		displayDest = filepath.Join(workspace, "（目录名已隐藏）")
	}
	r.CloneNotice(display, displayDest)

	// 让 git 直接占用当前控制台，进度条和凭据提示都能正常工作。
	cmd := exec.Command(git, "clone", "--", rawURL, dest)
	con.Attach(cmd)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("克隆失败：%s", display)
	}
	return dest, nil
}
