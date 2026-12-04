package cli

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"gowork/internal/config"
	"gowork/internal/console"
)

// isolateConfigDir 把用户配置目录指到临时目录，避免读写本机真实配置。
func isolateConfigDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)         // Windows
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux
	t.Setenv("HOME", dir)            // macOS
}

func TestConfigSubcommandSetGetListUnset(t *testing.T) {
	isolateConfigDir(t)
	var out bytes.Buffer
	con := console.NewWith(&out, io.Discard, false, false)

	run := func(args ...string) string {
		t.Helper()
		out.Reset()
		handled, err := runSubcommand(append([]string{"gowork"}, args...), con)
		if !handled {
			t.Fatalf("%v 应当被当作子命令", args)
		}
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return out.String()
	}

	if got, want := run("config", "set", "indent", "5"), "indent = 5\n"; got != want {
		t.Errorf("set 输出 = %q, 想要 %q", got, want)
	}
	if got, want := run("config", "get", "indent"), "indent = 5\n"; got != want {
		t.Errorf("get 输出 = %q, 想要 %q", got, want)
	}
	if got := run("config"); !strings.Contains(got, "indent = 5") {
		t.Errorf("无参数时应列出配置：%q", got)
	}
	if got := run("config", "list"); !strings.Contains(got, "disk.warn_gb = 10.0") {
		t.Errorf("list 应显示默认值：%q", got)
	}
	if got, want := run("config", "path"), mustConfigPath(t)+"\n"; got != want {
		t.Errorf("path 输出 = %q, 想要 %q", got, want)
	}
	if got, want := run("config", "unset", "indent"), "indent = 3\n"; got != want {
		t.Errorf("unset 应回显默认值：%q, 想要 %q", got, want)
	}
	if got := run("config"); !strings.Contains(got, "indent = 3") {
		t.Errorf("unset 后应显示默认值：%q", got)
	}
}

// TestConfigUnsetAllForce 钉住 -f / -y 跳过确认，且开关写在 --all 前后都行。
func TestConfigUnsetAllForce(t *testing.T) {
	cases := [][]string{
		{"config", "unset", "--all", "-y"},
		{"config", "unset", "-f", "--all"},
	}
	for _, args := range cases {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			isolateConfigDir(t)
			var out bytes.Buffer
			con := console.NewWith(&out, io.Discard, false, false)

			if handled, err := runSubcommand([]string{"gowork", "config", "set", "indent", "5"}, con); !handled || err != nil {
				t.Fatalf("准备配置文件失败：%v, %v", handled, err)
			}
			if _, err := os.Stat(mustConfigPath(t)); err != nil {
				t.Fatalf("set 后应存在配置文件：%v", err)
			}

			out.Reset()
			handled, err := runSubcommand(append([]string{"gowork"}, args...), con)
			if !handled || err != nil {
				t.Fatalf("%v = %v, %v；想要 handled 且无错误", args, handled, err)
			}
			if !strings.Contains(out.String(), "已删除配置文件") {
				t.Errorf("输出 = %q, 想要包含「已删除配置文件」", out.String())
			}
			if _, err := os.Stat(mustConfigPath(t)); !os.IsNotExist(err) {
				t.Errorf("跳过后应删除配置文件：%v", err)
			}
		})
	}
}

// TestConfigUnsetAllNeedsTerminal 钉住 unset --all 不能在非交互环境直接执行。
func TestConfigUnsetAllNeedsTerminal(t *testing.T) {
	isolateConfigDir(t)
	con := console.NewWith(io.Discard, io.Discard, false, false)

	handled, err := runSubcommand([]string{"gowork", "config", "unset", "--all"}, con)
	if !handled {
		t.Fatal("config 应当被当作子命令")
	}
	if err == nil || !strings.Contains(err.Error(), "终端") {
		t.Errorf("非终端环境应要求交互确认：%v", err)
	}
}

// TestConfirmed 钉住只有明确的 y / yes 才算同意，其余（含空输入）都按拒绝处理。
func TestConfirmed(t *testing.T) {
	for _, line := range []string{"y", "Y", "yes", " YES ", "yes\n"} {
		if !confirmed(line) {
			t.Errorf("confirmed(%q) 应为 true", line)
		}
	}
	for _, line := range []string{"", "\n", "n", "no", "yep", "1"} {
		if confirmed(line) {
			t.Errorf("confirmed(%q) 应为 false", line)
		}
	}
}

func TestConfigSubcommandRejectsBadArgs(t *testing.T) {
	isolateConfigDir(t)
	var out bytes.Buffer
	con := console.NewWith(&out, io.Discard, false, false)

	cases := []struct {
		desc string
		args []string
		want string
	}{
		{"未知操作", []string{"config", "bogus"}, "不支持的配置操作"},
		{"get 缺键", []string{"config", "get"}, "用法"},
		{"set 缺值", []string{"config", "set", "indent"}, "用法"},
		{"未知键", []string{"config", "set", "nope", "1"}, "未知配置项"},
		{"list 多参数", []string{"config", "list", "extra"}, "用法"},
		{"unset 多参数", []string{"config", "unset", "indent", "extra"}, "用法"},
		{"unset --all 多参数", []string{"config", "unset", "--all", "extra"}, "用法"},
		{"单项 unset 带 -f", []string{"config", "unset", "indent", "-f"}, "用法"},
		{"-f 放在 unset 前", []string{"config", "-f", "unset", "--all"}, "不支持的配置操作"},
		{"-y 放在 unset 前", []string{"config", "-y", "unset", "--all"}, "不支持的配置操作"},
		{"help 多参数", []string{"config", "help", "extra"}, "用法"},
		{"值越界", []string{"config", "set", "indent", "2"}, "indent=2"},
	}
	for _, c := range cases {
		t.Run(c.desc, func(t *testing.T) {
			handled, err := runSubcommand(append([]string{"gowork"}, c.args...), con)
			if !handled {
				t.Fatalf("%v 应当被当作子命令", c.args)
			}
			if err == nil {
				t.Fatal("想要错误，得到 nil")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误信息应包含 %q：%v", c.want, err)
			}
		})
	}
}

// TestConfigSubcommandHelp 钉住 help / -h / --help 都只打印用法并以 0 退出。
func TestConfigSubcommandHelp(t *testing.T) {
	isolateConfigDir(t)
	var out bytes.Buffer
	con := console.NewWith(&out, io.Discard, false, false)

	for _, action := range []string{"help", "-h", "--help"} {
		out.Reset()
		handled, err := runSubcommand([]string{"gowork", "config", action}, con)
		if !handled || err != nil {
			t.Fatalf("config %s = %v, %v；想要 handled 且无错误", action, handled, err)
		}
		if !strings.Contains(out.String(), "用法: gowork config") {
			t.Errorf("config %s 应输出用法，得到 %q", action, out.String())
		}
	}
}

// TestConfigSubcommandAcceptsDashValue 钉住 config 的取值不会被当成项目选择器：
// 负数虽然不合法，但应由取值校验拒绝，而不是报「子命令后不能指定项目」。
func TestConfigSubcommandAcceptsDashValue(t *testing.T) {
	isolateConfigDir(t)
	con := console.NewWith(io.Discard, io.Discard, false, false)

	_, err := runSubcommand([]string{"gowork", "config", "set", "indent", "-5"}, con)
	if err == nil {
		t.Fatal("想要取值校验错误，得到 nil")
	}
	if strings.Contains(err.Error(), "指定项目") {
		t.Errorf("不该按项目选择器报错：%v", err)
	}
	if !strings.Contains(err.Error(), "indent=-5") {
		t.Errorf("应是取值越界错误：%v", err)
	}
}

func mustConfigPath(t *testing.T) string {
	t.Helper()
	path, err := config.Path()
	if err != nil {
		t.Fatal(err)
	}
	return path
}
