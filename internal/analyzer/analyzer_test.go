package analyzer

import (
	"reflect"
	"testing"
	"time"
)

func TestPrefixForKey(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		depth int
		want  string
	}{
		{name: "empty key", key: "", depth: 2, want: ""},
		{name: "zero depth", key: "user:profile:1", depth: 0, want: "user:profile:1"},
		{name: "no separator", key: "plain", depth: 2, want: "plain"},
		{name: "depth shorter than key", key: "user:profile:1", depth: 2, want: "user:profile"},
		{name: "depth equals key parts", key: "user:profile", depth: 2, want: "user:profile"},
		{name: "depth longer than key parts", key: "user:profile", depth: 3, want: "user:profile"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PrefixForKey(tt.key, tt.depth)
			if got != tt.want {
				t.Fatalf("PrefixForKey(%q, %d) = %q, want %q", tt.key, tt.depth, got, tt.want)
			}
		})
	}
}

func TestExpireStatusFromTTL(t *testing.T) {
	tests := []struct {
		name string
		ttl  time.Duration
		want ExpireStatus
	}{
		{name: "go-redis no expiration sentinel", ttl: -1, want: ExpireStatusNoExpire},
		{name: "go-redis deleted sentinel", ttl: -2, want: ExpireStatusDeleted},
		{name: "no expiration in seconds", ttl: -1 * time.Second, want: ExpireStatusNoExpire},
		{name: "deleted after scan in seconds", ttl: -2 * time.Second, want: ExpireStatusDeleted},
		{name: "has expiration", ttl: 30 * time.Second, want: ExpireStatusHasExpire},
		{name: "expires now", ttl: 0, want: ExpireStatusHasExpire},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExpireStatusFromTTL(tt.ttl)
			if got != tt.want {
				t.Fatalf("ExpireStatusFromTTL(%s) = %q, want %q", tt.ttl, got, tt.want)
			}
		})
	}
}

func TestTTLSecondsPreservesRedisSentinels(t *testing.T) {
	tests := []struct {
		name string
		ttl  time.Duration
		want int64
	}{
		{name: "go-redis no expiration sentinel", ttl: -1, want: -1},
		{name: "go-redis deleted sentinel", ttl: -2, want: -2},
		{name: "positive duration", ttl: 30 * time.Second, want: 30},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := TTLSeconds(tt.ttl)
			if got != tt.want {
				t.Fatalf("TTLSeconds(%s) = %d, want %d", tt.ttl, got, tt.want)
			}
		})
	}
}

func TestTopKeysKeepsLargestKeysInDescendingOrder(t *testing.T) {
	top := NewTopKeys(3)

	for _, key := range []KeyStat{
		{Key: "small", Bytes: 10},
		{Key: "large", Bytes: 300},
		{Key: "medium", Bytes: 200},
		{Key: "tiny", Bytes: 1},
		{Key: "larger", Bytes: 400},
	} {
		top.Add(key)
	}

	got := top.Sorted()
	want := []KeyStat{
		{Key: "larger", Bytes: 400},
		{Key: "large", Bytes: 300},
		{Key: "medium", Bytes: 200},
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("top.Sorted() = %#v, want %#v", got, want)
	}
}

func TestSummaryAggregation(t *testing.T) {
	summary := NewSummary(2, 3)

	summary.Add(KeyStat{Key: "user:profile:1", Type: "hash", Bytes: 100, TTLSeconds: -1, ExpireStatus: ExpireStatusNoExpire})
	summary.Add(KeyStat{Key: "user:session:1", Type: "string", Bytes: 50, TTLSeconds: 60, ExpireStatus: ExpireStatusHasExpire})
	summary.AddDeleted()
	summary.AddError()

	if summary.ScannedKeys != 4 {
		t.Fatalf("ScannedKeys = %d, want 4", summary.ScannedKeys)
	}
	if summary.StatKeys != 2 {
		t.Fatalf("StatKeys = %d, want 2", summary.StatKeys)
	}
	if summary.DeletedKeys != 1 {
		t.Fatalf("DeletedKeys = %d, want 1", summary.DeletedKeys)
	}
	if summary.ErrorKeys != 1 {
		t.Fatalf("ErrorKeys = %d, want 1", summary.ErrorKeys)
	}
	if summary.TotalBytes != 150 {
		t.Fatalf("TotalBytes = %d, want 150", summary.TotalBytes)
	}
	if summary.NoExpireKeys != 1 {
		t.Fatalf("NoExpireKeys = %d, want 1", summary.NoExpireKeys)
	}

	hash := summary.TypeSummaries["hash"]
	if hash.Count != 1 || hash.Bytes != 100 || hash.NoExpireCount != 1 {
		t.Fatalf("hash summary = %#v, want count=1 bytes=100 noExpire=1", hash)
	}

	prefix := summary.PrefixSummaries["user:profile"]
	if prefix.Count != 1 || prefix.Bytes != 100 || prefix.NoExpireCount != 1 {
		t.Fatalf("prefix summary = %#v, want count=1 bytes=100 noExpire=1", prefix)
	}

	gotTop := summary.TopKeys()
	if len(gotTop) != 2 || gotTop[0].Key != "user:profile:1" || gotTop[1].Key != "user:session:1" {
		t.Fatalf("TopKeys() = %#v, want user:profile:1 then user:session:1", gotTop)
	}
}

func TestFormatProgress(t *testing.T) {
	progress := Progress{
		ScannedKeys: 12345,
		StatKeys:    12000,
		DeletedKeys: 300,
		ErrorKeys:   45,
		Cursor:      998877,
	}

	got := FormatProgress(progress)
	want := "扫描中: scanned=12345 stat=12000 deleted=300 errors=45 cursor=998877"
	if got != want {
		t.Fatalf("FormatProgress() = %q, want %q", got, want)
	}
}
