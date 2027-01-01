// Package project 负责扫描工作区、解析目标目录与读取 git 状态。
package project

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Project 是一个可跳转的项目。Name 可以是登记名，不一定等于 Path 的最后一段。
type Project struct {
	Name  string
	Mod   time.Time
	Path  string
	Scope string // main、附加工作区名或 standalone
}

// Warning 是一组在仪表盘下方展示的提示：Message 是首行，Details 逐行缩进列出。
type Warning struct {
	Message string
	Details []string
}

// IndexPattern 匹配 -1 / -2 / ... 形式的“按最近修改排序的第 N 个项目”。
// cli 校验索引写法时也用它，避免两处各写一份。
var IndexPattern = regexp.MustCompile(`^-(\d+)$`)

// IndexValuePattern 匹配 -1=5 这类给索引短选项赋值的写法；索引短选项不接受取值。
var IndexValuePattern = regexp.MustCompile(`^-(\d+)=`)

// LongIndexPattern 匹配 --12 这类把索引写成双横线的笔误。
var LongIndexPattern = regexp.MustCompile(`^--(\d+)$`)

// ScopeLabel 返回展示用的来源名称，不用于解析参数或生成跳转命令。
func ScopeLabel(scope string) string {
	switch scope {
	case "main":
		return "主工作区"
	case "standalone":
		return "独立项目"
	default:
		return scope
	}
}

// Sources 由调用方提供。独立项目按登记名查找，不扫描其子目录。
type Sources struct {
	Main       string
	Workspaces map[string]string
	Standalone map[string]string
}

// Catalog 是一次扫描的结果。Projects 用于分配序号，Candidates 保留同一目录的各个入口。
type Catalog struct {
	Root       string // 全局时为主工作区，限定时为所选工作区；没有可用根目录时为空
	Projects   []Project
	Candidates []Project
	Warnings   []Warning

	scope       string
	roots       []scopeRoot
	actualRoots map[string]string // 只记录别名工作区，不给每个普通目录单独存一份
	aliases     map[string]string // 链接或独立登记的路径与实际路径不同时才记录
}

type scopeRoot struct {
	scope, path, actual string
}

// Scan 按主区、附加区、独立项目的顺序扫描，同类来源按名称排序。
// 全局扫描跳过不可用的来源；明确指定工作区时不回退到其他来源。
func Scan(s Sources, scope string) (Catalog, error) {
	c := Catalog{scope: scope}
	switch scope {
	case "":
		if s.Main != "" {
			if err := c.scanWorkspace("main", s.Main); err != nil {
				c.Warnings = append(c.Warnings, Warning{Message: err.Error()})
			}
		}
		for _, name := range slices.Sorted(maps.Keys(s.Workspaces)) {
			if err := c.scanWorkspace(name, s.Workspaces[name]); err != nil {
				c.Warnings = append(c.Warnings, Warning{Message: err.Error()})
			}
		}
	case "standalone":
		// 独立项目集合没有共同的根目录。
	default:
		root, ok := s.Workspaces[scope]
		if scope == "main" {
			root, ok = s.Main, s.Main != ""
			if !ok {
				return Catalog{}, fmt.Errorf("未配置主工作区")
			}
		}
		if !ok {
			return Catalog{}, fmt.Errorf("未知来源：%q", scope)
		}
		if err := c.scanWorkspace(scope, root); err != nil {
			return Catalog{}, err
		}
	}
	if scope == "" || scope == "standalone" {
		for _, name := range slices.Sorted(maps.Keys(s.Standalone)) {
			path := s.Standalone[name]
			info, err := os.Stat(path)
			if err != nil || !info.IsDir() {
				c.Warnings = append(c.Warnings, Warning{Message: fmt.Sprintf("独立项目 %s 的目录不可用：%s", name, path)})
				continue
			}
			path = filepath.Clean(path)
			actual := realPath(path)
			c.roots = append(c.roots, scopeRoot{"standalone", path, actual})
			c.add(Project{Name: name, Mod: info.ModTime(), Path: path, Scope: "standalone"}, actual)
		}
	}
	c.sortProjects()
	return c, nil
}

func (c *Catalog) scanWorkspace(scope, root string) error {
	if root == "" {
		return fmt.Errorf("%s 未配置根目录", ScopeLabel(scope))
	}
	path, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("%s 的路径不可用：%s：%w", ScopeLabel(scope), root, err)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Errorf("%s 的目录不可用：%s：%w", ScopeLabel(scope), path, err)
	}
	if scope == "main" || c.scope == scope {
		c.Root = path
	}
	actualRoot := realPath(path)
	c.roots = append(c.roots, scopeRoot{scope, path, actualRoot})
	if actualRoot != path {
		if c.actualRoots == nil {
			c.actualRoots = make(map[string]string)
		}
		c.actualRoots[scope] = actualRoot
	}
	c.Candidates = slices.Grow(c.Candidates, len(entries))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		// 普通目录沿用 DirEntry 的元数据；只对链接、junction 等额外跟随目标。
		child := filepath.Join(path, e.Name())
		actual := child
		var info os.FileInfo
		if e.IsDir() {
			info, err = e.Info()
			if err != nil {
				continue
			}
		} else {
			info, err = os.Stat(child)
			if err != nil || !info.IsDir() {
				continue
			}
			actual = realPath(child)
		}
		c.add(Project{Name: e.Name(), Mod: info.ModTime(), Path: child, Scope: scope}, actual)
	}
	return nil
}

func realPath(path string) string {
	actual, err := filepath.EvalSymlinks(path)
	if err != nil {
		actual = filepath.Clean(path)
	}
	if runtime.GOOS != "windows" {
		return actual
	}
	// Windows 的 junction 可能只标为 ModeIrregular，EvalSymlinks 不会跟随。
	// 它出现在路径中间时，先解析父目录，再处理最后一段。
	if parent := filepath.Dir(actual); err != nil && parent != actual {
		actual = filepath.Join(realPath(parent), filepath.Base(actual))
	}
	if target, err := os.Readlink(actual); err == nil {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(actual), target)
		}
		if resolved, err := filepath.EvalSymlinks(target); err == nil {
			return resolved
		}
		return filepath.Clean(target)
	}
	return actual
}

func (c *Catalog) add(p Project, actual string) {
	c.Candidates = append(c.Candidates, p)
	if actual != p.Path {
		if c.aliases == nil {
			c.aliases = make(map[string]string)
		}
		c.aliases[p.Path] = actual
	}
}

func (c Catalog) key(p Project) string {
	if actual, ok := c.aliases[p.Path]; ok {
		return actual
	}
	if root, ok := c.actualRoots[p.Scope]; ok {
		return filepath.Join(root, p.Name)
	}
	return p.Path
}

func (c *Catalog) sortProjects() {
	sort.SliceStable(c.Candidates, func(i, j int) bool {
		return c.Candidates[i].Mod.After(c.Candidates[j].Mod)
	})
	// 单个普通工作区不需要额外分配列表或逐项去重。
	if len(c.roots) <= 1 && len(c.aliases) == 0 {
		c.Projects = c.Candidates
		return
	}
	seen := make(map[string]bool, len(c.Candidates))
	for _, p := range c.Candidates {
		key := c.key(p)
		if !seen[key] {
			seen[key] = true
			c.Projects = append(c.Projects, p)
		}
	}
}

// List 保留单工作区的全部入口；工作区不存在时返回 nil。
func List(root string) []Project {
	c, _ := Scan(Sources{Main: root}, "main")
	return c.Candidates
}

// IsRelativePath 只识别显式的当前目录或上级目录写法，不把普通项目名当路径。
func IsRelativePath(want string) bool {
	return want == "." || want == ".." || strings.HasPrefix(want, "./") || strings.HasPrefix(want, "../") ||
		runtime.GOOS == "windows" && (strings.HasPrefix(want, `.\`) || strings.HasPrefix(want, `..\`))
}

// Resolve 把用户输入解析成绝对目录，并返回需要在仪表盘下方展示的警告。
func Resolve(workspace, want string, projects []Project) (string, []Warning, error) {
	return resolve(workspace, want, projects, true)
}

// ResolveWithoutIndex 与 Resolve 相同，但不把 -N 解释成索引。
// 用于项目名来自 `--` 之后的情况：`work -- -1` 按普通名字匹配 -1。
func ResolveWithoutIndex(workspace, want string, projects []Project) (string, []Warning, error) {
	return resolve(workspace, want, projects, false)
}

func resolve(workspace, want string, projects []Project, allowIndex bool) (string, []Warning, error) {
	// 旧接口允许直接指定未列出的目录，也接受只填了 Name 的项目列表。
	if want != "" && !IsRelativePath(want) && (!allowIndex || !IndexPattern.MatchString(want)) {
		if target := filepath.Join(workspace, want); IsDir(target) {
			return target, nil, nil
		}
	}
	c := Catalog{Root: workspace, Projects: projects, Candidates: projects}
	cwd, _ := os.Getwd()
	p, warnings, err := c.Resolve(want, cwd, "", allowIndex)
	return p.Path, warnings, err
}

// Resolve 用于解析项目名称并返回匹配过程中产生的警告。
func (c Catalog) Resolve(want, cwd, policy string, allowIndex bool) (Project, []Warning, error) {
	if want == "" {
		if c.scope == "standalone" {
			return Project{}, nil, fmt.Errorf("独立项目没有共同的根目录，请指定项目名或最近项目序号")
		}
		if c.Root == "" {
			return Project{}, nil, fmt.Errorf("未配置或无法访问主工作区，请指定项目或用 -s 选择工作区")
		}
		scope := c.scope
		if scope == "" {
			scope = "main"
		}
		return c.target(Project{Path: c.Root, Scope: scope}, nil)
	}
	if allowIndex {
		if m := IndexPattern.FindStringSubmatch(want); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil || n < 1 || n > len(c.Projects) {
				return Project{}, nil, fmt.Errorf("最近项目序号超出范围，有效范围：1-%d", len(c.Projects))
			}
			var warnings []Warning
			if w, ok := c.indexCollisionWarning(want); ok {
				warnings = append(warnings, w)
			}
			return c.target(c.Projects[n-1], warnings)
		}
	}

	// 显式路径只查文件系统，目标缺失时也不回退到登记名或前缀。
	if IsRelativePath(want) {
		if cwd == "" {
			return Project{}, nil, fmt.Errorf("无法确定当前目录，不能解析相对路径 %q", want)
		}
		path := filepath.Join(cwd, want)
		return c.target(Project{Name: filepath.Base(path), Path: path, Scope: c.currentScope(path)}, nil)
	}

	name := want
	var hits []Project
	for _, p := range c.Candidates {
		if p.Name == name {
			hits = append(hits, p)
		}
	}
	if len(hits) == 0 {
		hits = prefixMatches(c.Candidates, name)
	}
	if len(hits) == 0 {
		if c.Root != "" && len(c.roots) <= 1 {
			return Project{}, nil, fmt.Errorf("目录不存在：%s", filepath.Join(c.Root, want))
		}
		return Project{}, nil, fmt.Errorf("项目不存在：%s", want)
	}
	if p, ok := c.uniqueTarget(hits, ""); ok {
		return c.target(p, nil)
	}

	sameName, sameScope := true, true
	for _, p := range hits[1:] {
		sameName = sameName && p.Name == hits[0].Name
		sameScope = sameScope && p.Scope == hits[0].Scope
	}
	if sameName {
		return c.resolveName(want, cwd, policy, hits)
	}
	if !sameScope {
		return Project{}, nil, ambiguityError(want, hits)
	}
	// prefixMatches 已按名字排序，等长时保留字典序靠前的项目。
	shortest := hits[0]
	details := make([]string, len(hits))
	for i, p := range hits {
		if len(p.Name) < len(shortest.Name) {
			shortest = p
		}
		details[i] = p.Name
	}
	return c.target(shortest, []Warning{{
		Message: fmt.Sprintf("前缀 '%s' 匹配到多个项目，跳转到最短匹配：", want),
		Details: details,
	}})
}

func (c Catalog) target(p Project, warnings []Warning) (Project, []Warning, error) {
	if p.Path == "" && p.Name != "" && len(c.roots) == 0 {
		p.Path = filepath.Join(c.Root, p.Name) // 兼容旧接口传入的项目列表
	}
	if !IsDir(p.Path) {
		return Project{}, nil, fmt.Errorf("目录不存在：%s", p.Path)
	}
	return p, warnings, nil
}

// uniqueTarget 判断命中的入口是否都指向同一目录。scope 为空时不限制来源。
func (c Catalog) uniqueTarget(hits []Project, scope string) (Project, bool) {
	var first Project
	for _, p := range hits {
		if scope != "" && p.Scope != scope {
			continue
		}
		if first.Name == "" {
			first = p
		} else if p.Path == "" || c.key(first) != c.key(p) {
			return Project{}, false
		}
	}
	return first, first.Name != ""
}

func (c Catalog) resolveName(want, cwd, policy string, hits []Project) (Project, []Warning, error) {
	var preferred string
	switch policy {
	case "", "current":
		preferred = c.currentScope(cwd)
	case "main":
		preferred = "main"
	}
	if preferred != "" {
		if p, ok := c.uniqueTarget(hits, preferred); ok {
			return c.target(p, []Warning{{
				Message: fmt.Sprintf("项目 %q 在多个来源中同名，已选择 %s：%s", want, ScopeLabel(p.Scope), p.Path),
				Details: choiceDetails(hits),
			}})
		}
	}
	return Project{}, nil, ambiguityError(want, hits)
}

// currentScope 按路径分量判断归属，嵌套时只认最深的根；同深度有多个来源则不猜。
func (c Catalog) currentScope(cwd string) string {
	if cwd == "" {
		return ""
	}
	// 先按调用方看到的路径判断，避免工作区中的链接把 cwd 带到区外。
	// 若 shell 已把链接展开，改用实际路径再尝试一次。
	for _, actual := range []bool{false, true} {
		if actual {
			cwd = realPath(cwd)
		}
		var scope string
		var depth int
		for _, root := range c.roots {
			path := root.path
			if actual {
				path = root.actual
			}
			rel, err := filepath.Rel(path, cwd)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			if len(path) > depth {
				depth, scope = len(path), root.scope
			} else if len(path) == depth && root.scope != scope {
				scope = ""
			}
		}
		if depth != 0 {
			return scope
		}
	}
	return ""
}

func ambiguityError(want string, hits []Project) error {
	return fmt.Errorf("项目 %q 匹配到多个目录，请用 -s 限定来源：\n  %s", want, strings.Join(choiceDetails(hits), "\n  "))
}

// LiteralName 给出不会被当作选项、索引或仓库地址的项目名写法。
// 给终止符加引号，避免被 PowerShell 函数吞掉。
func (p Project) LiteralName() string {
	if strings.HasPrefix(p.Name, "-") || strings.Contains(p.Name, ":") {
		return "'--' " + shellWord(p.Name)
	}
	return shellWord(p.Name)
}

// JumpSyntax 返回能按项目名跳到该项目的参数写法，不含 work 本身。
func (p Project) JumpSyntax() string {
	if p.Scope == "" {
		return p.LiteralName()
	}
	return "-s " + shellWord(p.Scope) + " " + p.LiteralName()
}

func choiceDetails(hits []Project) []string {
	details := make([]string, len(hits))
	for i, p := range hits {
		details[i] = fmt.Sprintf("%s：%s（%s）", ScopeLabel(p.Scope), p.Path, p.JumpSyntax())
	}
	return details
}

var simpleWord = regexp.MustCompile(`^[\p{L}\p{N}_.\-/]+$`)

func shellWord(s string) string {
	if simpleWord.MatchString(s) {
		return s
	}
	if runtime.GOOS == "windows" {
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

// indexCollisionWarning 在输入是 -N 索引、且工作区里有同名或同前缀目录时给出提示。
// 同名与同前缀是两个独立类别：前者可以只有一个，后者可以同时有多个，甚至并存。
func (c Catalog) indexCollisionWarning(token string) (Warning, bool) {
	hits := prefixMatches(c.Candidates, token)
	if len(hits) == 0 {
		return Warning{}, false
	}
	// 单一来源（包括 -w 临时工作区）不加 -s：-s 与 -w 互斥，且临时目录不是配置里的主工作区。
	// 多来源或显式限定范围时才需要 -s 来复现同一目标。
	includeScope := c.scope != "" || len(c.roots) > 1
	details := make([]string, len(hits))
	for i, p := range hits {
		arg := p.LiteralName()
		if includeScope && p.Scope != "" {
			arg = "-s " + shellWord(p.Scope) + " " + arg
		}
		details[i] = fmt.Sprintf("%s：%s（%s）", ScopeLabel(p.Scope), p.Path, arg)
	}
	return Warning{
		Message: fmt.Sprintf("%q 同时是最近项目序号的写法，有同名或同前缀的项目；当前按序号解析", token),
		Details: details,
	}, true
}

// prefixMatches 返回名称以 prefix 开头的项目，按名称升序排列。
func prefixMatches(projects []Project, prefix string) []Project {
	lower := strings.ToLower(prefix)
	var hits []Project
	for _, p := range projects {
		if strings.HasPrefix(strings.ToLower(p.Name), lower) {
			hits = append(hits, p)
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		return strings.ToLower(hits[i].Name) < strings.ToLower(hits[j].Name)
	})
	return hits
}

// IsDir 判断路径是否是指向目录的路径；符号链接会被跟随。
func IsDir(path string) bool {
	info, err := os.Stat(path) // Stat 会跟随符号链接
	return err == nil && info.IsDir()
}

// GitInfo 汇报当前分支与未提交条目数；不是 git 仓库时返回 false。
func GitInfo(target string) (string, int, bool) {
	// .git 在 worktree 场景下是文件而不是目录，所以只判断存在。
	if _, err := os.Stat(filepath.Join(target, ".git")); err != nil {
		return "", 0, false
	}
	// LookPath 会逐个扫描 PATH，所以只做一次；
	// 之后用绝对路径调用，exec.Command 才不会自己再解析一遍。
	git, err := exec.LookPath("git")
	if err != nil {
		return "", 0, false
	}

	// 一条命令同时拿到分支与变更
	out, err := exec.Command(git, "-C", target, "status", "--porcelain=v2", "--branch").Output()
	if err != nil {
		return "", 0, false
	}

	branch := "detached"
	changes := 0
	for _, line := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(line, "# branch.head "):
			// 分离头指针时这里就是 "(detached)"，保持原来的显示。
			if name := strings.TrimSpace(strings.TrimPrefix(line, "# branch.head ")); name != "" && name != "(detached)" {
				branch = name
			}
		case line == "" || strings.HasPrefix(line, "#"):
			// 头部元信息（branch.oid、branch.upstream 等）不算变更。
		default:
			changes++
		}
	}
	return branch, changes, true
}
