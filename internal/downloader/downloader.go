package downloader

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"instadl/internal/instagram"
)

type Downloader struct {
	client  *http.Client
	outRoot string
}

func New(client *http.Client, outRoot string) *Downloader {
	return &Downloader{
		client:  client,
		outRoot: outRoot,
	}
}

func (d *Downloader) SaveProfile(ctx context.Context, profile instagram.Profile) (string, error) {
	_ = ctx
	baseDir := filepath.Join(d.outRoot, profile.Username)
	return d.SaveProfileTo(baseDir, profile)
}

func (d *Downloader) SaveProfileTo(baseDir string, profile instagram.Profile) (string, error) {
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return "", fmt.Errorf("create profile output dir: %w", err)
	}
	path := filepath.Join(baseDir, "profile.json")
	if err := writeJSON(path, profile); err != nil {
		return "", err
	}
	return path, nil
}

func (d *Downloader) SavePosts(ctx context.Context, username string, posts []instagram.Post) (instagram.RunResult, error) {
	postsDir := filepath.Join(d.outRoot, username, "posts")
	return d.SavePostsTo(ctx, postsDir, username, posts)
}

func (d *Downloader) SavePostsTo(ctx context.Context, postsDir, username string, posts []instagram.Post) (instagram.RunResult, error) {
	if err := os.MkdirAll(postsDir, 0o755); err != nil {
		return instagram.RunResult{}, fmt.Errorf("create posts output dir: %w", err)
	}

	result := instagram.RunResult{
		Target:    username,
		Kind:      "posts",
		Found:     len(posts),
		OutputDir: filepath.Dir(postsDir),
	}

	for _, post := range posts {
		saved := instagram.SavedItem{
			ID:        post.ID,
			Shortcode: post.Shortcode,
		}
		for _, media := range post.Media {
			filename := mediaFilename(post.Shortcode, post.TakenAt, media.Index, media.Type, media.URL)
			fullPath := filepath.Join(postsDir, filename)
			if err := d.downloadFile(ctx, media.URL, fullPath); err != nil {
				return result, err
			}
			saved.Paths = append(saved.Paths, fullPath)
			result.Downloaded++
		}
		metadataPath := filepath.Join(postsDir, fmt.Sprintf("%s.json", post.Shortcode))
		if err := writeJSON(metadataPath, post); err != nil {
			return result, err
		}
		saved.MetadataPath = metadataPath
		result.Items = append(result.Items, saved)
	}
	return result, nil
}

func (d *Downloader) SaveStories(ctx context.Context, username string, stories []instagram.StoryItem) (instagram.RunResult, error) {
	storiesDir := filepath.Join(d.outRoot, username, "stories")
	return d.SaveStoriesTo(ctx, storiesDir, username, stories)
}

func (d *Downloader) SaveStoriesTo(ctx context.Context, storiesDir, username string, stories []instagram.StoryItem) (instagram.RunResult, error) {
	if err := os.MkdirAll(storiesDir, 0o755); err != nil {
		return instagram.RunResult{}, fmt.Errorf("create stories output dir: %w", err)
	}

	result := instagram.RunResult{
		Target:    username,
		Kind:      "story",
		Found:     len(stories),
		OutputDir: filepath.Dir(storiesDir),
	}

	for _, story := range stories {
		saved := instagram.SavedItem{
			ID:        story.ID,
			Shortcode: story.Code,
			MediaType: story.MediaType,
		}
		filename := storyFilename(story.PK, story.TakenAt, story.MediaType, story.URL)
		fullPath := filepath.Join(storiesDir, filename)
		if err := d.downloadFile(ctx, story.URL, fullPath); err != nil {
			return result, err
		}
		saved.Paths = append(saved.Paths, fullPath)
		result.Downloaded++

		metadataPath := filepath.Join(storiesDir, fmt.Sprintf("%s.json", story.PK))
		if err := writeJSON(metadataPath, story); err != nil {
			return result, err
		}
		saved.MetadataPath = metadataPath
		result.Items = append(result.Items, saved)
	}

	return result, nil
}

func (d *Downloader) downloadFile(ctx context.Context, sourceURL, destination string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return fmt.Errorf("create download request: %w", err)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("download %s: %w", sourceURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("download %s returned %d", sourceURL, resp.StatusCode)
	}

	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return fmt.Errorf("create download dir: %w", err)
	}
	file, err := os.Create(destination)
	if err != nil {
		return fmt.Errorf("create file %s: %w", destination, err)
	}
	defer file.Close()
	if _, err := io.Copy(file, resp.Body); err != nil {
		return fmt.Errorf("write file %s: %w", destination, err)
	}
	return nil
}

func mediaFilename(shortcode string, takenAt int64, index int, mediaType, sourceURL string) string {
	return fmt.Sprintf("%s_%d_%02d%s", shortcode, takenAt, index, extensionFor(mediaType, sourceURL))
}

func storyFilename(pk string, takenAt int64, mediaType, sourceURL string) string {
	return fmt.Sprintf("%s_%d%s", pk, takenAt, extensionFor(mediaType, sourceURL))
}

func extensionFor(mediaType, sourceURL string) string {
	parsed, err := url.Parse(sourceURL)
	if err == nil {
		ext := filepath.Ext(parsed.Path)
		if ext != "" {
			return ext
		}
		if mediaType == "video" && strings.Contains(parsed.RawQuery, "mp4") {
			return ".mp4"
		}
	}
	if mediaType == "video" {
		return ".mp4"
	}
	extensions, err := mime.ExtensionsByType("image/jpeg")
	if err == nil && len(extensions) > 0 {
		return extensions[0]
	}
	return ".jpg"
}

func writeJSON(path string, value any) error {
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal JSON %s: %w", path, err)
	}
	payload = append(payload, '\n')
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		return fmt.Errorf("write JSON %s: %w", path, err)
	}
	return nil
}
