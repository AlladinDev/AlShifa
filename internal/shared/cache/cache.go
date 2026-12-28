package cache

import (
	"context"
	"errors"
	"hash/maphash"
	"sync"
	"time"

	"github.com/AlladinDev/AlShifa/internal/shared/interfaces"
)

var NotFoundError = errors.New("not found")
var ErrorExpiryCantBeInPast = errors.New("time cannot be in past")
var numOfShards = 100

const maxKeysToEvictAtRandom = 10

const MaxItemsPerShard = 60

type CacheItem struct {
	Data      any
	ExpiresAt time.Time
	Locked    bool
}
type ICache struct {
	Items map[string]*CacheItem
	lock  sync.RWMutex
	Count int16
}
type ShardManager struct {
	Batch []*ICache
	Seed  maphash.Seed
}

func (s *ShardManager) ReturnShardNumber(key string) uint64 {
	var h maphash.Hash
	h.SetSeed(s.Seed)
	_, _ = h.WriteString(key)
	// Modulo operation to get the shard bucket
	return h.Sum64() % uint64(numOfShards)
}

func NewCache() interfaces.Cache[string, any] {
	cacheSlice := make([]*ICache, 0, numOfShards)
	for range numOfShards {
		cacheSlice = append(cacheSlice, &ICache{
			Items: make(map[string]*CacheItem),
			Count: 0,
		})
	}
	return &ShardManager{
		Batch: cacheSlice,
		Seed:  maphash.MakeSeed(),
	}
}

func (s *ShardManager) Get(ctx context.Context, key string) (any, error) {
	shardNumber := s.ReturnShardNumber(key)
	shard := s.Batch[shardNumber]
	shard.lock.RLock()
	defer shard.lock.RUnlock()

	item, ok := shard.Items[key]
	if !ok {
		return nil, NotFoundError
	}

	//if we get key but it is expired so delete it we dont want to give back expired key
	if time.Now().After(item.ExpiresAt) {
		s.Delete(ctx, key)
		return nil, NotFoundError
	}

	return item.Data, nil
}

func (s *ShardManager) GetAndDelete(ctx context.Context, key string) (any, error) {
	shardNumber := s.ReturnShardNumber(key)
	shard := s.Batch[shardNumber]
	shard.lock.Lock()
	defer shard.lock.Unlock()

	item, ok := shard.Items[key]
	if !ok {
		return nil, NotFoundError
	}

	//also delete the shard items count
	shard.Count--
	shard.Count = max(shard.Count, 0)

	//now first delete this key from shard and then return the value
	delete(shard.Items, key)

	return item.Data, nil

}

func (s *ShardManager) Delete(ctx context.Context, key string) error {
	shardNumber := s.ReturnShardNumber(key)

	shard := s.Batch[shardNumber]

	shard.lock.Lock()
	defer shard.lock.Unlock()

	_, exists := s.Batch[shardNumber].Items[key]
	if !exists {
		return NotFoundError
	}

	shard.Count--
	delete(shard.Items, key)

	return nil
}

func (s *ShardManager) Update(ctx context.Context, key string, value any, ttl time.Duration) error {
	shardNumber := s.ReturnShardNumber(key)
	shard := s.Batch[shardNumber]

	shard.lock.Lock()
	defer shard.lock.Unlock()

	item, exists := s.Batch[shardNumber].Items[key]
	if !exists {
		return NotFoundError
	}

	item.Data = value
	item.ExpiresAt = time.Now().Add(ttl)

	return nil
}

func (s *ShardManager) Lock(ctx context.Context, key string) error {
	shardNumber := s.ReturnShardNumber(key)

	shard := s.Batch[shardNumber]

	shard.lock.Lock()
	defer shard.lock.Unlock()

	item, exists := shard.Items[key]
	if !exists {
		return NotFoundError
	}

	item.Locked = true

	return nil
}

func EvictExpiredItems(shard *ICache) {

}

func (s *ShardManager) Unlock(ctx context.Context, key string) error {
	shardNumber := s.ReturnShardNumber(key)

	shard := s.Batch[shardNumber]

	shard.lock.Lock()
	defer shard.lock.Unlock()
	item, exists := shard.Items[key]
	if !exists {
		return NotFoundError
	}

	item.Locked = false

	return nil

}

func (s *ShardManager) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	shardNumber := s.ReturnShardNumber(key)

	shard := s.Batch[shardNumber]
	shard.lock.Lock()
	defer shard.lock.Unlock()

	if ttl < 0 {
		return ErrorExpiryCantBeInPast
	}

	if shard.Count > MaxItemsPerShard {
		EvictSomeKeys(shard)
	}

	shard.Items[key] = &CacheItem{
		Data:      value,
		ExpiresAt: time.Now().Add(ttl),
		Locked:    false,
	}
	shard.Count++

	return nil
}

func EvictSomeKeys(shard *ICache) {
	deletedCount := 0
	for key, _ := range shard.Items {
		if deletedCount > maxKeysToEvictAtRandom {
			break
		}
		deletedCount++
		shard.Count--
		delete(shard.Items, key)
	}
}

func (s *ShardManager) CleanEvictedKeys(evictionPeriod time.Duration) {
	ticker := time.NewTicker(evictionPeriod)
	for range ticker.C {
		for _, shard := range s.Batch {
			shard.lock.Lock()
			defer shard.lock.Unlock()
			for key, item := range shard.Items {
				if time.Now().After(item.ExpiresAt) {
					delete(shard.Items, key)
					shard.Count--
				}
			}
		}
	}
}
