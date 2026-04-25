package analyzer

import (
	"container/heap"
	"fmt"
	"io"
	"sort"
	"time"
)

type ExpireStatus string

const (
	ExpireStatusHasExpire ExpireStatus = "has_expire"
	ExpireStatusNoExpire  ExpireStatus = "no_expire"
	ExpireStatusDeleted   ExpireStatus = "deleted"
)

type KeyStat struct {
	Key          string
	Type         string
	Bytes        int64
	TTLSeconds   int64
	ExpireStatus ExpireStatus
}

type AggregateStat struct {
	Name          string
	Count         int64
	Bytes         int64
	NoExpireCount int64
}

type Summary struct {
	ScannedKeys     int64
	StatKeys        int64
	DeletedKeys     int64
	ErrorKeys       int64
	TotalBytes      int64
	NoExpireKeys    int64
	TypeSummaries   map[string]*AggregateStat
	PrefixSummaries map[string]*AggregateStat

	prefixDepth int
	top         *TopKeys
}

type Progress struct {
	ScannedKeys int64
	StatKeys    int64
	DeletedKeys int64
	ErrorKeys   int64
	Cursor      uint64
}

func NewSummary(prefixDepth int, topN int) *Summary {
	return &Summary{
		TypeSummaries:   make(map[string]*AggregateStat),
		PrefixSummaries: make(map[string]*AggregateStat),
		prefixDepth:     prefixDepth,
		top:             NewTopKeys(topN),
	}
}

func ExpireStatusFromTTL(ttl time.Duration) ExpireStatus {
	switch {
	case ttl == -2 || ttl == -2*time.Second:
		return ExpireStatusDeleted
	case ttl == -1 || ttl == -1*time.Second:
		return ExpireStatusNoExpire
	default:
		return ExpireStatusHasExpire
	}
}

func TTLSeconds(ttl time.Duration) int64 {
	switch ttl {
	case -2 * time.Second:
		return -2
	case -1 * time.Second:
		return -1
	case -2:
		return -2
	case -1:
		return -1
	default:
		return int64(ttl.Seconds())
	}
}

func (s *Summary) Add(stat KeyStat) {
	s.ScannedKeys++
	s.StatKeys++
	s.TotalBytes += stat.Bytes
	if stat.ExpireStatus == ExpireStatusNoExpire {
		s.NoExpireKeys++
	}

	typeStat := s.aggregate(s.TypeSummaries, stat.Type)
	typeStat.Count++
	typeStat.Bytes += stat.Bytes
	if stat.ExpireStatus == ExpireStatusNoExpire {
		typeStat.NoExpireCount++
	}

	prefix := PrefixForKey(stat.Key, s.prefixDepth)
	prefixStat := s.aggregate(s.PrefixSummaries, prefix)
	prefixStat.Count++
	prefixStat.Bytes += stat.Bytes
	if stat.ExpireStatus == ExpireStatusNoExpire {
		prefixStat.NoExpireCount++
	}

	s.top.Add(stat)
}

func (s *Summary) AddDeleted() {
	s.ScannedKeys++
	s.DeletedKeys++
}

func (s *Summary) AddError() {
	s.ScannedKeys++
	s.ErrorKeys++
}

func (s *Summary) TopKeys() []KeyStat {
	return s.top.Sorted()
}

func (s *Summary) Progress(cursor uint64) Progress {
	return Progress{
		ScannedKeys: s.ScannedKeys,
		StatKeys:    s.StatKeys,
		DeletedKeys: s.DeletedKeys,
		ErrorKeys:   s.ErrorKeys,
		Cursor:      cursor,
	}
}

func FormatProgress(progress Progress) string {
	return fmt.Sprintf(
		"扫描中: scanned=%d stat=%d deleted=%d errors=%d cursor=%d",
		progress.ScannedKeys,
		progress.StatKeys,
		progress.DeletedKeys,
		progress.ErrorKeys,
		progress.Cursor,
	)
}

func (s *Summary) SortedTypeSummaries() []AggregateStat {
	return sortedAggregates(s.TypeSummaries)
}

func (s *Summary) SortedPrefixSummaries() []AggregateStat {
	return sortedAggregates(s.PrefixSummaries)
}

func (s *Summary) Print(w io.Writer, topLimit int) {
	fmt.Fprintln(w, "Redis Big Key Analysis")
	fmt.Fprintln(w, "======================")
	fmt.Fprintln(w, "建议：线上环境优先连接只读从库，先用较小 scan-count/pipeline-size 试跑。")
	fmt.Fprintf(w, "扫描 key 数: %d\n", s.ScannedKeys)
	fmt.Fprintf(w, "成功统计 key 数: %d\n", s.StatKeys)
	fmt.Fprintf(w, "扫描后已删除 key 数: %d\n", s.DeletedKeys)
	fmt.Fprintf(w, "查询错误 key 数: %d\n", s.ErrorKeys)
	fmt.Fprintf(w, "已统计内存总量: %s (%d bytes)\n", FormatBytes(s.TotalBytes), s.TotalBytes)
	fmt.Fprintf(w, "不过期 key 数: %d", s.NoExpireKeys)
	if s.StatKeys > 0 {
		fmt.Fprintf(w, " (%.2f%%)", float64(s.NoExpireKeys)*100/float64(s.StatKeys))
	}
	fmt.Fprintln(w)

	fmt.Fprintln(w, "\nTop 大 key:")
	for i, stat := range limitKeys(s.TopKeys(), topLimit) {
		fmt.Fprintf(w, "%3d. %-8s %12s ttl=%d status=%s key=%s\n", i+1, stat.Type, FormatBytes(stat.Bytes), stat.TTLSeconds, stat.ExpireStatus, stat.Key)
	}

	fmt.Fprintln(w, "\n类型内存占比:")
	for _, stat := range s.SortedTypeSummaries() {
		fmt.Fprintf(w, "- %-8s count=%d memory=%s no_expire=%d", stat.Name, stat.Count, FormatBytes(stat.Bytes), stat.NoExpireCount)
		if s.TotalBytes > 0 {
			fmt.Fprintf(w, " %.2f%%", float64(stat.Bytes)*100/float64(s.TotalBytes))
		}
		fmt.Fprintln(w)
	}

	fmt.Fprintln(w, "\nTop 前缀内存占用:")
	for i, stat := range limitAggregates(s.SortedPrefixSummaries(), 20) {
		fmt.Fprintf(w, "%3d. %-40s count=%d memory=%s no_expire=%d\n", i+1, stat.Name, stat.Count, FormatBytes(stat.Bytes), stat.NoExpireCount)
	}
}

func FormatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func (s *Summary) aggregate(stats map[string]*AggregateStat, name string) *AggregateStat {
	if name == "" {
		name = "(empty)"
	}
	stat, ok := stats[name]
	if ok {
		return stat
	}

	stat = &AggregateStat{Name: name}
	stats[name] = stat
	return stat
}

func sortedAggregates(stats map[string]*AggregateStat) []AggregateStat {
	result := make([]AggregateStat, 0, len(stats))
	for _, stat := range stats {
		result = append(result, *stat)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Bytes == result[j].Bytes {
			return result[i].Name < result[j].Name
		}
		return result[i].Bytes > result[j].Bytes
	})
	return result
}

func limitKeys(keys []KeyStat, limit int) []KeyStat {
	if limit <= 0 || len(keys) <= limit {
		return keys
	}
	return keys[:limit]
}

func limitAggregates(stats []AggregateStat, limit int) []AggregateStat {
	if limit <= 0 || len(stats) <= limit {
		return stats
	}
	return stats[:limit]
}

type TopKeys struct {
	limit int
	items keyStatHeap
}

func NewTopKeys(limit int) *TopKeys {
	top := &TopKeys{limit: limit}
	heap.Init(&top.items)
	return top
}

func (t *TopKeys) Add(stat KeyStat) {
	if t.limit <= 0 {
		return
	}
	if t.items.Len() < t.limit {
		heap.Push(&t.items, stat)
		return
	}
	if t.items[0].Bytes < stat.Bytes {
		heap.Pop(&t.items)
		heap.Push(&t.items, stat)
	}
}

func (t *TopKeys) Sorted() []KeyStat {
	result := make([]KeyStat, len(t.items))
	copy(result, t.items)
	sort.Slice(result, func(i, j int) bool {
		if result[i].Bytes == result[j].Bytes {
			return result[i].Key < result[j].Key
		}
		return result[i].Bytes > result[j].Bytes
	})
	return result
}

type keyStatHeap []KeyStat

func (h keyStatHeap) Len() int           { return len(h) }
func (h keyStatHeap) Less(i, j int) bool { return h[i].Bytes < h[j].Bytes }
func (h keyStatHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *keyStatHeap) Push(x any) {
	*h = append(*h, x.(KeyStat))
}

func (h *keyStatHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}
