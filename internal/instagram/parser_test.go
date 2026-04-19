package instagram

import "testing"

func TestMapProfile(t *testing.T) {
	payload := webUser{
		ID:            "123",
		Username:      "demo",
		FullName:      "Demo User",
		Biography:     "Hello",
		ExternalURL:   "https://example.com",
		ProfilePicURL: "https://cdn/profile.jpg",
		ProfilePicHD:  "https://cdn/profile_hd.jpg",
		IsPrivate:     true,
		IsVerified:    true,
	}
	payload.EdgeFollowedBy.Count = 11
	payload.EdgeFollow.Count = 12
	payload.EdgeOwnerToTimelineMedia.Count = 13

	profile := mapProfile(payload)
	if profile.Username != "demo" || profile.PostsCount != 13 || !profile.IsPrivate {
		t.Fatalf("unexpected profile mapping: %+v", profile)
	}
}

func TestMapPostMediaVariants(t *testing.T) {
	imagePost := mapPost(feedItem{
		ID:        "1",
		Code:      "AAA",
		MediaType: 1,
		ImageVersions2: imageBundle{Candidates: []imageCandidate{
			{URL: "https://cdn/img-small.jpg", Width: 320, Height: 320},
			{URL: "https://cdn/img-large.jpg", Width: 1080, Height: 1080},
		}},
	})
	if len(imagePost.Media) != 1 || imagePost.Media[0].URL != "https://cdn/img-large.jpg" {
		t.Fatalf("unexpected image media: %+v", imagePost.Media)
	}

	videoPost := mapPost(feedItem{
		ID:        "2",
		Code:      "BBB",
		MediaType: 2,
		VideoVersions: []videoEntry{
			{URL: "https://cdn/video.mp4", Width: 720, Height: 1280},
		},
		ImageVersions2: imageBundle{Candidates: []imageCandidate{
			{URL: "https://cdn/video-preview.jpg", Width: 720, Height: 1280},
		}},
	})
	if videoPost.Media[0].Type != "video" || videoPost.Media[0].URL != "https://cdn/video.mp4" {
		t.Fatalf("unexpected video media: %+v", videoPost.Media)
	}

	carouselPost := mapPost(feedItem{
		ID:        "3",
		Code:      "CCC",
		MediaType: 8,
		CarouselMedia: []feedItem{
			{
				MediaType: 1,
				ImageVersions2: imageBundle{Candidates: []imageCandidate{
					{URL: "https://cdn/c1.jpg", Width: 800, Height: 800},
				}},
			},
			{
				MediaType: 2,
				VideoVersions: []videoEntry{
					{URL: "https://cdn/c2.mp4", Width: 720, Height: 1280},
				},
			},
		},
	})
	if len(carouselPost.Media) != 2 || carouselPost.Media[1].Type != "video" {
		t.Fatalf("unexpected carousel media: %+v", carouselPost.Media)
	}
}

func TestMapStoryItem(t *testing.T) {
	item := mapStoryItem("demo", storyPayloadItem{
		ID:         "story-1",
		PK:         "story-1",
		Code:       "ABC",
		TakenAt:    1,
		ExpiringAt: 2,
		MediaType:  2,
		VideoVersions: []videoEntry{
			{URL: "https://cdn/story.mp4", Width: 720, Height: 1280},
		},
		ImageVersions2: imageBundle{Candidates: []imageCandidate{
			{URL: "https://cdn/story.jpg", Width: 720, Height: 1280},
		}},
	})
	if item.MediaType != "video" || item.URL != "https://cdn/story.mp4" {
		t.Fatalf("unexpected story item: %+v", item)
	}
}
