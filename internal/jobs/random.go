package jobs

import (
	"crypto/rand"
	"encoding/hex"
)

func randomID() (string, error) {
	buf := make([]byte, 10)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
