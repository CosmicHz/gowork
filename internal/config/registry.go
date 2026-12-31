package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"gowork/internal/fileutil"
)

const registryFileName = "registry.toml"

// Registry 保存显式登记的工作区与独立项目。键是登记名，值必须是绝对路径。
// 两个表相互独立，因此同一个名称可以同时登记为工作区和项目。
type Registry struct {
	Workspaces map[string]string
	Projects   map[string]string
}

// RegistryPath 返回登记文件路径。
func RegistryPath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, registryFileName), nil
}

// LoadRegistry 读取登记文件。文件不存在时返回两个空表；损坏文件会带上完整路径报错。
func LoadRegistry() (Registry, error) {
	path, err := RegistryPath()
	if err != nil {
		return Registry{}, err
	}
	m, exists, err := readMap(path)
	if err != nil {
		return Registry{}, fmt.Errorf("读取登记文件 %s：%w", path, err)
	}
	r := emptyRegistry()
	if !exists {
		return r, nil
	}
	for _, table := range []struct {
		name string
		dst  *map[string]string
	}{
		{"workspaces", &r.Workspaces},
		{"projects", &r.Projects},
	} {
		if raw, ok := m[table.name]; ok {
			values, err := registryTable(raw)
			if err != nil {
				return Registry{}, fmt.Errorf("解析登记文件 %s 的 [%s]：%w", path, table.name, err)
			}
			*table.dst = values
		}
	}
	if err := validateRegistryMap(r); err != nil {
		return Registry{}, fmt.Errorf("解析登记文件 %s：%w", path, err)
	}
	return r, nil
}

func emptyRegistry() Registry {
	return Registry{Workspaces: map[string]string{}, Projects: map[string]string{}}
}

// SaveRegistry 原子保存登记表。它只改动两个已知表，未知顶层键以及另一类登记会保留。
// 传入的路径会被规范为绝对、清洁路径；空表会删除对应 TOML 表。
func SaveRegistry(r Registry) error {
	path, err := RegistryPath()
	if err != nil {
		return err
	}
	m, _, err := readMap(path)
	if err != nil {
		return fmt.Errorf("读取登记文件 %s：%w", path, err)
	}
	if err := validateRegistryTables(m); err != nil {
		return fmt.Errorf("解析登记文件 %s：%w", path, err)
	}
	if err := validateRegistryMap(r); err != nil {
		return err
	}
	setRegistryTable(m, "workspaces", r.Workspaces)
	setRegistryTable(m, "projects", r.Projects)
	raw, err := encodeMap(m)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w：%v", ErrWrite, err)
		}
		return nil
	}
	if err := fileutil.WriteFileAtomic(path, raw, 0o644); err != nil {
		return fmt.Errorf("%w：%v", ErrWrite, err)
	}
	return nil
}

func validateRegistryTables(m map[string]any) error {
	var r Registry
	r.Workspaces = map[string]string{}
	r.Projects = map[string]string{}
	for _, table := range []struct {
		name string
		dst  *map[string]string
	}{
		{"workspaces", &r.Workspaces},
		{"projects", &r.Projects},
	} {
		if raw, ok := m[table.name]; ok {
			values, err := registryTable(raw)
			if err != nil {
				return fmt.Errorf("[%s]：%w", table.name, err)
			}
			*table.dst = values
		}
	}
	return validateRegistryMap(r)
}

func validateRegistryMap(r Registry) error {
	for _, table := range []struct {
		label     string
		values    map[string]string
		workspace bool
	}{
		{"附加工作区", r.Workspaces, true},
		{"独立项目", r.Projects, false},
	} {
		seen := make(map[string]string, len(table.values))
		for name, path := range table.values {
			if err := ValidateRegistryName(name, table.workspace); err != nil {
				return fmt.Errorf("%s登记名 %q：%w", table.label, name, err)
			}
			if !filepath.IsAbs(path) {
				return fmt.Errorf("%s %q 的路径不是绝对路径：%s", table.label, name, path)
			}
			key := strings.ToLower(name)
			if old, ok := seen[key]; ok && old != name {
				return fmt.Errorf("%s登记名大小写重复：%q 与 %q", table.label, old, name)
			}
			seen[key] = name
		}
	}
	return nil
}

func setRegistryTable(m map[string]any, name string, values map[string]string) {
	if len(values) == 0 {
		delete(m, name)
		return
	}
	t := make(map[string]any, len(values))
	for k, v := range values {
		t[k] = v
	}
	m[name] = t
}

func registryTable(raw any) (map[string]string, error) {
	out := map[string]string{}
	switch table := raw.(type) {
	case map[string]any:
		for key, value := range table {
			text, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("%q 的值必须是字符串", key)
			}
			out[key] = text
		}
	case map[string]string:
		for key, value := range table {
			out[key] = value
		}
	default:
		return nil, fmt.Errorf("必须是名称到路径的表")
	}
	return out, nil
}

// ValidateRegistryName 检查可作为命令行登记名的名称。workspaceOnly 为 true 时，
// main 与 standalone 分别保留给主工作区和独立项目。
func ValidateRegistryName(name string, workspaceOnly bool) error {
	if name == "" || strings.TrimSpace(name) != name || name == "." || name == ".." {
		return errors.New("名称不能为空、不能首尾有空格，也不能是 . 或 ..")
	}
	if workspaceOnly {
		lower := strings.ToLower(name)
		if lower == "main" || lower == "standalone" {
			return fmt.Errorf("名称 %q 为保留名称", name)
		}
	}
	if strings.HasPrefix(name, "-") {
		return errors.New("名称不能以 - 开头")
	}
	for _, r := range name {
		if unicode.IsControl(r) || unicode.IsSpace(r) && r != ' ' {
			return errors.New("名称不能包含控制字符或换行等空白字符")
		}
		if strings.ContainsRune(`/\\:*?"<>|`, r) {
			return errors.New("名称不能包含路径分隔符或特殊字符")
		}
	}
	return nil
}

// AddRegistry 批量加入一类登记。所有冲突在写盘前检查，失败时不改变文件。
func AddRegistry(scope string, entries map[string]string) error {
	r, err := LoadRegistry()
	if err != nil {
		return err
	}
	var dst map[string]string
	onlyWorkspace := false
	switch scope {
	case "workspace", "workspaces":
		dst, onlyWorkspace = r.Workspaces, true
	case "project", "projects":
		dst = r.Projects
	default:
		return fmt.Errorf("未知登记类型 %q", scope)
	}
	seen := make(map[string]string, len(dst)+len(entries))
	for name := range dst {
		seen[strings.ToLower(name)] = name
	}
	for name, path := range entries {
		if err := ValidateRegistryName(name, onlyWorkspace); err != nil {
			return err
		}
		if !filepath.IsAbs(path) {
			return fmt.Errorf("%q 的路径不是绝对路径：%s", name, path)
		}
		key := strings.ToLower(name)
		if old, ok := seen[key]; ok {
			return fmt.Errorf("登记名已存在：%s", old)
		}
		seen[key] = name
		dst[name] = filepath.Clean(path)
	}
	return SaveRegistry(r)
}

// RemoveRegistry 按精确名称批量移除一类登记。all 为 true 时清空该类；空集不写盘。
func RemoveRegistry(scope string, names []string, all bool) (int, error) {
	r, err := LoadRegistry()
	if err != nil {
		return 0, err
	}
	var dst map[string]string
	switch scope {
	case "workspace", "workspaces":
		dst = r.Workspaces
	case "project", "projects":
		dst = r.Projects
	default:
		return 0, fmt.Errorf("未知登记类型 %q", scope)
	}
	if all {
		if len(names) > 0 {
			return 0, errors.New("remove --all 不能同时指定登记名")
		}
		count := len(dst)
		if count == 0 {
			return 0, nil
		}
		if scope == "workspace" || scope == "workspaces" {
			r.Workspaces = map[string]string{}
		} else {
			r.Projects = map[string]string{}
		}
		return count, SaveRegistry(r)
	}
	if len(names) == 0 {
		return 0, errors.New("至少需要一个登记名")
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			return 0, fmt.Errorf("重复的登记名：%s", name)
		}
		seen[name] = true
		if _, ok := dst[name]; !ok {
			return 0, fmt.Errorf("未登记：%s", name)
		}
	}
	for _, name := range names {
		delete(dst, name)
	}
	return len(names), SaveRegistry(r)
}

// RegistryNames 返回稳定排序的登记名，供管理命令使用。
func RegistryNames(values map[string]string) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		li, lj := strings.ToLower(names[i]), strings.ToLower(names[j])
		if li == lj {
			return names[i] < names[j]
		}
		return li < lj
	})
	return names
}
