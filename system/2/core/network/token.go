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

func Verify(secret []byte, token string) (string, error) {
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
	id := payload[:max(dot, 0)]
	if dot < 0 || err != nil || time.Now().Unix() >= expiry || Validate(id) != nil {
		return "", ErrInvalidToken
	}
	return id, nil
}

func sign(secret []byte, payload string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
