package jsonl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// read a jsonl file into a list of a generic type
func ReadFile[T any](ctx context.Context, path string) ([]T, bool, error) {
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
