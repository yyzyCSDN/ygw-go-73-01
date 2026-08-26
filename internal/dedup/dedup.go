package dedup

import (
	"sort"
	"sync"
)

type Store struct {
	mu      sync.Mutex
	seen    map[string]uint64
	buckets map[string][]string
	limit   int
}

func NewStore(limit int) *Store {
	if limit < 1 {
		limit = 1
	}
	return &Store{
		seen:    make(map[string]uint64),
		buckets: make(map[string][]string),
		limit:   limit,
	}
}

func (s *Store) Seen(key string, seq uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	last, ok := s.seen[key]
	if !ok {
		return false
	}
	return last >= seq
}

func (s *Store) Mark(key string, seq uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen[key] = seq
	bucket := Bucket(key)
	keys := s.buckets[bucket]
	for _, existing := range keys {
		if existing == key {
			return
		}
	}
	s.buckets[bucket] = append(keys, key)
	if len(s.buckets[bucket]) > s.limit {
		s.buckets[bucket] = s.buckets[bucket][len(s.buckets[bucket])-s.limit:]
	}
}

func (s *Store) Clear(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.seen, key)
	bucket := Bucket(key)
	keys := s.buckets[bucket]
	out := keys[:0]
	for _, existing := range keys {
		if existing != key {
			out = append(out, existing)
		}
	}
	s.buckets[bucket] = out
}

func (s *Store) Prune(before uint64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := 0
	for key, seq := range s.seen {
		if seq < before {
			delete(s.seen, key)
			removed++
		}
	}
	for bucket, keys := range s.buckets {
		out := keys[:0]
		for _, key := range keys {
			if _, ok := s.seen[key]; ok {
				out = append(out, key)
			}
		}
		s.buckets[bucket] = out
	}
	return removed
}

func (s *Store) Size() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.seen)
}

func (s *Store) BucketSizes() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	sizes := make(map[string]int, len(s.buckets))
	for bucket, keys := range s.buckets {
		sizes[bucket] = len(keys)
	}
	return sizes
}

func (s *Store) SortedKeys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	keys := make([]string, 0, len(s.seen))
	for key := range s.seen {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
