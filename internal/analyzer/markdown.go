package analyzer

import (
	"bytes"
	"fmt"
)

func RenderMarkdownReport(summary *Summary, config RiskConfig) string {
	risks := summary.BuildRisks(config)
	high, medium := CountRisksByLevel(risks)

	var buf bytes.Buffer
	fmt.Fprintln(&buf, "# Redis Big Key 治理报告")
	fmt.Fprintln(&buf)
	fmt.Fprintln(&buf, "## 扫描概览")
	fmt.Fprintf(&buf, "- 扫描 key 数: %d\n", summary.ScannedKeys)
	fmt.Fprintf(&buf, "- 成功统计 key 数: %d\n", summary.StatKeys)
	fmt.Fprintf(&buf, "- 扫描后已删除 key 数: %d\n", summary.DeletedKeys)
	fmt.Fprintf(&buf, "- 查询错误 key 数: %d\n", summary.ErrorKeys)
	fmt.Fprintf(&buf, "- 已统计内存总量: %s (%d bytes)\n", FormatBytes(summary.TotalBytes), summary.TotalBytes)
	fmt.Fprintf(&buf, "- 不过期 key 数: %d", summary.NoExpireKeys)
	if summary.StatKeys > 0 {
		fmt.Fprintf(&buf, " (%.2f%%)", float64(summary.NoExpireKeys)*100/float64(summary.StatKeys))
	}
	fmt.Fprintln(&buf)
	fmt.Fprintln(&buf)

	fmt.Fprintln(&buf, "## 风险摘要")
	fmt.Fprintf(&buf, "- 高风险: %d\n", high)
	fmt.Fprintf(&buf, "- 中风险: %d\n", medium)
	fmt.Fprintf(&buf, "- Big Key 阈值: %s\n", FormatBytes(config.BigKeyBytes))
	fmt.Fprintf(&buf, "- 前缀内存阈值: %s\n", FormatBytes(config.PrefixBytes))
	fmt.Fprintf(&buf, "- 不过期比例阈值: %.2f%%\n", config.NoExpireRatio*100)
	fmt.Fprintln(&buf)
	renderRiskTable(&buf, risks)

	fmt.Fprintln(&buf, "## Top 大 key")
	fmt.Fprintln(&buf, "| 排名 | 类型 | 内存 | TTL 秒 | 过期状态 | Key |")
	fmt.Fprintln(&buf, "| --- | --- | ---: | ---: | --- | --- |")
	for i, key := range limitKeys(summary.TopKeys(), 20) {
		fmt.Fprintf(&buf, "| %d | %s | %s | %d | %s | `%s` |\n", i+1, key.Type, FormatBytes(key.Bytes), key.TTLSeconds, key.ExpireStatus, key.Key)
	}
	fmt.Fprintln(&buf)

	fmt.Fprintln(&buf, "## Top 前缀")
	fmt.Fprintln(&buf, "| 排名 | 前缀 | Key 数 | 内存 | 不过期比例 |")
	fmt.Fprintln(&buf, "| --- | --- | ---: | ---: | ---: |")
	for i, stat := range limitAggregates(summary.SortedPrefixSummaries(), 20) {
		fmt.Fprintf(&buf, "| %d | `%s` | %d | %s | %.2f%% |\n", i+1, stat.Name, stat.Count, FormatBytes(stat.Bytes), stat.NoExpireRatio()*100)
	}
	fmt.Fprintln(&buf)

	fmt.Fprintln(&buf, "## 类型分布")
	fmt.Fprintln(&buf, "| 类型 | Key 数 | 内存 | 不过期比例 |")
	fmt.Fprintln(&buf, "| --- | ---: | ---: | ---: |")
	for _, stat := range summary.SortedTypeSummaries() {
		fmt.Fprintf(&buf, "| %s | %d | %s | %.2f%% |\n", stat.Name, stat.Count, FormatBytes(stat.Bytes), stat.NoExpireRatio()*100)
	}
	fmt.Fprintln(&buf)

	fmt.Fprintln(&buf, "## 治理建议")
	fmt.Fprintln(&buf, "- 对高风险 Big Key，优先确认是否能拆分为更小 key，或缩短单 key 的数据保留周期。")
	fmt.Fprintln(&buf, "- 对高内存前缀，按业务归属定位写入方，评估压缩、分片、归档或清理策略。")
	fmt.Fprintln(&buf, "- 对不过期比例高的类型或前缀，区分永久数据和缓存数据，缓存类 key 应补充 TTL。")
	fmt.Fprintln(&buf, "- 治理前后分别运行本工具，对比 Top Key、前缀内存和不过期比例变化。")

	return buf.String()
}

func renderRiskTable(buf *bytes.Buffer, risks []RiskItem) {
	fmt.Fprintln(buf, "| 等级 | 风险类型 | 对象 | 内存 | 数量 | 不过期比例 | 建议 |")
	fmt.Fprintln(buf, "| --- | --- | --- | ---: | ---: | ---: | --- |")
	if len(risks) == 0 {
		fmt.Fprintln(buf, "| - | - | 暂无风险 | 0 B | 0 | 0.00% | 继续定期巡检。 |")
		fmt.Fprintln(buf)
		return
	}
	for _, risk := range limitRisks(risks, 50) {
		fmt.Fprintf(buf, "| %s | %s | `%s` | %s | %d | %.2f%% | %s |\n",
			risk.Level,
			risk.Type,
			risk.Target,
			FormatBytes(risk.Bytes),
			risk.Count,
			risk.NoExpireRatio*100,
			risk.Suggestion,
		)
	}
	fmt.Fprintln(buf)
}
