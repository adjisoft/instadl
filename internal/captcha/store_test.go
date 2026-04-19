package captcha

import (
	"testing"
	"time"
)

func TestStoreChallengeFlow(t *testing.T) {
	store := NewStore(time.Minute, time.Minute)
	now := time.Now()

	challenge, err := store.CreateChallenge(now)
	if err != nil {
		t.Fatalf("CreateChallenge() error = %v", err)
	}

	token, expiresAt, err := store.VerifyChallenge(now, challenge.ID, 320)
	if err != nil {
		t.Fatalf("VerifyChallenge() error = %v", err)
	}
	if token == "" || expiresAt.IsZero() {
		t.Fatalf("expected token and expiry, got %q %v", token, expiresAt)
	}
	if err := store.ConsumeToken(now, token); err != nil {
		t.Fatalf("ConsumeToken() error = %v", err)
	}
	if err := store.ConsumeToken(now, token); err == nil {
		t.Fatal("expected one-time token to fail on second use")
	}
}

func TestStoreExpiredChallenge(t *testing.T) {
	store := NewStore(time.Second, time.Second)
	now := time.Now()

	challenge, err := store.CreateChallenge(now)
	if err != nil {
		t.Fatalf("CreateChallenge() error = %v", err)
	}
	if _, _, err := store.VerifyChallenge(now.Add(2*time.Second), challenge.ID, 320); err == nil {
		t.Fatal("expected expired challenge error")
	}
}
