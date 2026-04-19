package jobs

import (
	"context"
	"testing"
	"time"

	"instadl/internal/scrape"
)

type fakeFetcher struct {
	result scrape.ScrapeResult
	err    error
}

func (f fakeFetcher) FetchAllUserMedia(ctx context.Context, jobID, username string, report func(scrape.Progress)) (scrape.ScrapeResult, error) {
	report(scrape.Progress{Phase: "profile"})
	report(scrape.Progress{Phase: "done"})
	return f.result, f.err
}

func TestManagerCreateAndComplete(t *testing.T) {
	manager := NewManager(fakeFetcher{
		result: scrape.ScrapeResult{
			Posts: []scrape.ScrapePost{{ID: "post-1"}},
		},
	}, 1, time.Minute, t.TempDir())
	defer manager.Close()

	job, err := manager.Create("demo", time.Now())
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		updated, err := manager.Get(job.ID, time.Now())
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		if updated.Status == StatusCompleted {
			if updated.Result == nil || len(updated.Result.Posts) != 1 {
				t.Fatalf("expected completed result, got %+v", updated.Result)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("job did not complete in time")
}
