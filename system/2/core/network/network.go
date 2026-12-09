package network

import (
	"context"
	"errors"
	"regexp"
)

var ErrMissing = errors.New("request has no network")

var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

func Validate(id string) error {
	if !validID.MatchString(id) {
		return errors.New("network ID must be 1-128 letters, digits, dots, hyphens, or underscores")
	}
	return nil
}

type key struct{}

func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, key{}, id)
}

func From(ctx context.Context) (string, error) {
	id, _ := ctx.Value(key{}).(string)
	if id == "" {
		return "", ErrMissing
	}
	return id, nil
}
