package analyzer

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

func WriteCSVReports(dir string, summary *Summary) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create csv dir: %w", err)
	}

	if err := writeTopKeysCSV(filepath.Join(dir, "top_keys.csv"), summary.TopKeys()); err != nil {
		return err
	}
	if err := writeAggregateCSV(filepath.Join(dir, "type_summary.csv"), summary.SortedTypeSummaries()); err != nil {
		return err
	}
	if err := writeAggregateCSV(filepath.Join(dir, "prefix_summary.csv"), summary.SortedPrefixSummaries()); err != nil {
		return err
	}

	return nil
}

func WriteMarkdownReport(path string, summary *Summary, config RiskConfig) error {
	report := RenderMarkdownReport(summary, config)
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		return fmt.Errorf("write markdown report %s: %w", path, err)
	}
	return nil
}

func writeTopKeysCSV(path string, keys []KeyStat) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	if err := writer.Write([]string{"key", "type", "bytes", "ttl_seconds", "expire_status"}); err != nil {
		return fmt.Errorf("write %s header: %w", path, err)
	}

	for _, key := range keys {
		if err := writer.Write([]string{
			key.Key,
			key.Type,
			strconv.FormatInt(key.Bytes, 10),
			strconv.FormatInt(key.TTLSeconds, 10),
			string(key.ExpireStatus),
		}); err != nil {
			return fmt.Errorf("write %s row: %w", path, err)
		}
	}

	return writer.Error()
}

func writeAggregateCSV(path string, stats []AggregateStat) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	if err := writer.Write([]string{"name", "count", "bytes", "no_expire_count"}); err != nil {
		return fmt.Errorf("write %s header: %w", path, err)
	}

	for _, stat := range stats {
		if err := writer.Write([]string{
			stat.Name,
			strconv.FormatInt(stat.Count, 10),
			strconv.FormatInt(stat.Bytes, 10),
			strconv.FormatInt(stat.NoExpireCount, 10),
		}); err != nil {
			return fmt.Errorf("write %s row: %w", path, err)
		}
	}

	return writer.Error()
}
