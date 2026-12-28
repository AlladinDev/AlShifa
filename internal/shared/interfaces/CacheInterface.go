// Package interfaces provides abstractions for caching mechanisms.
package interfaces

import (
	"context"
	"time"
)

type Cache[K comparable, V any] interface {
	Set(ctx context.Context, key K, value V, ttl time.Duration) error
	Get(ctx context.Context, key K) (V, error)
	GetAndDelete(ctx context.Context, key K) (value V, err error)
	Lock(ctx context.Context, key string) error
	Unlock(ctx context.Context, key string) error
	Update(ctx context.Context, key K, value V, ttl time.Duration) error
	Delete(ctx context.Context, key K) error
}
