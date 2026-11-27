package protocol

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

const credentialWindow = 10 * time.Minute
const credentialSkew = time.Minute

func rotatingToken(secret string, window int64) string {
	label := strconv.FormatInt(window, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("agent-runtime guest credential v1\x00" + label))
	return label + "." + hex.EncodeToString(mac.Sum(nil))
}

func validRotatingToken(secret, token string, now time.Time) bool {
	windowText, digest, ok := strings.Cut(token, ".")
	if !ok || len(digest) != sha256.Size*2 || len(windowText) > 12 {
		return false
	}
	window, err := strconv.ParseInt(windowText, 10, 64)
	if err != nil {
		return false
	}
	seconds := int64(credentialWindow / time.Second)
	earliest := now.Add(-credentialSkew).Unix() / seconds
	latest := now.Add(credentialSkew).Unix() / seconds
	return window >= earliest && window <= latest && hmac.Equal([]byte(token), []byte(rotatingToken(secret, window)))
}
