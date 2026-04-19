package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPostsCommandJSON(t *testing.T) {
	var baseURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/feed/user/demo/username/"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[{"id":"1","pk":"1","code":"ABC","media_type":1,"taken_at":123,"caption":{"text":"hello"},"user":{"username":"demo"},"image_versions2":{"candidates":[{"url":"` + baseURL + `/media/post.jpg","width":1080,"height":1080}]}}],"more_available":false}`))
		case strings.HasPrefix(r.URL.Path, "/media/"):
			_, _ = w.Write([]byte("file"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	baseURL = server.URL

	outDir := t.TempDir()
	cookiePath := writeCookieFile(t)

	cmd := NewRootCommand()
	buf := &bytes.Buffer{}
	cmd.SetOut(buf)
	cmd.SetErr(buf)
	cmd.SetArgs([]string{"--cookies", cookiePath, "--out", outDir, "--json", "--base-url", server.URL, "posts", "demo"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, buf.String())
	}
	if payload["kind"] != "posts" {
		t.Fatalf("unexpected JSON payload: %v", payload)
	}
	if _, err := os.Stat(filepath.Join(outDir, "demo", "posts", "ABC_123_00.jpg")); err != nil {
		t.Fatalf("expected downloaded file: %v", err)
	}
}

func TestAllCommandJSON(t *testing.T) {
	var baseURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/v1/users/web_profile_info/"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"user":{"id":"1","username":"demo","full_name":"Demo User","biography":"bio","edge_followed_by":{"count":10},"edge_follow":{"count":5},"edge_owner_to_timeline_media":{"count":1},"profile_pic_url":"` + baseURL + `/media/avatar.jpg"}}}`))
		case strings.HasPrefix(r.URL.Path, "/api/v1/feed/user/demo/username/"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":[{"id":"1","pk":"1","code":"ABC","media_type":1,"taken_at":123,"caption":{"text":"hello"},"user":{"username":"demo"},"image_versions2":{"candidates":[{"url":"` + baseURL + `/media/post.jpg","width":1080,"height":1080}]}}],"more_available":false}`))
		case strings.HasPrefix(r.URL.Path, "/api/v1/feed/user/1/story/"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"reel":{"items":[{"id":"story-1","pk":"storypk","code":"STORY","taken_at":456,"media_type":1,"image_versions2":{"candidates":[{"url":"` + baseURL + `/media/story.jpg","width":720,"height":1280}]}}]}}`))
		case strings.HasPrefix(r.URL.Path, "/media/"):
			_, _ = w.Write([]byte("file"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	baseURL = server.URL

	outDir := t.TempDir()
	cookiePath := writeCookieFile(t)

	cmd := NewRootCommand()
	buf := &bytes.Buffer{}
	cmd.SetOut(buf)
	cmd.SetErr(buf)
	cmd.SetArgs([]string{"--cookies", cookiePath, "--out", outDir, "--json", "--base-url", server.URL, "all", "demo"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, buf.String())
	}
	if len(payload["posts"].([]any)) != 1 {
		t.Fatalf("unexpected posts payload: %v", payload["posts"])
	}
	if len(payload["stories"].([]any)) != 1 {
		t.Fatalf("unexpected stories payload: %v", payload["stories"])
	}
	if _, err := os.Stat(filepath.Join(outDir, "demo", "profile.json")); err != nil {
		t.Fatalf("expected profile metadata: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "demo", "posts", "ABC_123_00.jpg")); err != nil {
		t.Fatalf("expected downloaded post file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "demo", "stories", "storypk_456.jpg")); err != nil {
		t.Fatalf("expected downloaded story file: %v", err)
	}
}

func writeCookieFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cookies.txt")
	content := strings.Join([]string{
		".instagram.com\tTRUE\t/\tTRUE\t2000000000\tds_user_id\t1",
		".instagram.com\tTRUE\t/\tTRUE\t2000000000\tcsrftoken\ttoken",
		"#HttpOnly_.instagram.com\tTRUE\t/\tTRUE\t2000000000\tsessionid\tsession",
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write cookie file: %v", err)
	}
	return path
}
