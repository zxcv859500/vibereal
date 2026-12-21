package studioapp

import (
	"container/list"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"sync"
)

const (
	objConversionCacheFormat          = "obj-mesh-v1"
	maxOBJConversionCacheEntries      = 32
	maxOBJConversionCacheBytes        = 16 << 20
	maxOBJConversionCacheRequestBytes = maxProjectFileBytes * 8
)

type objConversionCacheKey [sha256.Size]byte

type objConversionCacheEntry struct {
	key     objConversionCacheKey
	payload []byte
}

// objConversionCache keeps only successful, derived OBJ mesh responses in the
// current Studio process. It does not retain source text or persist paths.
type objConversionCache struct {
	mu         sync.Mutex
	maxEntries int
	maxBytes   int
	usedBytes  int
	entries    map[objConversionCacheKey]*list.Element
	lru        *list.List
}

func newObjConversionCache() *objConversionCache {
	return newObjConversionCacheWithLimits(maxOBJConversionCacheEntries, maxOBJConversionCacheBytes)
}

func newObjConversionCacheWithLimits(maxEntries, maxBytes int) *objConversionCache {
	return &objConversionCache{
		maxEntries: maxEntries,
		maxBytes:   maxBytes,
		entries:    make(map[objConversionCacheKey]*list.Element),
		lru:        list.New(),
	}
}

func objConversionKey(requestJSON []byte) (objConversionCacheKey, bool) {
	var request struct {
		Kind string `json:"kind"`
	}
	if len(requestJSON) > maxOBJConversionCacheRequestBytes || json.Unmarshal(requestJSON, &request) != nil || request.Kind != "obj" {
		return objConversionCacheKey{}, false
	}

	// Hash the complete job request so any source or conversion option change
	// misses the cache. The format prefix invalidates old conversions when the
	// OBJ parser or its output contract changes.
	hash := sha256.New()
	hash.Write([]byte(objConversionCacheFormat))
	hash.Write([]byte{0})
	var length [8]byte
	binary.BigEndian.PutUint64(length[:], uint64(len(requestJSON)))
	hash.Write(length[:])
	hash.Write(requestJSON)
	var key objConversionCacheKey
	copy(key[:], hash.Sum(nil))
	return key, true
}

func (c *objConversionCache) get(key objConversionCacheKey) ([]byte, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	element, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	c.lru.MoveToFront(element)
	return element.Value.(*objConversionCacheEntry).payload, true
}

func (c *objConversionCache) put(key objConversionCacheKey, payload []byte) {
	if c == nil || len(payload) == 0 || len(payload) > c.maxBytes || c.maxEntries <= 0 || c.maxBytes <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if previous, ok := c.entries[key]; ok {
		c.removeLocked(previous)
	}
	for len(c.entries) >= c.maxEntries || c.usedBytes > c.maxBytes-len(payload) {
		oldest := c.lru.Back()
		if oldest == nil {
			break
		}
		c.removeLocked(oldest)
	}
	entry := &objConversionCacheEntry{key: key, payload: append([]byte(nil), payload...)}
	c.entries[key] = c.lru.PushFront(entry)
	c.usedBytes += len(entry.payload)
}

func (c *objConversionCache) removeLocked(element *list.Element) {
	entry := element.Value.(*objConversionCacheEntry)
	delete(c.entries, entry.key)
	c.usedBytes -= len(entry.payload)
	c.lru.Remove(element)
}

func (c *objConversionCache) clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries = make(map[objConversionCacheKey]*list.Element)
	c.lru.Init()
	c.usedBytes = 0
	c.mu.Unlock()
}
