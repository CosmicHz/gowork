package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"gowork/internal/config"
	"gowork/internal/console"
)

// configUsage 是 config 子命令的用法说明；参数不对时原样返回。
// 顶层帮助只写一行并指向 `gowork config help`，所以完整用法留在这里。
const configUsage = `用法: gowork config <ACTION>

  list               列出所有配置项及其当前值（默认）
  get <KEY>          打印一项配置
  set <KEY> <VALUE>  修改一项配置
  unset <KEY>        删除一项配置，恢复默认值
  unset --all        删除全部配置（会再次确认，-f / -y 跳过）
  path               打印配置文件路径
  help               显示这段用法
`

// configSubcommand 处理 `gowork config`，让用户不必手写 TOML。
// 只读旁路，写完就返回，不渲染仪表盘。
func configSubcommand(args []string, con *console.Console) error {
	if len(args) == 0 {
		return listConfig(con)
	}
	switch args[0] {
	case "help", "-h", "--help":
		if len(args) > 1 {
			return errors.New(configUsage)
		}
		con.Print(console.SourceDefault, configUsage)
		return nil
	case "list":
		if len(args) > 1 {
			return errors.New(configUsage)
		}
		return listConfig(con)
	case "get":
		if len(args) != 2 {
			return errors.New(configUsage)
		}
		v, err := config.Get(args[1])
		if err != nil {
			return configError(err)
		}
		con.Println(console.SourceDefault, args[1]+" = "+v)
		return nil
	case "set":
		if len(args) != 3 {
			return errors.New(configUsage)
		}
		if err := config.Set(args[1], args[2]); err != nil {
			return configError(err)
		}
		return printConfigValue(args[1], con)
	case "unset":
		return unsetConfig(args[1:], con)
	case "path":
		if len(args) > 1 {
			return errors.New(configUsage)
		}
		path, err := config.Path()
		if err != nil {
			return configError(err)
		}
		con.Println(console.SourceDefault, path)
		return nil
	default:
		return fmt.Errorf("不支持的配置操作：%s\n\n%s", args[0], configUsage)
	}
}

// unsetConfig 解析 unset 的参数：一项键，或 --all 加可选的跳过确认开关。
// 参数形状比较自由（-f / -y 可以写在前面或后面），所以单独手写解析。
func unsetConfig(args []string, con *console.Console) error {
	var (
		key   string
		all   bool
		force bool
	)
	for _, arg := range args {
		switch arg {
		case "--all":
			all = true
		case "-f", "--force", "-y", "--yes":
			force = true
		default:
			if strings.HasPrefix(arg, "-") || key != "" {
				return errors.New(configUsage)
			}
			key = arg
		}
	}
	if all {
		if key != "" {
			return errors.New(configUsage)
		}
		return unsetAllConfig(con, force)
	}
	if key == "" || force {
		// 没给键，或把跳过确认的开关用在了单项 unset 上。
		return errors.New(configUsage)
	}
	if err := config.Unset(key); err != nil {
		return configError(err)
	}
	return printConfigValue(key, con)
}

// unsetAllConfig 删除全部配置；这是不可撤销操作，默认在终端里再次确认，
// -f / -y 明确跳过。跳过时不再检查终端，方便脚本调用。
func unsetAllConfig(con *console.Console, force bool) error {
	path, err := config.Path()
	if err != nil {
		return configError(err)
	}
	if !force {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return exitCodeError{code: 1, err: errors.New("unset --all 需要交互确认；请在终端中运行，或加 -f / -y")}
		}

		con.Print(console.SourceDefault, "确定要删除全部配置（"+path+"）吗？该操作不可撤销。[y/N] ")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if !confirmed(line) {
			con.Println(console.SourceDefault, "已取消")
			return nil
		}
	}

	path, removed, err := config.UnsetAll()
	if err != nil {
		return configError(err)
	}
	if !removed {
		con.Println(console.SourceDefault, "配置文件不存在，已经是默认配置："+path)
		return nil
	}
	con.Println(console.SourceDefault, "已删除配置文件，所有配置恢复默认值："+path)
	return nil
}

// confirmed 只把明确的 y / yes 当作同意；空输入、EOF 与其它内容都按拒绝处理。
func confirmed(line string) bool {
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

func listConfig(con *console.Console) error {
	entries, err := config.Entries()
	if err != nil {
		return configError(err)
	}
	for _, e := range entries {
		con.Println(console.SourceDefault, e.Key+" = "+e.Value)
	}
	return nil
}

// printConfigValue 在修改后回显这一项，让用户直接看到结果（或恢复后的默认值）。
func printConfigValue(key string, con *console.Console) error {
	v, err := config.Get(key)
	if err != nil {
		return configError(err)
	}
	con.Println(console.SourceDefault, key+" = "+v)
	return nil
}

// configError 把写盘失败归为业务错误（退出码 1），键或值不合法按参数错误（退出码 2）。
func configError(err error) error {
	if errors.Is(err, config.ErrWrite) {
		return exitCodeError{code: 1, err: err}
	}
	return err
}
