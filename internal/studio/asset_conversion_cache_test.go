package studioapp

import (
	"bytes"
	"context"
	"encoding/json"
	"sync"
	"testing"
)

func objConversionRequest(name, text string) []byte {
	request, _ := json.Marshal(struct {
		Kind string `json:"kind"`
		Name string `json:"name"`
		Text string `json:"text"`
	}{Kind: "obj", Name: name, Text: text})
	return request
}

func TestOBJConversionCacheReusesSuccessfulConversionAndInvalidatesChangedSource(t *testing.T) {
	t.Setenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE", "")
	app := &studio{objConversions: newObjConversionCache()}
	request := objConversionRequest("chair.obj", "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n")
	var first json.RawMessage
	if err := app.runAdmittedJobJSON(context.Background(), request, &first, ""); err != nil {
		t.Fatal("initial OBJ conversion", err)
	}
	if len(first) == 0 {
		t.Fatal("initial OBJ conversion returned no mesh")
	}

	// A test child configured to fail proves an exact repeat is served by the
	// cache instead of starting a second converter process.
	t.Setenv("VIBEREAL_QA03_ENGINE_JOB_FIXTURE", "crash")
	var repeated json.RawMessage
	if err := app.runAdmittedJobJSON(context.Background(), request, &repeated, ""); err != nil {
		t.Fatal("cached OBJ conversion started a failing child", err)
	}
	if !bytes.Equal(repeated, first) {
		t.Fatal("cached OBJ conversion changed the derived mesh response")
	}

	changed := objConversionRequest("chair.obj", "v 0 0 0\nv 2 0 0\nv 0 1 0\nf 1 2 3\n")
	var changedResult json.RawMessage
	if err := app.runAdmittedJobJSON(context.Background(), changed, &changedResult, ""); err == nil {
		t.Fatal("changed OBJ source reused the old conversion")
	}
}

func TestOBJConversionCacheIsBoundedLRU(t *testing.T) {
	cache := newObjConversionCacheWithLimits(2, 6)
	keyFor := func(text string) objConversionCacheKey {
		key, ok := objConversionKey(objConversionRequest("same.obj", text))
		if !ok {
			t.Fatal("OBJ request did not produce a cache key")
		}
		return key
	}
	first, second, third := keyFor("first"), keyFor("second"), keyFor("third")
	cache.put(first, []byte("one"))
	cache.put(second, []byte("two"))
	if _, ok := cache.get(first); !ok {
		t.Fatal("first cache entry was not found")
	}
	cache.put(third, []byte("tri"))
	if _, ok := cache.get(first); !ok {
		t.Fatal("recently used cache entry was evicted")
	}
	if _, ok := cache.get(second); ok {
		t.Fatal("least recently used cache entry was retained")
	}
	if payload, ok := cache.get(third); !ok || string(payload) != "tri" {
		t.Fatal("new cache entry was not retained")
	}
	if cache.usedBytes != 6 || len(cache.entries) != 2 {
		t.Fatalf("cache retained %d bytes and %d entries, want 6 bytes and 2 entries", cache.usedBytes, len(cache.entries))
	}
	cache.put(keyFor("too large"), []byte("1234567"))
	if cache.usedBytes != 6 || len(cache.entries) != 2 {
		t.Fatalf("oversized entry changed cache occupancy: %d bytes, %d entries", cache.usedBytes, len(cache.entries))
	}
}

func TestOBJConversionCacheKeyUsesNameAndSourceContent(t *testing.T) {
	base, ok := objConversionKey(objConversionRequest("chair.obj", "same contents"))
	if !ok {
		t.Fatal("valid OBJ request did not produce a cache key")
	}
	if next, _ := objConversionKey(objConversionRequest("table.obj", "same contents")); next == base {
		t.Fatal("different display name shared a cache entry")
	}
	if next, _ := objConversionKey(objConversionRequest("chair.obj", "changed contents")); next == base {
		t.Fatal("changed source shared a cache entry")
	}
	if _, ok := objConversionKey([]byte(`{"kind":"plan"}`)); ok {
		t.Fatal("non-OBJ job became cacheable")
	}
	optionChanged, ok := objConversionKey([]byte(`{"kind":"obj","name":"chair.obj","text":"same contents","normalize":"unit","futureOption":true}`))
	if !ok || optionChanged == base {
		t.Fatal("changed conversion option shared an existing cache entry")
	}
}

func TestOBJConversionCacheClearDropsEntries(t *testing.T) {
	cache := newObjConversionCache()
	key, ok := objConversionKey(objConversionRequest("chair.obj", "same contents"))
	if !ok {
		t.Fatal("valid OBJ request did not produce a cache key")
	}
	cache.put(key, []byte("mesh"))
	cache.clear()
	if _, ok := cache.get(key); ok || cache.usedBytes != 0 || len(cache.entries) != 0 {
		t.Fatalf("cleared cache retained data: bytes=%d entries=%d", cache.usedBytes, len(cache.entries))
	}
}

func TestOBJConversionCacheConcurrentAccess(t *testing.T) {
	cache := newObjConversionCache()
	var wait sync.WaitGroup
	for worker := range 16 {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for iteration := range 100 {
				key, ok := objConversionKey(objConversionRequest("chair.obj", string(rune('a'+(worker+iteration)%16))))
				if !ok {
					t.Error("OBJ request did not produce a cache key")
					return
				}
				cache.put(key, []byte("mesh"))
				cache.get(key)
			}
		}(worker)
	}
	wait.Wait()
	if cache.usedBytes > maxOBJConversionCacheBytes || len(cache.entries) > maxOBJConversionCacheEntries {
		t.Fatalf("concurrent cache exceeded limits: %d bytes, %d entries", cache.usedBytes, len(cache.entries))
	}
}
