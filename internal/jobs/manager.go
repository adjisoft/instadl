package jobs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"instadl/internal/scrape"
)

type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
)

type Job struct {
	ID        string               `json:"job_id"`
	Username  string               `json:"username"`
	Status    Status               `json:"status"`
	Progress  scrape.Progress      `json:"progress"`
	Result    *scrape.ScrapeResult `json:"result,omitempty"`
	Error     string               `json:"error,omitempty"`
	CreatedAt time.Time            `json:"created_at"`
	UpdatedAt time.Time            `json:"updated_at"`
	ExpiresAt time.Time            `json:"expires_at"`
}

type Fetcher interface {
	FetchAllUserMedia(ctx context.Context, jobID, username string, report func(scrape.Progress)) (scrape.ScrapeResult, error)
}

type Manager struct {
	mu         sync.RWMutex
	fetcher    Fetcher
	jobs       map[string]*Job
	semaphore  chan struct{}
	ttl        time.Duration
	cancel     context.CancelFunc
	outputRoot string
}

func NewManager(fetcher Fetcher, concurrency int, ttl time.Duration, outputRoot string) *Manager {
	if concurrency <= 0 {
		concurrency = 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	manager := &Manager{
		fetcher:    fetcher,
		jobs:       make(map[string]*Job),
		semaphore:  make(chan struct{}, concurrency),
		ttl:        ttl,
		cancel:     cancel,
		outputRoot: outputRoot,
	}
	go manager.cleanupLoop(ctx)
	return manager
}

func (m *Manager) Close() {
	m.cancel()
}

func (m *Manager) Create(username string, now time.Time) (*Job, error) {
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	job := &Job{
		ID:        id,
		Username:  username,
		Status:    StatusPending,
		Progress:  scrape.Progress{Phase: "queued"},
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(m.ttl),
	}
	m.mu.Lock()
	m.jobs[id] = job
	m.mu.Unlock()

	go m.run(job)
	return cloneJob(job), nil
}

func (m *Manager) Get(id string, now time.Time) (*Job, error) {
	m.mu.RLock()
	job, ok := m.jobs[id]
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("job not found")
	}
	if now.After(job.ExpiresAt) {
		return nil, errors.New("job expired")
	}
	return cloneJob(job), nil
}

func (m *Manager) FindMedia(jobID, mediaID string, now time.Time) (scrape.DownloadableMedia, error) {
	job, err := m.Get(jobID, now)
	if err != nil {
		return scrape.DownloadableMedia{}, err
	}
	if job.Result == nil {
		return scrape.DownloadableMedia{}, errors.New("job result not ready")
	}
	for _, story := range job.Result.Stories {
		if story.ID == mediaID {
			return story, nil
		}
	}
	for _, post := range job.Result.Posts {
		for _, media := range post.Media {
			if media.ID == mediaID {
				return media, nil
			}
		}
	}
	return scrape.DownloadableMedia{}, errors.New("media not found")
}

func (m *Manager) run(job *Job) {
	m.semaphore <- struct{}{}
	defer func() { <-m.semaphore }()

	m.update(job.ID, func(target *Job) {
		target.Status = StatusRunning
		target.Progress = scrape.Progress{Phase: "verifying"}
		target.UpdatedAt = time.Now()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	result, err := m.fetcher.FetchAllUserMedia(ctx, job.ID, job.Username, func(progress scrape.Progress) {
		m.update(job.ID, func(target *Job) {
			target.Progress = progress
			target.UpdatedAt = time.Now()
		})
	})

	if err != nil {
		m.update(job.ID, func(target *Job) {
			target.Status = StatusFailed
			target.Error = err.Error()
			target.Progress.Phase = "failed"
			target.UpdatedAt = time.Now()
		})
		return
	}

	m.update(job.ID, func(target *Job) {
		target.Status = StatusCompleted
		target.Result = &result
		target.Progress.Phase = "done"
		target.Progress.PostsFound = len(result.Posts)
		target.Progress.StoriesFound = len(result.Stories)
		target.Progress.MediaDownloaded = countMedia(result)
		target.UpdatedAt = time.Now()
	})
}

func (m *Manager) update(id string, fn func(*Job)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if job, ok := m.jobs[id]; ok {
		fn(job)
	}
}

func (m *Manager) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			m.cleanup(now)
		}
	}
}

func (m *Manager) cleanup(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, job := range m.jobs {
		if now.After(job.ExpiresAt) {
			delete(m.jobs, id)
			_ = os.RemoveAll(filepath.Join(m.outputRoot, "jobs", id))
		}
	}
}

func cloneJob(job *Job) *Job {
	if job == nil {
		return nil
	}
	cloned := *job
	if job.Result != nil {
		result := *job.Result
		result.Posts = append([]scrape.ScrapePost(nil), job.Result.Posts...)
		result.Stories = append([]scrape.DownloadableMedia(nil), job.Result.Stories...)
		cloned.Result = &result
	}
	return &cloned
}

func countMedia(result scrape.ScrapeResult) int {
	total := len(result.Stories)
	for _, post := range result.Posts {
		total += len(post.Media)
	}
	return total
}
