package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"gowork/internal/config"
	"gowork/internal/console"
	"gowork/internal/project"
)

const registryUsage = `用法: gowork <workspace|project> <ACTION>

  add <PATH> [--as NAME] ...  登记一个或多个目录（--as 只绑定前一个路径）
  remove <NAME> ...           按完整名称移除登记
  remove --all                清空这一类登记（会再次确认，-f / -y 跳过）
  path <NAME>                 打印登记目录的绝对路径
  list                        列出工作区或项目（默认）
  help                        显示这段用法

需要登记以 - 开头的路径时，请在路径前使用 --。
登记附加工作区时，不能使用 main 或 standalone 作为名称。
`

// workspaceSubcommand 处理工作区登记管理命令。
func workspaceSubcommand(args []string, con *console.Console) error {
	return registrySubcommand("workspace", args, con)
}

// projectSubcommand 处理独立项目登记管理命令。
func projectSubcommand(args []string, con *console.Console) error {
	return registrySubcommand("project", args, con)
}

func registrySubcommand(scope string, args []string, con *console.Console) error {
	if len(args) == 0 {
		return listRegistry(scope, con)
	}
	switch args[0] {
	case "help", "-h", "--help":
		if len(args) != 1 {
			return errors.New(registryUsage)
		}
		con.Print(console.SourceDefault, registryUsage)
		return nil
	case "list":
		if len(args) != 1 {
			return errors.New(registryUsage)
		}
		return listRegistry(scope, con)
	case "add":
		return addRegistry(scope, args[1:], con)
	case "remove":
		return removeRegistry(scope, args[1:], con)
	case "path":
		return pathRegistry(scope, args[1:], con)
	default:
		return fmt.Errorf("不支持的登记操作：%s\n\n%s", args[0], registryUsage)
	}
}

// addRegistry 先完整解析并检查所有路径和名称，再一次性写入，避免半批成功。
func addRegistry(scope string, args []string, con *console.Console) error {
	if len(args) == 0 {
		return errors.New(registryUsage)
	}
	type pending struct {
		name string
		path string
	}
	var entries []pending
	literal := false
	for i := 0; i < len(args); {
		if !literal && args[i] == "--" {
			literal = true
			i++
			if i == len(args) {
				return errors.New(registryUsage)
			}
		}
		if args[i] == "" || !literal && strings.HasPrefix(args[i], "-") {
			return errors.New(registryUsage)
		}
		input := args[i]
		i++
		path, err := filepath.Abs(input)
		if err != nil {
			return fmt.Errorf("无法解析路径 %q：%w", input, err)
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			if err == nil {
				err = errors.New("不是目录")
			}
			return fmt.Errorf("登记路径无效 %q：%w", input, err)
		}
		name := filepath.Base(filepath.Clean(path))
		if !literal && i < len(args) && args[i] == "--as" {
			i++
			if i >= len(args) || strings.HasPrefix(args[i], "-") {
				return errors.New(registryUsage)
			}
			name = args[i]
			i++
		}
		entries = append(entries, pending{name: name, path: path})
	}
	values := make(map[string]string, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if err := config.ValidateRegistryName(entry.name, scope == "workspace"); err != nil {
			return fmt.Errorf("%s 的登记名 %q：%w，请用 --as 指定其他名称", entry.path, entry.name, err)
		}
		key := strings.ToLower(entry.name)
		if seen[key] {
			return fmt.Errorf("本批登记名重复：%s，请用 --as 指定其他名称", entry.name)
		}
		seen[key] = true
		values[entry.name] = entry.path
	}
	if err := config.AddRegistry(scope, values); err != nil {
		return registryError(err)
	}
	for _, entry := range entries {
		con.Println(console.SourceDefault, "已登记", scopeLabel(scope), "：", entry.name, " -> ", entry.path)
	}
	return nil
}

func removeRegistry(scope string, args []string, con *console.Console) error {
	var (
		all   bool
		force bool
		names []string
	)
	for _, arg := range args {
		switch arg {
		case "--all":
			if all {
				return errors.New(registryUsage)
			}
			all = true
		case "-f", "--force", "-y", "--yes":
			force = true
		default:
			if strings.HasPrefix(arg, "-") {
				return errors.New(registryUsage)
			}
			names = append(names, arg)
		}
	}
	if all && len(names) != 0 || !all && (len(names) == 0 || force) {
		return errors.New(registryUsage)
	}
	if all && !force {
		registry, err := config.LoadRegistry()
		if err != nil {
			return registryError(err)
		}
		count := len(registry.Projects)
		if scope == "workspace" {
			count = len(registry.Workspaces)
		}
		if count == 0 {
			con.Println(console.SourceDefault, scopeLabel(scope), "没有登记，无需修改")
			return nil
		}
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return exitCodeError{code: 1, err: errors.New("remove --all 需要交互确认；请在终端中运行，或加 -f / -y")}
		}
		con.Print(console.SourceDefault, fmt.Sprintf("确定要清空全部 %d 项%s登记吗？不会删除真实目录。[y/N] ", count, scopeLabel(scope)))
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if !confirmed(line) {
			con.Println(console.SourceDefault, "已取消")
			return nil
		}
	}
	count, err := config.RemoveRegistry(scope, names, all)
	if err != nil {
		return registryError(err)
	}
	if count == 0 {
		con.Println(console.SourceDefault, scopeLabel(scope), "没有登记，无需修改")
		return nil
	}
	if all {
		con.Println(console.SourceDefault, "已清空", scopeLabel(scope), "登记（", fmt.Sprint(count), "项）；真实目录未删除")
	} else {
		con.Println(console.SourceDefault, "已移除", scopeLabel(scope), "登记（", fmt.Sprint(count), "项）；真实目录未删除")
	}
	return nil
}

func pathRegistry(scope string, args []string, con *console.Console) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return errors.New(registryUsage)
	}
	r, err := config.LoadRegistry()
	if err != nil {
		return registryError(err)
	}
	values := r.Projects
	if scope == "workspace" {
		values = r.Workspaces
	}
	path, ok := values[args[0]]
	if !ok {
		return exitCodeError{code: 1, err: fmt.Errorf("未登记的%s：%s", scopeLabel(scope), args[0])}
	}
	con.Println(console.SourceRaw, path)
	return nil
}

func listRegistry(scope string, con *console.Console) error {
	r, err := config.LoadRegistry()
	if err != nil {
		return registryError(err)
	}
	if scope == "workspace" {
		return listWorkspaces(r, con)
	}
	return listProjects(r, con)
}

func listWorkspaces(r config.Registry, con *console.Console) error {
	mainPath, err := configuredMainWorkspace()
	if err != nil {
		return configError(err)
	}
	if mainPath == "" {
		con.Println(console.SourceDefault, "主工作区：未配置")
	} else {
		con.Println(console.SourceDefault, "主工作区：", pathWithStatus(mainPath))
	}
	names := config.RegistryNames(r.Workspaces)
	if len(names) == 0 {
		con.Println(console.SourceDefault, "附加工作区：无")
		return nil
	}
	for _, name := range names {
		con.Println(console.SourceDefault, "附加工作区 ", name, "：", pathWithStatus(r.Workspaces[name]))
	}
	return nil
}

func listProjects(r config.Registry, con *console.Console) error {
	names := config.RegistryNames(r.Projects)
	if len(names) == 0 {
		con.Println(console.SourceDefault, "独立项目：无")
	} else {
		for _, name := range names {
			con.Println(console.SourceDefault, "独立项目 ", name, "：", pathWithStatus(r.Projects[name]))
		}
	}

	// 独立项目已经逐项显示（包含失效项），这里只扫描会自动发现项目的来源。
	main, err := configuredMainWorkspace()
	if err != nil {
		return configError(err)
	}
	catalog, err := project.Scan(project.Sources{Main: main, Workspaces: r.Workspaces}, "")
	if err != nil {
		return err
	}
	for _, item := range catalog.Candidates {
		con.Println(console.SourceDefault, "自动发现 ", project.ScopeLabel(item.Scope), "/", item.Name, "：", item.Path)
	}
	for _, w := range catalog.Warnings {
		con.Println(console.SourceWarning, w.Message)
	}
	if len(catalog.Candidates) == 0 {
		con.Println(console.SourceDefault, "自动发现：无")
	}
	return nil
}

func configuredMainWorkspace() (string, error) {
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	if path := cfg.MainWorkspace(); path != "" {
		return filepath.Abs(path)
	}
	return "", nil
}

func pathWithStatus(path string) string {
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return path + " [失效]"
	}
	return path
}

func scopeLabel(scope string) string {
	if scope == "workspace" {
		return "附加工作区"
	}
	return "独立项目"
}

func registryError(err error) error {
	if errors.Is(err, config.ErrWrite) {
		return exitCodeError{code: 1, err: err}
	}
	return err
}
