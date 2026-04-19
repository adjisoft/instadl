package scrape

import "instadl/internal/instagram"

type DownloadableMedia struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	PreviewURL  string `json:"preview_url,omitempty"`
	DownloadURL string `json:"download_url,omitempty"`
	FilePath    string `json:"-"`
	FileName    string `json:"file_name,omitempty"`
	Width       int    `json:"width,omitempty"`
	Height      int    `json:"height,omitempty"`
	TakenAt     int64  `json:"taken_at,omitempty"`
	Shortcode   string `json:"shortcode,omitempty"`
	Caption     string `json:"caption,omitempty"`
	SourceURL   string `json:"-"`
}

type ScrapePost struct {
	ID        string              `json:"id"`
	Shortcode string              `json:"shortcode"`
	Caption   string              `json:"caption,omitempty"`
	TakenAt   int64               `json:"taken_at"`
	Media     []DownloadableMedia `json:"media"`
}

type ScrapeResult struct {
	Profile   instagram.Profile   `json:"profile"`
	Posts     []ScrapePost        `json:"posts"`
	Stories   []DownloadableMedia `json:"stories"`
	Warnings  []string            `json:"warnings,omitempty"`
	OutputDir string              `json:"-"`
}

type Progress struct {
	Phase           string `json:"phase"`
	PostsFound      int    `json:"posts_found"`
	StoriesFound    int    `json:"stories_found"`
	MediaDownloaded int    `json:"media_downloaded"`
}
