package instagram

type Profile struct {
	ID             string `json:"id"`
	Username       string `json:"username"`
	FullName       string `json:"full_name"`
	Biography      string `json:"biography"`
	CategoryName   string `json:"category_name,omitempty"`
	ExternalURL    string `json:"external_url,omitempty"`
	FollowersCount int    `json:"followers_count"`
	FollowingCount int    `json:"following_count"`
	PostsCount     int    `json:"posts_count"`
	ProfilePicURL  string `json:"profile_pic_url"`
	ProfilePicHD   string `json:"profile_pic_url_hd,omitempty"`
	IsPrivate      bool   `json:"is_private"`
	IsVerified     bool   `json:"is_verified"`
}

type Post struct {
	ID           string      `json:"id"`
	Shortcode    string      `json:"shortcode"`
	Username     string      `json:"username"`
	Caption      string      `json:"caption,omitempty"`
	TakenAt      int64       `json:"taken_at"`
	LikeCount    int         `json:"like_count,omitempty"`
	CommentCount int         `json:"comment_count,omitempty"`
	Media        []PostMedia `json:"media"`
}

type PostMedia struct {
	Index      int    `json:"index"`
	Type       string `json:"type"`
	URL        string `json:"url"`
	PreviewURL string `json:"preview_url,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
}

type StoryItem struct {
	ID         string `json:"id"`
	PK         string `json:"pk"`
	Code       string `json:"code,omitempty"`
	Username   string `json:"username"`
	TakenAt    int64  `json:"taken_at"`
	ExpiringAt int64  `json:"expiring_at"`
	MediaType  string `json:"media_type"`
	URL        string `json:"url"`
	PreviewURL string `json:"preview_url,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
}

type SavedItem struct {
	ID           string   `json:"id"`
	Shortcode    string   `json:"shortcode,omitempty"`
	Paths        []string `json:"paths"`
	MetadataPath string   `json:"metadata_path"`
	MediaType    string   `json:"media_type,omitempty"`
}

type RunResult struct {
	Target      string      `json:"target"`
	Kind        string      `json:"kind"`
	Found       int         `json:"found"`
	Downloaded  int         `json:"downloaded"`
	Skipped     int         `json:"skipped"`
	OutputDir   string      `json:"output_dir"`
	Items       []SavedItem `json:"items,omitempty"`
	ProfilePath string      `json:"profile_path,omitempty"`
}
