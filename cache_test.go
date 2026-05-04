package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSingleValueCache_Get(t *testing.T) {
	t.Run("basic load", func(t *testing.T) {
		loaderCalls := atomic.Int32{}
		loader := func(ctx context.Context) (string, error) {
			loaderCalls.Add(1)
			return "foo", nil
		}

		c := NewSingleValueCache(time.Hour, loader)
		val, err := c.Get(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val != "foo" {
			t.Errorf("expected foo, got %s", val)
		}
		if loaderCalls.Load() != 1 {
			t.Errorf("expected 1 loader call, got %d", loaderCalls.Load())
		}
	})

	t.Run("cache hit", func(t *testing.T) {
		loaderCalls := atomic.Int32{}
		loader := func(ctx context.Context) (string, error) {
			loaderCalls.Add(1)
			return "foo", nil
		}

		c := NewSingleValueCache(time.Hour, loader)
		_, _ = c.Get(t.Context())
		val, err := c.Get(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val != "foo" {
			t.Errorf("expected foo, got %s", val)
		}
		if loaderCalls.Load() != 1 {
			t.Errorf("expected 1 loader call (cached), got %d", loaderCalls.Load())
		}
	})

	t.Run("TTL expiration", func(t *testing.T) {
		loaderCalls := atomic.Int32{}
		loader := func(ctx context.Context) (string, error) {
			loaderCalls.Add(1)
			return "foo", nil
		}

		c := NewSingleValueCache(10*time.Millisecond, loader)
		_, _ = c.Get(t.Context())

		time.Sleep(20 * time.Millisecond)

		val, err := c.Get(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if val != "foo" {
			t.Errorf("expected foo, got %s", val)
		}
		if loaderCalls.Load() != 2 {
			t.Errorf("expected 2 loader calls (expired), got %d", loaderCalls.Load())
		}
	})

	t.Run("singleflight protection", func(t *testing.T) {
		loaderCalls := atomic.Int32{}
		startSignal := make(chan struct{})
		loader := func(ctx context.Context) (string, error) {
			loaderCalls.Add(1)
			<-startSignal // Wait to simulate slow load
			return "bar", nil
		}

		c := NewSingleValueCache(time.Hour, loader)

		var wg sync.WaitGroup
		const numConcurrent = 10
		for range numConcurrent {
			wg.Go(func() {
				val, err := c.Get(t.Context())
				if err != nil {
					t.Errorf("unexpected error: %v", err)
					return
				}
				if val != "bar" {
					t.Errorf("expected bar, got %s", val)
				}
			})
		}

		close(startSignal) // Trigger all loaders
		wg.Wait()

		if loaderCalls.Load() != 1 {
			t.Errorf("expected 1 loader call due to singleflight, got %d", loaderCalls.Load())
		}
	})

	t.Run("loader error", func(t *testing.T) {
		expectedErr := errors.New("load failed")
		loader := func(ctx context.Context) (string, error) {
			return "", expectedErr
		}

		c := NewSingleValueCache(time.Hour, loader)
		_, err := c.Get(t.Context())
		if !errors.Is(err, expectedErr) {
			t.Errorf("expected error %v, got %v", expectedErr, err)
		}
	})

	t.Run("context cancellation", func(t *testing.T) {
		loader := func(ctx context.Context) (string, error) {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(time.Second):
				return "slow", nil
			}
		}

		c := NewSingleValueCache(time.Hour, loader)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := c.Get(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled error, got %v", err)
		}
	})
}
