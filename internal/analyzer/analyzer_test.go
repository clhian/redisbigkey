package analyzer

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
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

func TestDefaultRiskConfig(t *testing.T) {
	config := DefaultRiskConfig()

	if config.BigKeyBytes != 1024*1024 {
		t.Fatalf("BigKeyBytes = %d, want 1048576", config.BigKeyBytes)
	}
	if config.PrefixBytes != 1024*1024*1024 {
		t.Fatalf("PrefixBytes = %d, want 1073741824", config.PrefixBytes)
	}
	if config.NoExpireRatio != 0.8 {
		t.Fatalf("NoExpireRatio = %f, want 0.8", config.NoExpireRatio)
	}
}

func TestAggregateStatNoExpireRatio(t *testing.T) {
	stat := AggregateStat{Count: 4, NoExpireCount: 3}

	if got := stat.NoExpireRatio(); got != 0.75 {
		t.Fatalf("NoExpireRatio() = %f, want 0.75", got)
	}

	empty := AggregateStat{}
	if got := empty.NoExpireRatio(); got != 0 {
		t.Fatalf("empty NoExpireRatio() = %f, want 0", got)
	}
}

func TestBuildRisksDetectsBigKeyPrefixAndNoExpireRisks(t *testing.T) {
	summary := NewSummary(2, 10)
	summary.Add(KeyStat{Key: "user:profile:1", Type: "hash", Bytes: 200, TTLSeconds: -1, ExpireStatus: ExpireStatusNoExpire})
	summary.Add(KeyStat{Key: "user:profile:2", Type: "hash", Bytes: 100, TTLSeconds: -1, ExpireStatus: ExpireStatusNoExpire})
	summary.Add(KeyStat{Key: "cache:item:1", Type: "string", Bytes: 20, TTLSeconds: 60, ExpireStatus: ExpireStatusHasExpire})

	risks := summary.BuildRisks(RiskConfig{
		BigKeyBytes:   150,
		PrefixBytes:   250,
		NoExpireRatio: 0.8,
	})

	assertRiskExists(t, risks, RiskTypeBigKey, RiskLevelHigh, "user:profile:1")
	assertRiskExists(t, risks, RiskTypePrefixMemory, RiskLevelHigh, "user:profile")
	assertRiskExists(t, risks, RiskTypePrefixNoExpire, RiskLevelMedium, "user:profile")
	assertRiskExists(t, risks, RiskTypeTypeNoExpire, RiskLevelMedium, "hash")
}

func TestRenderMarkdownReportContainsGovernanceSections(t *testing.T) {
	summary := NewSummary(2, 10)
	summary.Add(KeyStat{Key: "user:profile:1", Type: "hash", Bytes: 200, TTLSeconds: -1, ExpireStatus: ExpireStatusNoExpire})

	report := RenderMarkdownReport(summary, RiskConfig{
		BigKeyBytes:   100,
		PrefixBytes:   100,
		NoExpireRatio: 0.8,
	})

	for _, want := range []string{
		"# Redis Big Key 治理报告",
		"## 扫描概览",
		"## 风险摘要",
		"## Top 大 key",
		"## 治理建议",
		"user:profile:1",
		"big_key",
	} {
		if !strings.Contains(report, want) {
			t.Fatalf("markdown report missing %q:\n%s", want, report)
		}
	}
}

func TestWriteMarkdownReportWritesReportFile(t *testing.T) {
	summary := NewSummary(2, 10)
	summary.Add(KeyStat{Key: "user:profile:1", Type: "hash", Bytes: 200, TTLSeconds: -1, ExpireStatus: ExpireStatusNoExpire})
	path := filepath.Join(t.TempDir(), "report.md")

	err := WriteMarkdownReport(path, summary, RiskConfig{
		BigKeyBytes:   100,
		PrefixBytes:   100,
		NoExpireRatio: 0.8,
	})
	if err != nil {
		t.Fatalf("WriteMarkdownReport() error = %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if !strings.Contains(string(content), "# Redis Big Key 治理报告") {
		t.Fatalf("report content missing title:\n%s", content)
	}
}

func assertRiskExists(t *testing.T, risks []RiskItem, riskType RiskType, level RiskLevel, target string) {
	t.Helper()

	for _, risk := range risks {
		if risk.Type == riskType && risk.Level == level && risk.Target == target {
			return
		}
	}

	t.Fatalf("risk %s/%s/%s not found in %#v", riskType, level, target, risks)
}
