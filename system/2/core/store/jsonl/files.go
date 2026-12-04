package jsonl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
)

// read a jsonl file into a list of a generic type
func readFile[T any](ctx context.Context, path string) ([]T, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	records := make([]T, 0)
	decoder := json.NewDecoder(file)
	decoder.UseNumber()
	for {
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		var record T
		err := decoder.Decode(&record)
		switch {
		case errors.Is(err, io.EOF):
			return records, false, nil
		case errors.Is(err, io.ErrUnexpectedEOF):
			return records, true, nil
		case err != nil:
			return nil, false, fmt.Errorf("decode record %d: %w", len(records)+1, err)
		default:
			records = append(records, record)
		}
	}
}

func lock(ctx context.Context, directory, name string, write bool) (func(), error) {
	if strings.TrimSpace(directory) == "" {
		return nil, errors.New("store directory is not configured")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	lock := flock.New(filepath.Join(directory, name), flock.SetPermissions(0600))
	var acquired bool
	var err error
	if write {
		acquired, err = lock.TryLockContext(ctx, 10*time.Millisecond)
	} else {
		acquired, err = lock.TryRLockContext(ctx, 10*time.Millisecond)
	}
	if err != nil {
		_ = lock.Close()
		return nil, err
	}
	if !acquired {
		_ = lock.Close()
		return nil, errors.New("could not acquire store lock")
	}
	return func() { _ = lock.Close() }, nil
}

func writeAtomic(ctx context.Context, path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".store-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
