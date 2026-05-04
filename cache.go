package cache

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

type Loader[T any] = func(ctx context.Context) (T, error)

// SingleValueCache holds one value with TTL and singleflight protection.
type SingleValueCache[T any] struct {
	mu  sync.RWMutex
	val T
	exp time.Time
	ttl time.Duration
	sf  singleflight.Group

	loader Loader[T]
}

func NewSingleValueCache[T any](ttl time.Duration, loader Loader[T]) *SingleValueCache[T] {
	return &SingleValueCache[T]{ttl: ttl, loader: loader}
}

func (c *SingleValueCache[T]) tryGetUnexpired() (T, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if time.Now().Before(c.exp) {
		return c.val, true
	}
	var empty T
	return empty, false
}

const kDoKey = "single-value"

// Get returns the cached value if valid, otherwise loads it using loader in the struct
func (c *SingleValueCache[T]) Get(ctx context.Context) (T, error) {

	if value, notExpired := c.tryGetUnexpired(); notExpired {
		return value, nil
	}

	v, err, _ := c.sf.Do(kDoKey, func() (any, error) {
		if value, notExpired := c.tryGetUnexpired(); notExpired {
			return value, nil
		}
		res, err := c.loader(ctx)
		if err != nil {
			return nil, err
		}
		// Update cache
		c.mu.Lock()
		c.val = res
		c.exp = time.Now().Add(c.ttl)
		c.mu.Unlock()
		return res, nil
	})
	if err != nil {
		var empty T
		return empty, err
	}
	return v.(T), nil
}
