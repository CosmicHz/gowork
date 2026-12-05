package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// ErrWrite 表示配置文件本身写不进去；键或值不合法时不会带这个标记。
// CLI 据此把写盘失败算作业务错误（退出码 1），其余按参数错误（退出码 2）。
var ErrWrite = errors.New("无法写入配置文件")

// kind 描述配置项的取值类型，决定 set 时怎么解析。
type kind int

const (
	kindString kind = iota
	kindInt
	kindFloat
	kindBool
	kindStrings
)

// keySpec 是一项可配置项的键名与类型
type keySpec struct {
	key  string
	kind kind
}

var keySpecs = []keySpec{
	{"workspace", kindString},
	{"indent", kindInt},
	{"no_color", kindBool},
	{"clear_screen", kindBool},
	{"quotes", kindStrings},
	{"disk.show", kindBool},
	{"disk.warn_gb", kindFloat},
	{"git.show", kindBool},
	{"holiday.show", kindBool},
	{"recent.show", kindBool},
	{"recent.limit", kindInt},
	{"recent.name_width", kindInt},
	{"rainbow.chance", kindFloat},
	{"rainbow.freq", kindFloat},
	{"rainbow.spread", kindFloat},
	{"rainbow.phase_step", kindFloat},
}

// Entry 是一项配置的当前有效值，Value 是它的 TOML 字面量写法。
type Entry struct {
	Key   string
	Value string
}

// Path 返回配置文件路径。
func Path() (string, error) {
	return configPath()
}

// Entries 按固定顺序返回所有配置项的有效值：配置文件里的值覆盖默认值。
func Entries() ([]Entry, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}
	return entriesAt(path)
}

// Get 返回一项配置的有效值（TOML 字面量）。
func Get(key string) (string, error) {
	spec, err := lookupKey(key)
	if err != nil {
		return "", err
	}
	path, err := configPath()
	if err != nil {
		return "", err
	}
	c, _, err := loadWithFile(path)
	if err != nil {
		return "", err
	}
	return formatValue(valueOf(c, spec.key)), nil
}

// Set 修改一项配置；raw 按该项的类型解析，写盘前会校验合并后的整份配置。
func Set(key, raw string) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	return setAt(path, key, raw)
}

// Unset 删除一项配置，让它恢复默认值；文件里没有该项时什么也不做。
func Unset(key string) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	return unsetAt(path, key)
}

// UnsetAll 删除整个配置文件，让所有项回到默认值；返回配置文件路径与是否真的删了文件。
// 不解析文件内容，所以配置文件损坏时也能用它恢复。
func UnsetAll() (string, bool, error) {
	path, err := configPath()
	if err != nil {
		return "", false, err
	}
	removed, err := unsetAllAt(path)
	return path, removed, err
}

func entriesAt(path string) ([]Entry, error) {
	c, _, err := loadWithFile(path)
	if err != nil {
		return nil, err
	}
	entries := make([]Entry, 0, len(keySpecs))
	for _, spec := range keySpecs {
		entries = append(entries, Entry{Key: spec.key, Value: formatValue(valueOf(c, spec.key))})
	}
	return entries, nil
}

func setAt(path, key, raw string) error {
	spec, err := lookupKey(key)
	if err != nil {
		return err
	}
	// 持久工作区固定在设置时的目录；临时 -w 不走这里。
	if spec.key == "workspace" && raw != "" && !filepath.IsAbs(raw) {
		raw, err = filepath.Abs(raw)
		if err != nil {
			return fmt.Errorf("无法解析工作区路径：%w", err)
		}
	}
	value, err := parseValue(spec, raw)
	if err != nil {
		return err
	}
	m, exists, err := readMap(path)
	if err != nil {
		return err
	}
	setPath(m, spec.key, value)
	if !exists {
		// 首次创建：写带注释的完整配置，用户先看到每项的含义。
		if err := writeTemplate(path, m); err != nil {
			return fmt.Errorf("%s：%w", spec.key, err)
		}
		return nil
	}
	if err := save(path, m); err != nil {
		return fmt.Errorf("%s：%w", spec.key, err)
	}
	return nil
}

func unsetAt(path, key string) error {
	spec, err := lookupKey(key)
	if err != nil {
		return err
	}
	m, exists, err := readMap(path)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	deletePath(m, spec.key)
	if err := save(path, m); err != nil {
		return fmt.Errorf("%s：%w", spec.key, err)
	}
	return nil
}

// unsetAllAt 删除配置文件；文件本来就不存在时返回 false，不算错误。
func unsetAllAt(path string) (bool, error) {
	if err := os.Remove(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("%w：%v", ErrWrite, err)
	}
	return true, nil
}

// writeTemplate 写出带注释的完整配置：首次创建时用。
// 之后的 set / unset 会按 map 整份重写，注释不再保留。
func writeTemplate(path string, m map[string]any) error {
	c, err := configFromMap(m)
	if err != nil {
		return err
	}
	raw := renderTemplate(c)
	if err := checkConfig(raw); err != nil {
		return err
	}
	return writeFile(path, raw)
}

// save 决定落盘顺序：先编码成最终要写的字节，再用同一份字节校验，最后写盘。
// 校验对象与实际写入内容完全一致，就不会出现「校验通过但写出的文件读不回来」。
func save(path string, m map[string]any) error {
	raw, err := encodeMap(m)
	if err != nil {
		return err
	}
	if err := checkConfig(raw); err != nil {
		return err
	}
	return writeFile(path, raw)
}

// lookupKey 找到配置项，顺便拒绝拼错的键，避免写进文件却永远不生效。
func lookupKey(key string) (keySpec, error) {
	for _, spec := range keySpecs {
		if spec.key == key {
			return spec, nil
		}
	}
	return keySpec{}, fmt.Errorf("未知配置项 %q，运行 gowork config list 查看可用项", key)
}

// valueOf 从有效配置里取出某项的值；只接受 keySpecs 里出现过的键。
func valueOf(c Config, key string) any {
	switch key {
	case "workspace":
		return c.Workspace
	case "indent":
		return int64(c.Indent)
	case "no_color":
		return c.NoColor
	case "clear_screen":
		return c.ClearScreen
	case "quotes":
		return c.Quotes
	case "disk.show":
		return c.ShowDisk
	case "disk.warn_gb":
		return c.DiskWarnGB
	case "git.show":
		return c.ShowGit
	case "holiday.show":
		return c.ShowHoliday
	case "recent.show":
		return c.ShowRecent
	case "recent.limit":
		return int64(c.RecentLimit)
	case "recent.name_width":
		return int64(c.RecentNameWidth)
	case "rainbow.chance":
		return c.RainbowChance
	case "rainbow.freq":
		return c.RainbowFreq
	case "rainbow.spread":
		return c.RainbowSpread
	case "rainbow.phase_step":
		return c.RainbowPhaseStep
	}
	return nil
}

// parseValue 把命令行里的字符串按配置项类型转成 TOML 能编码的值。
func parseValue(spec keySpec, raw string) (any, error) {
	switch spec.kind {
	case kindString:
		return raw, nil
	case kindInt:
		v, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("%s 需要整数：%q", spec.key, raw)
		}
		return int64(v), nil
	case kindFloat:
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("%s 需要数字：%q", spec.key, raw)
		}
		return v, nil
	case kindBool:
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("%s 需要 true 或 false：%q", spec.key, raw)
		}
		return v, nil
	case kindStrings:
		// 数组只能按 TOML 字面量给，例如 ["甲", "乙"]。
		var v struct {
			V []string `toml:"v"`
		}
		if _, err := toml.Decode("v = "+raw, &v); err != nil {
			return nil, fmt.Errorf("%s 需要 TOML 字符串数组，如 [\"甲\", \"乙\"]：%q", spec.key, raw)
		}
		return v.V, nil
	}
	return nil, fmt.Errorf("未知配置项 %q", spec.key)
}

// readMap 读取配置文件成通用 map，并报告文件是否存在。
// 保留未识别的键；与 load 不同，这里不做取值校验，否则非法值会让 set / unset 无法修正它。
func readMap(path string) (m map[string]any, exists bool, err error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]any{}, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("读取配置文件 %s：%w", path, err)
	}
	m = map[string]any{}
	if err := toml.Unmarshal(raw, &m); err != nil {
		return nil, false, fmt.Errorf("解析配置文件 %s：%w", path, err)
	}
	return m, true, nil
}

// setPath 写入一项；带表名的键缺表时先建表。
func setPath(m map[string]any, key string, value any) {
	table, field, nested := splitKey(key)
	if !nested {
		m[table] = value
		return
	}
	t, ok := m[table].(map[string]any)
	if !ok {
		t = map[string]any{}
		m[table] = t
	}
	t[field] = value
}

// deletePath 删除一项，并顺手清掉因此变空的表。
func deletePath(m map[string]any, key string) {
	table, field, nested := splitKey(key)
	if !nested {
		delete(m, table)
		return
	}
	t, ok := m[table].(map[string]any)
	if !ok {
		return
	}
	delete(t, field)
	if len(t) == 0 {
		delete(m, table)
	}
}

// splitKey 把 "disk.show" 拆成表名与字段名；顶层键的 nested 为 false。
func splitKey(key string) (table, field string, nested bool) {
	if i := strings.IndexByte(key, '.'); i >= 0 {
		return key[:i], key[i+1:], true
	}
	return key, "", false
}

// encodeMap 把修改后的内容编码成 TOML。
func encodeMap(m map[string]any) ([]byte, error) {
	var buf bytes.Buffer
	enc := toml.NewEncoder(&buf)
	enc.Indent = ""
	if err := enc.Encode(m); err != nil {
		return nil, fmt.Errorf("%w：%v", ErrWrite, err)
	}
	return buf.Bytes(), nil
}

// decodeConfig 解码一段 TOML 并合并到默认配置上；不做范围校验。
func decodeConfig(raw []byte) (Config, error) {
	var f fileConfig
	if err := toml.Unmarshal(raw, &f); err != nil {
		return Config{}, fmt.Errorf("配置值类型不对：%w", err)
	}
	c := DefaultConfig()
	f.apply(&c)
	return c, nil
}

// checkConfig 用 fileConfig 重新解码即将写入的字节，拦住类型错误与越界值。
func checkConfig(raw []byte) error {
	c, err := decodeConfig(raw)
	if err != nil {
		return err
	}
	return c.Validate()
}

// configFromMap 把 map 合并到默认配置上，供生成带注释的模板使用。
func configFromMap(m map[string]any) (Config, error) {
	raw, err := encodeMap(m)
	if err != nil {
		return Config{}, err
	}
	return decodeConfig(raw)
}

// writeFile 把已校验的字节写回配置文件。先写临时文件再改名，避免中断时留下半个文件；
// 内容为空（所有项都 unset 过）时直接删掉文件。
func writeFile(path string, raw []byte) error {
	if len(raw) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w：%v", ErrWrite, err)
		}
		return nil
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.toml")
	if err != nil {
		return fmt.Errorf("%w：%v", ErrWrite, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // 改名成功后这次删除会因为文件不存在而失败，忽略即可

	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("%w：%v", ErrWrite, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("%w：%v", ErrWrite, err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("%w：%v", ErrWrite, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("%w：%v", ErrWrite, err)
	}
	return nil
}

// formatValue 把值写成 TOML 字面量，供 list / get 输出。
func formatValue(v any) string {
	switch x := v.(type) {
	case string:
		return strconv.Quote(x)
	case bool:
		return strconv.FormatBool(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		return floatLiteral(x)
	case []string:
		items := make([]string, len(x))
		for i, s := range x {
			items[i] = strconv.Quote(s)
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	return fmt.Sprint(v)
}

// floatLiteral 保证输出带小数点或指数，读回来仍然是浮点数而不是整数。
func floatLiteral(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s
}
