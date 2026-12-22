package network

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"
)

var ErrInvalidToken = errors.New("invalid or expired network token")

func Issue(secret []byte, id string, ttl time.Duration) string {
	payload := id + "." + strconv.FormatInt(time.Now().Add(ttl).Unix(), 10)
	return payload + "." + sign(secret, payload)
}

// A signed membership reference is distinct from a dreamer's network token.
// The portal backend resolves it against current membership on every use.
func IssueMember(secret []byte, membership int64, ttl time.Duration) string {
	return Issue(secret, "member:"+strconv.FormatInt(membership, 10), ttl)
}

func VerifyMember(secret []byte, token string) (int64, error) {
	id, err := verify(secret, token, "member:")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(id, 10, 64)
}

func Verify(secret []byte, token string) (string, error) {
	return verify(secret, token, "")
}

func verify(secret []byte, token, prefix string) (string, error) {
	end := strings.LastIndexByte(token, '.')
	if end < 0 {
		return "", ErrInvalidToken
	}
	payload, signature := token[:end], token[end+1:]
	if !hmac.Equal([]byte(signature), []byte(sign(secret, payload))) {
		return "", ErrInvalidToken
	}
	dot := strings.LastIndexByte(payload, '.')
	expiry, err := strconv.ParseInt(payload[dot+1:], 10, 64)
	id, ok := strings.CutPrefix(payload[:max(dot, 0)], prefix)
	if !ok || dot < 0 || err != nil || time.Now().Unix() >= expiry || Validate(id) != nil {
		return "", ErrInvalidToken
	}
	return id, nil
}

func sign(secret []byte, payload string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
