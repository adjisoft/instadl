package captcha

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

type Challenge struct {
	ID          string    `json:"challenge_id"`
	TrackWidth  int       `json:"track_width"`
	HandleWidth int       `json:"handle_width"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type challengeEntry struct {
	Challenge
	targetX   int
	tolerance int
}

type tokenEntry struct {
	ExpiresAt time.Time
	Used      bool
}

type Store struct {
	mu             sync.Mutex
	challenges     map[string]challengeEntry
	verifiedTokens map[string]tokenEntry
	challengeTTL   time.Duration
	tokenTTL       time.Duration
	trackWidth     int
	handleWidth    int
	requiredOffset int
	tolerance      int
}

func NewStore(challengeTTL, tokenTTL time.Duration) *Store {
	return &Store{
		challenges:     make(map[string]challengeEntry),
		verifiedTokens: make(map[string]tokenEntry),
		challengeTTL:   challengeTTL,
		tokenTTL:       tokenTTL,
		trackWidth:     320,
		handleWidth:    54,
		requiredOffset: 320,
		tolerance:      18,
	}
}

func (s *Store) CreateChallenge(now time.Time) (Challenge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	id, err := randomToken(12)
	if err != nil {
		return Challenge{}, err
	}
	expiresAt := now.Add(s.challengeTTL)
	entry := challengeEntry{
		Challenge: Challenge{
			ID:          id,
			TrackWidth:  s.trackWidth,
			HandleWidth: s.handleWidth,
			ExpiresAt:   expiresAt,
		},
		targetX:   s.requiredOffset,
		tolerance: s.tolerance,
	}
	s.challenges[id] = entry
	s.cleanupLocked(now)
	return entry.Challenge, nil
}

func (s *Store) VerifyChallenge(now time.Time, challengeID string, offset int) (string, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.challenges[challengeID]
	if !ok {
		return "", time.Time{}, errors.New("captcha challenge not found")
	}
	if now.After(entry.ExpiresAt) {
		delete(s.challenges, challengeID)
		return "", time.Time{}, errors.New("captcha challenge expired")
	}
	if offset < entry.targetX-entry.tolerance || offset > entry.targetX+entry.tolerance {
		return "", time.Time{}, errors.New("captcha verification failed")
	}
	delete(s.challenges, challengeID)

	token, err := randomToken(18)
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt := now.Add(s.tokenTTL)
	s.verifiedTokens[token] = tokenEntry{ExpiresAt: expiresAt}
	s.cleanupLocked(now)
	return token, expiresAt, nil
}

func (s *Store) ConsumeToken(now time.Time, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.verifiedTokens[token]
	if !ok {
		return errors.New("captcha token not found")
	}
	if entry.Used {
		return errors.New("captcha token already used")
	}
	if now.After(entry.ExpiresAt) {
		delete(s.verifiedTokens, token)
		return errors.New("captcha token expired")
	}
	entry.Used = true
	s.verifiedTokens[token] = entry
	s.cleanupLocked(now)
	return nil
}

func (s *Store) Cleanup(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked(now)
}

func (s *Store) cleanupLocked(now time.Time) {
	for key, challenge := range s.challenges {
		if now.After(challenge.ExpiresAt) {
			delete(s.challenges, key)
		}
	}
	for key, token := range s.verifiedTokens {
		if token.Used || now.After(token.ExpiresAt) {
			delete(s.verifiedTokens, key)
		}
	}
}

func randomToken(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
