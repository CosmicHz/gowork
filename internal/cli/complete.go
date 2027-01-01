package cli

import (
	"fmt"
	"io"

	"gowork/internal/config"
	"gowork/internal/project"
)

// completeSubcommand 与跳转共用来源和范围。补全不输出扫描警告，避免混进候选。
func completeSubcommand(args []string, out io.Writer) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	if err := rejectSelectors("后", o); err != nil {
		return err
	}
	if o.flags.NArg() != 1 {
		return fmt.Errorf("用法: gowork complete <projects|scopes|indexes> [-s <名称> | -w <目录>]")
	}
	kind := o.flags.Arg(0)
	if kind != "projects" && kind != "scopes" && kind != "indexes" {
		return fmt.Errorf("不支持的补全项：%s\n可用: projects、scopes、indexes", kind)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	sources, err := projectSources(cfg, o.Workspace)
	if err != nil {
		return err
	}
	if kind == "scopes" {
		if sources.Main != "" {
			fmt.Fprintln(out, "main")
		}
		for _, name := range config.RegistryNames(sources.Workspaces) {
			fmt.Fprintln(out, name)
		}
		if len(sources.Standalone) != 0 {
			fmt.Fprintln(out, "standalone")
		}
		return nil
	}
	catalog, err := project.Scan(sources, o.Scope)
	if err != nil {
		return err
	}
	if kind == "indexes" {
		for i := range catalog.Projects {
			fmt.Fprintln(out, i+1)
		}
		return nil
	}
	writeProjectNames(catalog.Candidates, out)
	return nil
}

// 展示所有别名，但同名项目只补全一次；序号不依赖名称的个数。
func writeProjectNames(projects []project.Project, out io.Writer) {
	seen := make(map[string]bool)
	for _, p := range projects {
		if !seen[p.Name] {
			fmt.Fprintln(out, p.Name)
			seen[p.Name] = true
		}
	}
}
