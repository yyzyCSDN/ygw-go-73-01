package dedup

import (
	"fmt"
	"sort"

	"github.com/cespare/xxhash/v2"
)

func Bucket(key string) string {
	hash := xxhash.Sum64String(key)
	return fmt.Sprintf("b%02d", hash%64)
}

func Normalize(key string) string {
	normalized := make([]byte, 0, len(key))
	for index := 0; index < len(key); index++ {
		ch := key[index]
		if ch >= 'A' && ch <= 'Z' {
			ch = ch + 32
		}
		if (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == ':' {
			normalized = append(normalized, ch)
		}
	}
	return string(normalized)
}

func BucketOf(keys []string) map[string][]string {
	buckets := make(map[string][]string)
	for _, key := range keys {
		bucket := Bucket(key)
		buckets[bucket] = append(buckets[bucket], key)
	}
	for bucket := range buckets {
		sort.Strings(buckets[bucket])
	}
	return buckets
}
