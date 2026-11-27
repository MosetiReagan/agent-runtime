package protocol

import (
	"strings"
	"testing"
	"time"
)

func TestRotatingGuestCredentials(t *testing.T) {
	secret := strings.Repeat("s", 64)
	start := time.Unix(18000, 0)
	window := start.Unix() / int64(credentialWindow/time.Second)
	before := rotatingToken(secret, window-1)
	current := rotatingToken(secret, window)
	if !validRotatingToken(secret, current, start) || !validRotatingToken(secret, before, start.Add(20*time.Second)) {
		t.Fatal("current token and one-minute grace should authenticate")
	}
	if validRotatingToken(secret, before, start.Add(61*time.Second)) || validRotatingToken(secret, secret, start) ||
		validRotatingToken(strings.Repeat("x", 64), current, start) {
		t.Fatal("expired, seed or other-machine token was accepted")
	}
}
