package scrape

import (
	"context"
	"fmt"
	"path/filepath"

	"instadl/internal/downloader"
	"instadl/internal/instagram"
)

type Service struct {
	client     *instagram.Client
	downloader *downloader.Downloader
	outputRoot string
}

func NewService(client *instagram.Client, dl *downloader.Downloader, outputRoot string) *Service {
	return &Service{
		client:     client,
		downloader: dl,
		outputRoot: outputRoot,
	}
}

func (s *Service) FetchAllUserMedia(ctx context.Context, jobID, username string, report func(Progress)) (ScrapeResult, error) {
	return s.fetchAllUserMediaTo(ctx, filepath.Join(s.outputRoot, "jobs", jobID), username, report)
}

func (s *Service) FetchAllUserMediaCLI(ctx context.Context, username string, report func(Progress)) (ScrapeResult, error) {
	return s.fetchAllUserMediaTo(ctx, filepath.Join(s.outputRoot, username), username, report)
}

func (s *Service) fetchAllUserMediaTo(ctx context.Context, outputDir, username string, report func(Progress)) (ScrapeResult, error) {
	if report == nil {
		report = func(Progress) {}
	}

	report(Progress{Phase: "profile"})
	profile, err := s.client.GetProfile(ctx, username)
	if err != nil {
		return ScrapeResult{}, err
	}

	if _, err := s.downloader.SaveProfileTo(outputDir, profile); err != nil {
		return ScrapeResult{}, err
	}

	result := ScrapeResult{
		Profile:   profile,
		OutputDir: outputDir,
	}

	report(Progress{Phase: "posts"})
	posts, err := s.client.ListPosts(ctx, username, 0)
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("posts: %v", err))
	} else {
		postRun, saveErr := s.downloader.SavePostsTo(ctx, filepath.Join(outputDir, "posts"), username, posts)
		if saveErr != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("posts-save: %v", saveErr))
		} else {
			result.Posts = mapSavedPosts(posts, postRun)
			report(Progress{
				Phase:           "posts",
				PostsFound:      len(posts),
				MediaDownloaded: postRun.Downloaded,
			})
		}
	}

	report(Progress{
		Phase:           "stories",
		PostsFound:      len(result.Posts),
		MediaDownloaded: countPostMedia(result.Posts),
	})
	stories, err := s.client.GetStories(ctx, username)
	if err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("stories: %v", err))
	} else {
		storyRun, saveErr := s.downloader.SaveStoriesTo(ctx, filepath.Join(outputDir, "stories"), username, stories)
		if saveErr != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("stories-save: %v", saveErr))
		} else {
			result.Stories = mapSavedStories(stories, storyRun)
			report(Progress{
				Phase:           "stories",
				PostsFound:      len(result.Posts),
				StoriesFound:    len(result.Stories),
				MediaDownloaded: countPostMedia(result.Posts) + len(result.Stories),
			})
		}
	}

	report(Progress{
		Phase:           "done",
		PostsFound:      len(result.Posts),
		StoriesFound:    len(result.Stories),
		MediaDownloaded: countPostMedia(result.Posts) + len(result.Stories),
	})
	return result, nil
}

func mapSavedPosts(posts []instagram.Post, run instagram.RunResult) []ScrapePost {
	pathsByShortcode := map[string][]string{}
	for _, item := range run.Items {
		if item.Shortcode != "" {
			pathsByShortcode[item.Shortcode] = item.Paths
		}
	}

	result := make([]ScrapePost, 0, len(posts))
	for _, post := range posts {
		mapped := ScrapePost{
			ID:        post.ID,
			Shortcode: post.Shortcode,
			Caption:   post.Caption,
			TakenAt:   post.TakenAt,
		}
		savedPaths := pathsByShortcode[post.Shortcode]
		for index, media := range post.Media {
			var filePath string
			if index < len(savedPaths) {
				filePath = savedPaths[index]
			}
			mapped.Media = append(mapped.Media, DownloadableMedia{
				ID:         fmt.Sprintf("post-%s-%02d", post.Shortcode, media.Index),
				Type:       media.Type,
				PreviewURL: firstNonEmpty(media.PreviewURL, media.URL),
				FilePath:   filePath,
				FileName:   filepath.Base(filePath),
				Width:      media.Width,
				Height:     media.Height,
				TakenAt:    post.TakenAt,
				Shortcode:  post.Shortcode,
				Caption:    post.Caption,
				SourceURL:  media.URL,
			})
		}
		result = append(result, mapped)
	}
	return result
}

func mapSavedStories(stories []instagram.StoryItem, run instagram.RunResult) []DownloadableMedia {
	pathsByID := map[string]string{}
	for _, item := range run.Items {
		if len(item.Paths) > 0 {
			pathsByID[item.ID] = item.Paths[0]
		}
	}

	result := make([]DownloadableMedia, 0, len(stories))
	for _, story := range stories {
		filePath := pathsByID[story.ID]
		result = append(result, DownloadableMedia{
			ID:         firstNonEmpty(story.ID, story.PK),
			Type:       story.MediaType,
			PreviewURL: firstNonEmpty(story.PreviewURL, story.URL),
			FilePath:   filePath,
			FileName:   filepath.Base(filePath),
			Width:      story.Width,
			Height:     story.Height,
			TakenAt:    story.TakenAt,
			Shortcode:  story.Code,
			SourceURL:  story.URL,
		})
	}
	return result
}

func countPostMedia(posts []ScrapePost) int {
	total := 0
	for _, post := range posts {
		total += len(post.Media)
	}
	return total
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
