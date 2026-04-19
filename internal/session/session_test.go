package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadJar(t *testing.T) {
	t.Run("valid cookies", func(t *testing.T) {
		path := writeTempCookies(t, ".instagram.com\tTRUE\t/\tTRUE\t2000000000\tds_user_id\t1\n.instagram.com\tTRUE\t/\tTRUE\t2000000000\tcsrftoken\ttoken\n#HttpOnly_.instagram.com\tTRUE\t/\tTRUE\t2000000000\tsessionid\tsession\n")
		jar, info, err := LoadJar(path)
		if err != nil {
			t.Fatalf("LoadJar() error = %v", err)
		}
		if jar == nil {
			t.Fatal("expected cookie jar")
		}
		if info.Loaded != 3 {
			t.Fatalf("expected 3 cookies, got %d", info.Loaded)
		}
	})

	t.Run("empty cookies", func(t *testing.T) {
		path := writeTempCookies(t, "")
		if _, _, err := LoadJar(path); err == nil {
			t.Fatal("expected error for empty cookie file")
		}
	})

	t.Run("missing required cookies", func(t *testing.T) {
		path := writeTempCookies(t, ".instagram.com\tTRUE\t/\tTRUE\t2000000000\tcsrftoken\ttoken\n")
		if _, info, err := LoadJar(path); err == nil {
			t.Fatal("expected validation error")
		} else if len(info.MissingNames) != 2 {
			t.Fatalf("expected 2 missing cookies, got %v", info.MissingNames)
		}
	})
}

func writeTempCookies(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "cookies.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write cookies: %v", err)
	}
	return path
}
