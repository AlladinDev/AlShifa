package cache

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// BenchmarkHardcoreTraffic simulates thousands of aggressive, fighting requests
// to push a 2-core CPU to its absolute limit with intense context switching.
func BenchmarkHardcoreTraffic(b *testing.B) {
	c := NewCache()
	ctx := context.Background()

	// Prefill data pool
	for i := 0; i < 1000; i++ {
		_ = c.Set(ctx, fmt.Sprintf("key-%d", i), i, 10*time.Minute)
	}

	// 5,000 goroutines fighting over your cores simultaneously
	numGoroutines := 5000

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		var wg sync.WaitGroup
		startSignal := make(chan struct{}) // Synchronization gate to launch all routines at once

		for g := 0; g < numGoroutines; g++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				<-startSignal // Wait for the gate to open

				key := fmt.Sprintf("key-%d", id%1000)

				// Heavy Mixed Workload (Read, Write, Update, Lock)
				switch id % 4 {
				case 0:
					_, _ = c.Get(ctx, key)
				case 1:
					_ = c.Set(ctx, key, id, 10*time.Minute)
				case 2:
					_ = c.Update(ctx, key, id*2, 10*time.Minute)
				case 3:
					_ = c.Lock(ctx, key)
					_ = c.Unlock(ctx, key)
				}
			}(g)
		}

		// Fire! Open the floodgates for all 5,000 goroutines to smash into the shards
		close(startSignal)
		wg.Wait()
	}
}

// BenchmarkParallelGet measures raw read throughput using standard Go runtime scaling
func BenchmarkParallelGet(b *testing.B) {
	c := NewCache()
	ctx := context.Background()

	for i := 0; i < 1000; i++ {
		_ = c.Set(ctx, fmt.Sprintf("key-%d", i), i, 10*time.Minute)
	}

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := fmt.Sprintf("key-%d", i%1000)
			_, _ = c.Get(ctx, key)
			i++
		}
	})
}

// BenchmarkParallelMixed measures 80% Read / 20% Write production profiles
func BenchmarkParallelMixed(b *testing.B) {
	c := NewCache()
	ctx := context.Background()

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := fmt.Sprintf("mixed-key-%d", i%500)

			if i%5 == 0 {
				_ = c.Set(ctx, key, i, 10*time.Minute)
			} else {
				_, _ = c.Get(ctx, key)
			}
			i++
		}
	})
}
