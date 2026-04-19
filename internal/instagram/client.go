package instagram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/gocolly/colly/v2"
)

const (
	DefaultBaseURL = "https://www.instagram.com"
	DefaultAppID   = "936619743392459"
)

type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
	appID      string
	verbose    bool
}

func NewClient(httpClient *http.Client, baseURL, appID string, verbose bool) (*Client, error) {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if appID == "" {
		appID = DefaultAppID
	}
	parsedURL, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("parse base URL: %w", err)
	}
	return &Client{
		baseURL:    parsedURL,
		httpClient: httpClient,
		appID:      appID,
		verbose:    verbose,
	}, nil
}

func (c *Client) GetProfile(ctx context.Context, username string) (Profile, error) {
	var payload webProfileResponse
	endpoint := c.cloneURL("/api/v1/users/web_profile_info/")
	query := endpoint.Query()
	query.Set("username", username)
	endpoint.RawQuery = query.Encode()

	if err := c.getJSON(ctx, endpoint.String(), "/"+username+"/", &payload); err == nil {
		return mapProfile(payload.Data.User), nil
	}

	pageProfile, err := c.fetchProfilePage(ctx, username)
	if err != nil {
		return Profile{}, err
	}
	if pageProfile.Username == "" {
		return Profile{}, errors.New("instagram profile response missing user data")
	}
	return pageProfile, nil
}

func (c *Client) ListPosts(ctx context.Context, username string, limit int) ([]Post, error) {
	var posts []Post
	seen := map[string]bool{}
	var maxID string

	for {
		endpoint := c.cloneURL(fmt.Sprintf("/api/v1/feed/user/%s/username/", username))
		query := endpoint.Query()
		if maxID != "" {
			query.Set("max_id", maxID)
		}
		endpoint.RawQuery = query.Encode()

		var payload userFeedResponse
		if err := c.getJSON(ctx, endpoint.String(), "/"+username+"/", &payload); err != nil {
			return nil, err
		}

		for _, item := range payload.Items {
			post := mapPost(item)
			if post.ID == "" || seen[post.ID] {
				continue
			}
			seen[post.ID] = true
			posts = append(posts, post)
			if limit > 0 && len(posts) >= limit {
				return posts[:limit], nil
			}
		}

		if !payload.MoreAvailable || payload.NextMaxID == "" {
			break
		}
		maxID = payload.NextMaxID
	}

	return posts, nil
}

func (c *Client) GetStories(ctx context.Context, username string) ([]StoryItem, error) {
	profile, err := c.GetProfile(ctx, username)
	if err != nil {
		return nil, err
	}
	if profile.ID == "" {
		return nil, errors.New("profile ID is missing; cannot fetch stories")
	}

	endpoint := c.cloneURL(fmt.Sprintf("/api/v1/feed/user/%s/story/", profile.ID))
	var payload storyResponse
	if err := c.getJSON(ctx, endpoint.String(), "/"+username+"/", &payload); err != nil {
		return nil, err
	}
	if payload.Reel == nil {
		return []StoryItem{}, nil
	}

	items := make([]StoryItem, 0, len(payload.Reel.Items))
	for _, item := range payload.Reel.Items {
		mapped := mapStoryItem(username, item)
		if mapped.ID != "" && mapped.URL != "" {
			items = append(items, mapped)
		}
	}
	return items, nil
}

func (c *Client) getJSON(ctx context.Context, targetURL, referer string, out any) error {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}
		c.applyHeaders(req, referer)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("request %s: %w", targetURL, err)
			if attempt < 2 {
				time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
				continue
			}
			return lastErr
		}

		body, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return fmt.Errorf("read response body: %w", readErr)
		}

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
			return fmt.Errorf("instagram returned %d for %s", resp.StatusCode, targetURL)
		}
		if resp.StatusCode >= 400 {
			lastErr = fmt.Errorf("instagram returned %d for %s: %s", resp.StatusCode, targetURL, strings.TrimSpace(string(body)))
			if attempt < 2 {
				time.Sleep(time.Duration(attempt+1) * 300 * time.Millisecond)
				continue
			}
			return lastErr
		}
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decode JSON response: %w", err)
		}
		return nil
	}
	return lastErr
}

func (c *Client) fetchProfilePage(ctx context.Context, username string) (Profile, error) {
	collector := colly.NewCollector(
		colly.UserAgent("Mozilla/5.0"),
		colly.AllowedDomains(c.baseURL.Host),
	)
	collector.SetClient(c.httpClient)

	var profile Profile
	var scrapeErr error

	collector.OnRequest(func(r *colly.Request) {
		r.Headers.Set("Accept", "text/html,application/xhtml+xml")
		r.Headers.Set("Accept-Language", "en-US,en;q=0.9")
	})
	collector.OnHTML(`meta[property="og:title"]`, func(e *colly.HTMLElement) {
		content := strings.TrimSpace(e.Attr("content"))
		if content != "" && profile.Username == "" {
			parts := strings.Split(content, "(@")
			if len(parts) == 2 {
				profile.FullName = strings.TrimSpace(parts[0])
				profile.Username = strings.TrimSuffix(parts[1], ")")
			}
		}
	})
	collector.OnHTML(`meta[property="og:description"]`, func(e *colly.HTMLElement) {
		parseHTMLProfileMeta(&profile, e.Attr("content"))
	})
	collector.OnResponse(func(r *colly.Response) {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(r.Body)))
		if err != nil {
			return
		}
		if profile.ProfilePicURL == "" {
			if pic, ok := doc.Find(`meta[property="og:image"]`).Attr("content"); ok {
				profile.ProfilePicURL = pic
			}
		}
	})
	collector.OnError(func(_ *colly.Response, err error) {
		scrapeErr = err
	})

	target := c.cloneURL("/" + username + "/").String()
	reqCtx := colly.NewContext()
	if deadline, ok := ctx.Deadline(); ok {
		reqCtx.Put("deadline", deadline.Format(time.RFC3339Nano))
	}
	if err := collector.Request(http.MethodGet, target, nil, reqCtx, nil); err != nil {
		return Profile{}, fmt.Errorf("fetch profile page: %w", err)
	}
	if scrapeErr != nil {
		return Profile{}, fmt.Errorf("scrape profile page: %w", scrapeErr)
	}
	return profile, nil
}

func (c *Client) applyHeaders(req *http.Request, referer string) {
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/135.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("X-IG-App-ID", c.appID)
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	if referer != "" {
		req.Header.Set("Referer", c.cloneURL(referer).String())
	}
}

func (c *Client) cloneURL(p string) *url.URL {
	cloned := *c.baseURL
	cloned.Path = p
	cloned.RawQuery = ""
	return &cloned
}

func parseHTMLProfileMeta(profile *Profile, content string) {
	if content == "" {
		return
	}
	parts := strings.Split(content, " - ")
	if len(parts) < 2 {
		return
	}
	counts := strings.Split(parts[0], ", ")
	if len(counts) >= 3 {
		profile.PostsCount = parseCompactNumber(counts[0])
		profile.FollowersCount = parseCompactNumber(counts[1])
		profile.FollowingCount = parseCompactNumber(counts[2])
	}
	profile.Biography = strings.TrimSpace(parts[len(parts)-1])
}

func parseCompactNumber(input string) int {
	input = strings.ToLower(strings.TrimSpace(input))
	input = strings.ReplaceAll(input, " posts", "")
	input = strings.ReplaceAll(input, " followers", "")
	input = strings.ReplaceAll(input, " following", "")
	input = strings.ReplaceAll(input, ",", "")
	multiplier := 1.0
	switch {
	case strings.HasSuffix(input, "k"):
		multiplier = 1_000
		input = strings.TrimSuffix(input, "k")
	case strings.HasSuffix(input, "m"):
		multiplier = 1_000_000
		input = strings.TrimSuffix(input, "m")
	case strings.HasSuffix(input, "b"):
		multiplier = 1_000_000_000
		input = strings.TrimSuffix(input, "b")
	}
	value, err := strconv.ParseFloat(strings.TrimSpace(input), 64)
	if err != nil {
		return 0
	}
	return int(value * multiplier)
}

type webProfileResponse struct {
	Data struct {
		User webUser `json:"user"`
	} `json:"data"`
}

type webUser struct {
	ID             string `json:"id"`
	Username       string `json:"username"`
	FullName       string `json:"full_name"`
	Biography      string `json:"biography"`
	CategoryName   string `json:"category_name"`
	ExternalURL    string `json:"external_url"`
	ProfilePicURL  string `json:"profile_pic_url"`
	ProfilePicHD   string `json:"profile_pic_url_hd"`
	IsPrivate      bool   `json:"is_private"`
	IsVerified     bool   `json:"is_verified"`
	EdgeFollowedBy struct {
		Count int `json:"count"`
	} `json:"edge_followed_by"`
	EdgeFollow struct {
		Count int `json:"count"`
	} `json:"edge_follow"`
	EdgeOwnerToTimelineMedia struct {
		Count int `json:"count"`
	} `json:"edge_owner_to_timeline_media"`
}

type userFeedResponse struct {
	Items         []feedItem `json:"items"`
	MoreAvailable bool       `json:"more_available"`
	NextMaxID     string     `json:"next_max_id"`
}

type feedItem struct {
	ID             string       `json:"id"`
	PK             string       `json:"pk"`
	Code           string       `json:"code"`
	MediaType      int          `json:"media_type"`
	TakenAt        int64        `json:"taken_at"`
	LikeCount      int          `json:"like_count"`
	CommentCount   int          `json:"comment_count"`
	Caption        *caption     `json:"caption"`
	ImageVersions2 imageBundle  `json:"image_versions2"`
	VideoVersions  []videoEntry `json:"video_versions"`
	CarouselMedia  []feedItem   `json:"carousel_media"`
	User           feedUser     `json:"user"`
}

type caption struct {
	Text string `json:"text"`
}

type feedUser struct {
	Username string `json:"username"`
}

type imageBundle struct {
	Candidates []imageCandidate `json:"candidates"`
}

type imageCandidate struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type videoEntry struct {
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type storyResponse struct {
	Reel *struct {
		Items []storyPayloadItem `json:"items"`
	} `json:"reel"`
}

type storyPayloadItem struct {
	ID             string       `json:"id"`
	PK             string       `json:"pk"`
	Code           string       `json:"code"`
	TakenAt        int64        `json:"taken_at"`
	ExpiringAt     int64        `json:"expiring_at"`
	MediaType      int          `json:"media_type"`
	ImageVersions2 imageBundle  `json:"image_versions2"`
	VideoVersions  []videoEntry `json:"video_versions"`
}

func mapProfile(user webUser) Profile {
	return Profile{
		ID:             user.ID,
		Username:       user.Username,
		FullName:       user.FullName,
		Biography:      user.Biography,
		CategoryName:   user.CategoryName,
		ExternalURL:    user.ExternalURL,
		FollowersCount: user.EdgeFollowedBy.Count,
		FollowingCount: user.EdgeFollow.Count,
		PostsCount:     user.EdgeOwnerToTimelineMedia.Count,
		ProfilePicURL:  user.ProfilePicURL,
		ProfilePicHD:   user.ProfilePicHD,
		IsPrivate:      user.IsPrivate,
		IsVerified:     user.IsVerified,
	}
}

func mapPost(item feedItem) Post {
	post := Post{
		ID:           firstNonEmpty(item.ID, item.PK),
		Shortcode:    item.Code,
		Username:     item.User.Username,
		TakenAt:      item.TakenAt,
		LikeCount:    item.LikeCount,
		CommentCount: item.CommentCount,
	}
	if item.Caption != nil {
		post.Caption = item.Caption.Text
	}

	switch item.MediaType {
	case 8:
		for idx, media := range item.CarouselMedia {
			post.Media = append(post.Media, mapPostMedia(idx, media))
		}
	case 2:
		post.Media = append(post.Media, mapVideoMedia(0, item))
	default:
		post.Media = append(post.Media, mapImageMedia(0, item))
	}

	filtered := post.Media[:0]
	for _, media := range post.Media {
		if media.URL != "" {
			filtered = append(filtered, media)
		}
	}
	post.Media = filtered
	return post
}

func mapPostMedia(index int, item feedItem) PostMedia {
	if item.MediaType == 2 {
		return mapVideoMedia(index, item)
	}
	return mapImageMedia(index, item)
}

func mapImageMedia(index int, item feedItem) PostMedia {
	candidate := bestImage(item.ImageVersions2.Candidates)
	return PostMedia{
		Index:      index,
		Type:       "image",
		URL:        candidate.URL,
		PreviewURL: candidate.URL,
		Width:      candidate.Width,
		Height:     candidate.Height,
	}
}

func mapVideoMedia(index int, item feedItem) PostMedia {
	video := bestVideo(item.VideoVersions)
	image := bestImage(item.ImageVersions2.Candidates)
	return PostMedia{
		Index:      index,
		Type:       "video",
		URL:        video.URL,
		PreviewURL: image.URL,
		Width:      firstPositive(video.Width, image.Width),
		Height:     firstPositive(video.Height, image.Height),
	}
}

func mapStoryItem(username string, item storyPayloadItem) StoryItem {
	image := bestImage(item.ImageVersions2.Candidates)
	video := bestVideo(item.VideoVersions)
	mapped := StoryItem{
		ID:         item.ID,
		PK:         item.PK,
		Code:       item.Code,
		Username:   username,
		TakenAt:    item.TakenAt,
		ExpiringAt: item.ExpiringAt,
	}
	if item.MediaType == 2 && video.URL != "" {
		mapped.MediaType = "video"
		mapped.URL = video.URL
		mapped.PreviewURL = image.URL
		mapped.Width = firstPositive(video.Width, image.Width)
		mapped.Height = firstPositive(video.Height, image.Height)
		return mapped
	}
	mapped.MediaType = "image"
	mapped.URL = image.URL
	mapped.PreviewURL = image.URL
	mapped.Width = image.Width
	mapped.Height = image.Height
	return mapped
}

func bestImage(candidates []imageCandidate) imageCandidate {
	var best imageCandidate
	for _, candidate := range candidates {
		if candidate.URL == "" {
			continue
		}
		if candidate.Width*candidate.Height >= best.Width*best.Height {
			best = candidate
		}
	}
	return best
}

func bestVideo(candidates []videoEntry) videoEntry {
	var best videoEntry
	for _, candidate := range candidates {
		if candidate.URL == "" {
			continue
		}
		if candidate.Width*candidate.Height >= best.Width*best.Height {
			best = candidate
		}
	}
	return best
}

func firstPositive(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
