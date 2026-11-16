package rememberepisode

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type enqueueFunc func(context.Context, string) error

func (f enqueueFunc) Enqueue(ctx context.Context, id string) error { return f(ctx, id) }

func TestQueuedStoreOrdersWritesAndReportsFailures(t *testing.T) {
	ctx := context.Background()
	record := Episode{ID: "episode", Content: "Evidence.", RecordedAt: time.Now().UTC()}
	stored, enqueued := false, false
	failure := errors.New("pending unavailable")
	store := &QueuedStore{
		Archive: storeFunc(func(_ context.Context, got Episode) error {
			if got.ID != record.ID {
				t.Fatal("archive received the wrong episode")
			}
			stored = true
			return nil
		}),
		Pending: enqueueFunc(func(_ context.Context, id string) error {
			if !stored || id != record.ID {
				t.Fatal("enqueue preceded durable storage or referenced another episode")
			}
			enqueued = true
			return failure
		}),
	}
	if err := store.Save(ctx, record); !errors.Is(err, failure) || !strings.Contains(err.Error(), record.ID) || !stored || !enqueued {
		t.Fatalf("enqueue failure was hidden: %v", err)
	}
	stored, enqueued = false, false
	store.Archive = storeFunc(func(context.Context, Episode) error { return failure })
	if err := store.Save(ctx, record); !errors.Is(err, failure) || enqueued {
		t.Fatal("failed archive write reached pending storage")
	}
}
