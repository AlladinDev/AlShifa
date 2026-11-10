package cache

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestCache_RaceConditions(t *testing.T) {
	c := NewCache()

	ctx := context.Background()

	// Number of concurrent workers per operation type
	workers := 1000
	var wg sync.WaitGroup

	// 1. Concurrent SET workers
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("key-%d", id%10) // Restricting keys to cause deliberate contention
			_ = c.Set(ctx, key, id, 10*time.Minute)
		}(i)
	}

	// 2. Concurrent GET workers
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("key-%d", id%10)
			_, _ = c.Get(ctx, key)
		}(i)
	}

	// 3. Concurrent UPDATE workers
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("key-%d", id%10)
			_ = c.Update(ctx, key, id*2, 10*time.Minute)
		}(i)
	}

	// 4. Concurrent LOCK & UNLOCK workers
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("key-%d", id%10)
			_ = c.Lock(ctx, key)
			_ = c.Unlock(ctx, key)
		}(i)
	}

	// 5. Concurrent DELETE workers
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("key-%d", id%10)
			_ = c.Delete(ctx, key)
		}(i)
	}

	// Wait for all 500 concurrent operations to smash into the cache at once
	wg.Wait()
}
