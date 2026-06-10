package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"
)

type cacheEntry struct {
	data      []byte
	createdAt time.Time
}

type Cache struct {
	mu      sync.RWMutex
	items   map[string]*cacheEntry
	order   []string
	maxSize int
	ttl     time.Duration
}

func NewCache(maxSize int, ttl time.Duration) *Cache {
	return &Cache{
		items:   make(map[string]*cacheEntry, maxSize),
		order:   make([]string, 0, maxSize),
		maxSize: maxSize,
		ttl:     ttl,
	}
}

func CacheKey(language, code, mode string, options []string) string {
	h := sha256.New()
	h.Write([]byte(language + "\x00" + code + "\x00" + mode + "\x00"))
	raw, _ := json.Marshal(options)
	h.Write(raw)
	return hex.EncodeToString(h.Sum(nil))
}

func (c *Cache) Get(key string) []byte {
	c.mu.RLock()
	entry, ok := c.items[key]
	c.mu.RUnlock()
	if !ok {
		return nil
	}
	if time.Since(entry.createdAt) > c.ttl {
		c.mu.Lock()
		delete(c.items, key)
		c.mu.Unlock()
		return nil
	}
	return entry.data
}

func (c *Cache) Put(key string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.items[key]; exists {
		c.items[key] = &cacheEntry{data: data, createdAt: time.Now()}
		return
	}
	if len(c.items) >= c.maxSize {
		delete(c.items, c.order[0])
		c.order = c.order[1:]
	}
	c.items[key] = &cacheEntry{data: data, createdAt: time.Now()}
	c.order = append(c.order, key)
}
