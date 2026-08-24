package dedup

import "testing"

func TestDedupStore(t *testing.T) {
	store := NewStore(4)
	if store.Seen("rack:temp", 1) {
		t.Fatal("key should not be seen")
	}
	store.Mark("rack:temp", 1)
	if !store.Seen("rack:temp", 1) || !store.Seen("rack:temp", 0) {
		t.Fatal("key should be seen")
	}
	if store.Seen("rack:temp", 2) {
		t.Fatal("newer seq should not be seen")
	}
	store.Mark("rack:temp", 2)
	store.Mark("rack:dev", 3)
	if store.Size() != 2 {
		t.Fatalf("size = %d", store.Size())
	}
	store.Clear("rack:temp")
	if store.Seen("rack:temp", 2) {
		t.Fatal("cleared key should not be seen")
	}
	if removed := store.Prune(10); removed != 1 {
		t.Fatalf("pruned = %d", removed)
	}
	buckets := store.BucketSizes()
	if len(buckets) == 0 {
		t.Fatal("buckets empty")
	}
	keys := store.SortedKeys()
	if len(keys) != 0 {
		t.Fatalf("keys = %v", keys)
	}
}

func TestBucket(t *testing.T) {
	bucket := Bucket("rack-01:temp")
	if len(bucket) != 3 {
		t.Fatalf("bucket = %s", bucket)
	}
	if Normalize("Rack-01:Temp") != "rack-01:temp" {
		t.Fatalf("normalize = %s", Normalize("Rack-01:Temp"))
	}
	grouped := BucketOf([]string{"a", "b"})
	total := 0
	for _, keys := range grouped {
		total += len(keys)
	}
	if total != 2 {
		t.Fatalf("grouped = %v", grouped)
	}
}
