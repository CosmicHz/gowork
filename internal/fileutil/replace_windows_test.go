package fileutil

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 读者不带 FILE_SHARE_DELETE 打开旧文件时，替换会被挡住。
func TestReplaceFileWhileReaderIsOpen(t *testing.T) {
	for _, release := range []bool{true, false} {
		name := "persistent reader"
		if release {
			name = "short-lived reader"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			old, next := filepath.Join(dir, "cache"), filepath.Join(dir, "next")
			for path, text := range map[string]string{old: "old", next: "new"} {
				if err := os.WriteFile(path, []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
			}
			r, err := os.Open(old)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			if os.Rename(next, old) == nil {
				t.Fatal("fixture did not prevent replacement")
			}
			if release {
				timer := time.AfterFunc(25*time.Millisecond, func() { _ = r.Close() })
				defer timer.Stop()
			}
			err = replaceFile(next, old)
			want := "old"
			if release {
				want = "new"
			}
			if (err == nil) != release {
				t.Fatalf("replaceFile: %v", err)
			}
			got, err := os.ReadFile(old)
			if err != nil || string(got) != want {
				t.Fatalf("cache = %q, %v; want %q", got, err, want)
			}
		})
	}
}
