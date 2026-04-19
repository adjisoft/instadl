package downloader

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"instadl/internal/instagram"
)

func TestSavePostsAndStories(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("data"))
	}))
	defer server.Close()

	root := t.TempDir()
	d := New(server.Client(), root)

	postResult, err := d.SavePosts(context.Background(), "demo", []instagram.Post{{
		ID:        "1",
		Shortcode: "AAA",
		TakenAt:   123,
		Media: []instagram.PostMedia{
			{Index: 0, Type: "image", URL: server.URL + "/one.jpg"},
		},
	}})
	if err != nil {
		t.Fatalf("SavePosts() error = %v", err)
	}
	if postResult.Downloaded != 1 {
		t.Fatalf("expected 1 downloaded post file, got %d", postResult.Downloaded)
	}
	if _, err := os.Stat(filepath.Join(root, "demo", "posts", "AAA_123_00.jpg")); err != nil {
		t.Fatalf("expected media file: %v", err)
	}

	storyResult, err := d.SaveStories(context.Background(), "demo", []instagram.StoryItem{{
		ID:        "story-1",
		PK:        "story-1",
		TakenAt:   456,
		MediaType: "video",
		URL:       server.URL + "/story.mp4",
	}})
	if err != nil {
		t.Fatalf("SaveStories() error = %v", err)
	}
	if storyResult.Downloaded != 1 {
		t.Fatalf("expected 1 downloaded story file, got %d", storyResult.Downloaded)
	}
	if _, err := os.Stat(filepath.Join(root, "demo", "stories", "story-1_456.mp4")); err != nil {
		t.Fatalf("expected story file: %v", err)
	}
}
